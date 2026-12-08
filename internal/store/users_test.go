package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUserLookups(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()

	alice, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if alice.Username != "alice" || !alice.IsActive || alice.RefreshToken != nil || alice.TokenVersion != 0 || alice.PasswordHash == "" {
		t.Fatalf("alice = %+v", alice)
	}
	if !alice.CreatedAt.Equal(time.UnixMilli(1796223853548)) || !alice.UpdatedAt.Equal(time.UnixMilli(1796223855501)) {
		t.Fatalf("alice timestamps = %v / %v", alice.CreatedAt, alice.UpdatedAt)
	}
	carol, err := db.UserByUsername(ctx, "carol")
	if err != nil {
		t.Fatal(err)
	}
	if carol.IsActive {
		t.Fatalf("carol must be inactive: %+v", carol)
	}
	bob, err := db.UserByUsername(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if bob.RefreshToken != nil {
		t.Fatalf("bob refresh token = %q, want nil", *bob.RefreshToken)
	}
	if _, err := db.UserByID(ctx, "cunknown000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: err = %v", err)
	}
	if _, err := db.UserByUsername(ctx, "ALICE"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("username lookup must be exact: err = %v", err)
	}
}

func TestUserUpdatesBumpUpdatedAt(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()
			admin, err := db.UserByUsername(ctx, "admin")
			if err != nil {
				t.Fatal(err)
			}
			steps := []struct {
				name  string
				apply func() error
				check func(User) bool
			}{
				{"set refresh token at version", func() error {
					ok, err := db.SetRefreshTokenIfVersion(ctx, admin.ID, admin.TokenVersion, "versioned-token")
					if err == nil && !ok {
						return errors.New("SetRefreshTokenIfVersion missed the current version")
					}
					return err
				}, func(u User) bool {
					return u.RefreshToken != nil && *u.RefreshToken == HashRefreshToken("versioned-token")
				}},
				{"replace password hash", func() error {
					ok, err := db.ReplacePasswordHash(ctx, admin.ID, admin.PasswordHash, "new-hash")
					if err == nil && !ok {
						return errors.New("ReplacePasswordHash missed the current hash")
					}
					return err
				}, func(u User) bool { return u.PasswordHash == "new-hash" && u.TokenVersion == 0 }},
				{"update username", func() error {
					u, err := db.UpdateUsername(ctx, admin.ID, "root")
					if err == nil && (u.Username != "root" || !u.UpdatedAt.Equal(clock.Now())) {
						return errors.New("returned user does not reflect the update")
					}
					return err
				}, func(u User) bool { return u.Username == "root" }},
			}
			for _, step := range steps {
				clock.Advance(time.Minute)
				if err := step.apply(); err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				u, err := db.UserByID(ctx, admin.ID)
				if err != nil {
					t.Fatal(err)
				}
				if !step.check(u) {
					t.Errorf("%s: user = %+v", step.name, u)
				}
				if !u.UpdatedAt.Equal(clock.Now()) {
					t.Errorf("%s: updatedAt = %v, want %v", step.name, u.UpdatedAt, clock.Now())
				}
				if !u.CreatedAt.Equal(admin.CreatedAt) {
					t.Errorf("%s: createdAt changed from %v to %v", step.name, admin.CreatedAt, u.CreatedAt)
				}
				if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE "id" = ? AND typeof("updatedAt") = 'integer' AND typeof("createdAt") = 'integer' AND typeof("isActive") = 'integer'`, admin.ID); n != 1 {
					t.Errorf("%s: stored types are not integer", step.name)
				}
			}
		})
	}
}

func TestUserUpdatesUnknownAndConflict(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	const unknown = "cunknown000000000000000000"
	if ok, err := db.SetRefreshTokenIfVersion(ctx, unknown, 0, "x"); err != nil || ok {
		t.Errorf("set refresh token at version on unknown user = %v, %v; want false, nil", ok, err)
	}
	if ok, err := db.ReplacePasswordHash(ctx, unknown, "", "h"); err != nil || ok {
		t.Errorf("replace password hash on unknown user = %v, %v; want false, nil", ok, err)
	}
	if _, err := db.UpdateUsername(ctx, unknown, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("update username on unknown user: err = %v", err)
	}

	before := snapshotTable(t, db, "users")
	if _, err := db.UpdateUsername(ctx, legacyAdminID, "alice"); !errors.Is(err, ErrConflict) {
		t.Fatalf("rename to taken username: err = %v, want ErrConflict", err)
	}
	if after := snapshotTable(t, db, "users"); len(after) != len(before) || after[0] != before[0] {
		t.Fatal("conflicting rename changed the user")
	}
	if u, err := db.UpdateUsername(ctx, legacyAdminID, "admin"); err != nil || u.Username != "admin" {
		t.Fatalf("rename to own name: %+v, %v", u, err)
	}
}

// otherUsersSnapshot 以 quote() 形式按 rowid 顺序读出除 id 外全部用户的整行。
func otherUsersSnapshot(t *testing.T, db *DB, id string) string {
	t.Helper()
	cols, err := tableColumns(context.Background(), db.sql, "users")
	if err != nil {
		t.Fatal(err)
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = fmt.Sprintf(`quote("%s")`, c)
	}
	return queryString(t, db, fmt.Sprintf(`SELECT coalesce(group_concat(%s, ','), '') FROM (SELECT * FROM "users" WHERE "id" != ? ORDER BY rowid)`, strings.Join(quoted, ` || '|' || `)), id)
}

// TestSecondaryPasswordSetAndClear 确认设置、更换与清除二级密码按原样写入调用方给出的哈希或置为 NULL，都更新 updatedAt，且不动该用户的其他列与其他用户。
func TestSecondaryPasswordSetAndClear(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()
			admin, err := db.UserByUsername(ctx, "admin")
			if err != nil {
				t.Fatal(err)
			}
			mustSetRefreshToken(t, db, admin.ID, "kept-token")
			admin, err = db.UserByID(ctx, admin.ID)
			if err != nil {
				t.Fatal(err)
			}
			others := otherUsersSnapshot(t, db, admin.ID)

			steps := []struct {
				name   string
				apply  func() error
				want   string
				stored string
			}{
				{"set", func() error { return db.SetSecondaryPassword(ctx, admin.ID, "hash-one") }, "hash-one", "text"},
				{"change", func() error { return db.SetSecondaryPassword(ctx, admin.ID, "hash-two") }, "hash-two", "text"},
				{"clear", func() error { return db.ClearSecondaryPassword(ctx, admin.ID) }, "", "null"},
				{"clear again", func() error { return db.ClearSecondaryPassword(ctx, admin.ID) }, "", "null"},
			}
			for _, step := range steps {
				clock.Advance(time.Minute)
				if err := step.apply(); err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}
				u, err := db.UserByID(ctx, admin.ID)
				if err != nil {
					t.Fatal(err)
				}
				if u.SecondaryPasswordHash != step.want {
					t.Errorf("%s: SecondaryPasswordHash = %q, want %q", step.name, u.SecondaryPasswordHash, step.want)
				}
				if got := queryString(t, db, `SELECT typeof("secondaryPassword") FROM "users" WHERE "id" = ?`, admin.ID); got != step.stored {
					t.Errorf("%s: stored type = %s, want %s", step.name, got, step.stored)
				}
				if !u.UpdatedAt.Equal(clock.Now()) {
					t.Errorf("%s: updatedAt = %v, want %v", step.name, u.UpdatedAt, clock.Now())
				}
				want := admin
				want.SecondaryPasswordHash = step.want
				want.UpdatedAt = u.UpdatedAt
				if !reflect.DeepEqual(u, want) {
					t.Errorf("%s: user = %+v, want %+v", step.name, u, want)
				}
				if byName, err := db.UserByUsername(ctx, "admin"); err != nil || byName.SecondaryPasswordHash != step.want {
					t.Errorf("%s: UserByUsername = %+v, %v", step.name, byName, err)
				}
				if got := otherUsersSnapshot(t, db, admin.ID); got != others {
					t.Errorf("%s: other users changed:\n before %s\n after  %s", step.name, others, got)
				}
			}
		})
	}
}

// TestSecondaryPasswordUnknownUser 确认对不存在的用户设置或清除二级密码返回 ErrNotFound 且不改动任何行。
func TestSecondaryPasswordUnknownUser(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	const unknown = "cunknown000000000000000000"
	before := snapshotTable(t, db, "users")
	if err := db.SetSecondaryPassword(ctx, unknown, "hash"); !errors.Is(err, ErrNotFound) {
		t.Errorf("set secondary password on unknown user: err = %v, want ErrNotFound", err)
	}
	if err := db.ClearSecondaryPassword(ctx, unknown); !errors.Is(err, ErrNotFound) {
		t.Errorf("clear secondary password on unknown user: err = %v, want ErrNotFound", err)
	}
	if after := snapshotTable(t, db, "users"); !reflect.DeepEqual(before, after) {
		t.Fatalf("users changed:\n before %v\n after  %v", before, after)
	}
}

// mustSetRefreshToken 以当前 tokenVersion 经 SetRefreshTokenIfVersion 写入 token 的哈希，未命中或出错时终止测试。
func mustSetRefreshToken(t *testing.T, db *DB, id, token string) {
	t.Helper()
	if ok, err := db.SetRefreshTokenIfVersion(context.Background(), id, tokenVersionOf(t, db, id), token); err != nil || !ok {
		t.Fatalf("SetRefreshTokenIfVersion(%s) = %v, %v", id, ok, err)
	}
}

// storedRefreshToken 读取用户存储的 refreshToken 原值，为 NULL 时返回空串与 false。
func storedRefreshToken(t *testing.T, db *DB, id string) (string, bool) {
	t.Helper()
	var v sql.NullString
	if err := db.sql.QueryRowContext(context.Background(), `SELECT "refreshToken" FROM "users" WHERE "id" = ?`, id).Scan(&v); err != nil {
		t.Fatalf("read refresh token: %v", err)
	}
	return v.String, v.Valid
}

// tokenVersionOf 读取用户存储的 tokenVersion。
func tokenVersionOf(t *testing.T, db *DB, id string) int64 {
	t.Helper()
	return queryInt(t, db, `SELECT "tokenVersion" FROM "users" WHERE "id" = ?`, id)
}

// TestHashRefreshToken 确认哈希形式为 sha256: 加 64 位小写十六进制且与已知向量一致。
func TestHashRefreshToken(t *testing.T) {
	if got, want := HashRefreshToken("abc"), "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; got != want {
		t.Fatalf("HashRefreshToken(abc) = %q, want %q", got, want)
	}
	if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(HashRefreshToken("")) {
		t.Fatalf("HashRefreshToken(\"\") = %q", HashRefreshToken(""))
	}
}

// TestSetRefreshTokenStoresHash 确认登录写入的是 sha256: 形式的哈希而不是明文。
func TestSetRefreshTokenStoresHash(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	token := "eyJhbGciOiJIUzI1NiJ9.plain.token"
	mustSetRefreshToken(t, db, legacyAliceID, token)
	stored, ok := storedRefreshToken(t, db, legacyAliceID)
	if !ok || stored != HashRefreshToken(token) || strings.Contains(stored, token) {
		t.Fatalf("stored refresh token = %q, want %q", stored, HashRefreshToken(token))
	}
	if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(stored) {
		t.Fatalf("stored refresh token %q is not sha256:<hex>", stored)
	}
	u, err := db.UserByID(ctx, legacyAliceID)
	if err != nil || u.RefreshToken == nil || *u.RefreshToken != stored {
		t.Fatalf("UserByID refresh token = %v, %v", u.RefreshToken, err)
	}
}

// TestReplaceRefreshToken 覆盖轮换：按哈希与 tokenVersion 条件替换，旧令牌不再命中，不命中时存储值与版本都不变。
func TestReplaceRefreshToken(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openLegacy(t, clock)
	ctx := context.Background()
	current := "current-token"
	mustSetRefreshToken(t, db, legacyAliceID, current)
	bob, err := db.UserByUsername(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}

	before := snapshotTable(t, db, "users")
	clock.Advance(time.Minute)
	for name, tc := range map[string]struct {
		id      string
		version int64
		current string
	}{
		"stale token":          {legacyAliceID, 0, current + "x"},
		"stored hash as token": {legacyAliceID, 0, HashRefreshToken(current)},
		"wrong version":        {legacyAliceID, 1, current},
		"other user":           {legacyAdminID, 0, current},
		"unknown user":         {"cunknown000000000000000000", 0, current},
		"null stored, empty":   {bob.ID, 0, ""},
		"null stored, token":   {bob.ID, 0, current},
	} {
		ok, err := db.ReplaceRefreshToken(ctx, tc.id, tc.version, tc.current, "next-token")
		if err != nil || ok {
			t.Errorf("%s: ReplaceRefreshToken = %v, %v; want false, nil", name, ok, err)
		}
	}
	if after := snapshotTable(t, db, "users"); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("a missed replacement changed the users table:\n%v\n%v", before, after)
	}

	ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, 0, current, "next-token")
	if err != nil || !ok {
		t.Fatalf("ReplaceRefreshToken = %v, %v; want true, nil", ok, err)
	}
	u, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if u.RefreshToken == nil || *u.RefreshToken != HashRefreshToken("next-token") {
		t.Fatalf("refresh token = %v", u.RefreshToken)
	}
	if u.TokenVersion != 0 {
		t.Fatalf("rotation changed tokenVersion to %d", u.TokenVersion)
	}
	if !u.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("updatedAt = %v, want %v", u.UpdatedAt, clock.Now())
	}
	if ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, 0, current, "again"); err != nil || ok {
		t.Fatalf("second replacement with the old token = %v, %v; want false, nil", ok, err)
	}

	clock.Advance(time.Minute)
	if ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, 0, "next-token", "next-token"); err != nil || !ok {
		t.Fatalf("replacement with an identical token = %v, %v; want true, nil", ok, err)
	}
	if u, err := db.UserByID(ctx, legacyAliceID); err != nil || !u.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("identical replacement: updatedAt = %v, %v", u.UpdatedAt, err)
	}
}

// TestReplaceRefreshTokenConcurrentSingleWinner 确认多个 goroutine 并发用同一令牌替换时恰好一个成功，存储值是赢家的新令牌哈希。
func TestReplaceRefreshTokenConcurrentSingleWinner(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	current := "shared-token"
	mustSetRefreshToken(t, db, legacyAdminID, current)
	const n = 32
	results := make([]bool, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			results[i], errs[i] = db.ReplaceRefreshToken(ctx, legacyAdminID, 0, current, fmt.Sprintf("next-%d", i))
		})
	}
	close(start)
	wg.Wait()
	winner := -1
	for i := range n {
		if errs[i] != nil {
			t.Errorf("goroutine %d: %v", i, errs[i])
		}
		if results[i] {
			if winner >= 0 {
				t.Fatalf("goroutines %d and %d both replaced the token", winner, i)
			}
			winner = i
		}
	}
	if winner < 0 {
		t.Fatal("no goroutine replaced the token")
	}
	if stored, ok := storedRefreshToken(t, db, legacyAdminID); !ok || stored != HashRefreshToken(fmt.Sprintf("next-%d", winner)) {
		t.Fatalf("stored refresh token = %q, want the hash of next-%d", stored, winner)
	}
	if v := tokenVersionOf(t, db, legacyAdminID); v != 0 {
		t.Fatalf("tokenVersion = %d, want 0", v)
	}
}

// TestRevokeRefreshToken 覆盖登出：命中时清空存储值、版本加一并更新 updatedAt，不命中时存储值与版本都不变。
func TestRevokeRefreshToken(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openLegacy(t, clock)
	ctx := context.Background()
	current := "logout-token"
	mustSetRefreshToken(t, db, legacyAliceID, current)
	before := snapshotTable(t, db, "users")
	clock.Advance(time.Minute)
	for name, tc := range map[string]struct{ id, token string }{
		"superseded token":     {legacyAliceID, "older-token"},
		"stored hash as token": {legacyAliceID, HashRefreshToken(current)},
		"other user":           {legacyAdminID, current},
		"null stored":          {legacyBobID, current},
		"unknown user":         {"cunknown000000000000000000", current},
	} {
		ok, err := db.RevokeRefreshToken(ctx, tc.id, tc.token)
		if err != nil || ok {
			t.Errorf("%s: RevokeRefreshToken = %v, %v; want false, nil", name, ok, err)
		}
	}
	if after := snapshotTable(t, db, "users"); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("a missed revocation changed the users table:\n%v\n%v", before, after)
	}

	ok, err := db.RevokeRefreshToken(ctx, legacyAliceID, current)
	if err != nil || !ok {
		t.Fatalf("RevokeRefreshToken = %v, %v; want true, nil", ok, err)
	}
	u, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if u.RefreshToken != nil || u.TokenVersion != 1 || !u.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("after logout: refresh %v, version %d, updatedAt %v", u.RefreshToken, u.TokenVersion, u.UpdatedAt)
	}
	clock.Advance(time.Minute)
	if ok, err := db.RevokeRefreshToken(ctx, legacyAliceID, current); err != nil || ok {
		t.Fatalf("second logout with the same token = %v, %v; want false, nil", ok, err)
	}
	if v := tokenVersionOf(t, db, legacyAliceID); v != 1 {
		t.Fatalf("tokenVersion after a missed logout = %d, want 1", v)
	}
	if ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, 0, current, "next"); err != nil || ok {
		t.Fatalf("rotation after logout = %v, %v; want false, nil", ok, err)
	}
}

// TestChangePassword 覆盖改密：版本相符时在同一条更新里写入密码与新令牌哈希并让版本加一，版本不符时什么都不变。
func TestChangePassword(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openLegacy(t, clock)
	ctx := context.Background()
	old := "before-change"
	mustSetRefreshToken(t, db, legacyAliceID, old)
	before := snapshotTable(t, db, "users")
	clock.Advance(time.Minute)
	for name, tc := range map[string]struct {
		id      string
		version int64
	}{
		"stale version":  {legacyAliceID, 1},
		"negative":       {legacyAliceID, -1},
		"unknown user":   {"cunknown000000000000000000", 0},
		"other user, v1": {legacyAdminID, 1},
	} {
		ok, err := db.ChangePassword(ctx, tc.id, tc.version, "new-hash", "after-change")
		if err != nil || ok {
			t.Errorf("%s: ChangePassword = %v, %v; want false, nil", name, ok, err)
		}
	}
	if after := snapshotTable(t, db, "users"); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("a missed password change changed the users table:\n%v\n%v", before, after)
	}

	ok, err := db.ChangePassword(ctx, legacyAliceID, 0, "new-hash", "after-change")
	if err != nil || !ok {
		t.Fatalf("ChangePassword = %v, %v; want true, nil", ok, err)
	}
	u, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if u.PasswordHash != "new-hash" || u.TokenVersion != 1 || u.RefreshToken == nil || *u.RefreshToken != HashRefreshToken("after-change") || !u.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("after password change: %+v", u)
	}
	if ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, 0, old, "x"); err != nil || ok {
		t.Fatalf("rotation of the pre-change token = %v, %v; want false, nil", ok, err)
	}
	if ok, err := db.ChangePassword(ctx, legacyAliceID, 0, "other-hash", "y"); err != nil || ok {
		t.Fatalf("second change with the old version = %v, %v; want false, nil", ok, err)
	}
	if ok, err := db.ReplaceRefreshToken(ctx, legacyAliceID, 1, "after-change", "rotated"); err != nil || !ok {
		t.Fatalf("rotation of the post-change token = %v, %v; want true, nil", ok, err)
	}
	if v := tokenVersionOf(t, db, legacyAliceID); v != 1 {
		t.Fatalf("tokenVersion = %d, want 1", v)
	}
	if other := tokenVersionOf(t, db, legacyAdminID); other != 0 {
		t.Fatalf("admin tokenVersion = %d, want 0", other)
	}
}

// TestSetRefreshTokenIfVersion 确认登录写入只在 tokenVersion 仍等于登录时读到的值时生效，并发的改密或登出提交后不再写入。
func TestSetRefreshTokenIfVersion(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openLegacy(t, clock)
	ctx := context.Background()
	ok, err := db.SetRefreshTokenIfVersion(ctx, legacyAliceID, 0, "first-login")
	if err != nil || !ok {
		t.Fatalf("SetRefreshTokenIfVersion = %v, %v; want true, nil", ok, err)
	}
	if stored, ok := storedRefreshToken(t, db, legacyAliceID); !ok || stored != HashRefreshToken("first-login") {
		t.Fatalf("stored refresh token = %q, want the hash of first-login", stored)
	}
	if ok, err := db.RevokeRefreshToken(ctx, legacyAliceID, "first-login"); err != nil || !ok {
		t.Fatalf("RevokeRefreshToken = %v, %v", ok, err)
	}
	before := snapshotTable(t, db, "users")
	clock.Advance(time.Minute)
	if ok, err := db.SetRefreshTokenIfVersion(ctx, legacyAliceID, 0, "stale-login"); err != nil || ok {
		t.Fatalf("SetRefreshTokenIfVersion with a stale version = %v, %v; want false, nil", ok, err)
	}
	if after := snapshotTable(t, db, "users"); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("a stale login changed the users table:\n%v\n%v", before, after)
	}
	if ok, err := db.SetRefreshTokenIfVersion(ctx, legacyAliceID, 1, "current-login"); err != nil || !ok {
		t.Fatalf("SetRefreshTokenIfVersion with the current version = %v, %v; want true, nil", ok, err)
	}
	if v := tokenVersionOf(t, db, legacyAliceID); v != 1 {
		t.Fatalf("tokenVersion = %d, want 1", v)
	}
}

// TestReplacePasswordHashAfterPasswordChange 确认重哈希只替换登录时读到的旧哈希：改密先提交后，迟到的重哈希写入不会把旧密码写回去。
func TestReplacePasswordHashAfterPasswordChange(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openLegacy(t, clock)
	ctx := context.Background()
	read, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := db.ChangePassword(ctx, legacyAliceID, read.TokenVersion, "changed-hash", "after-change"); err != nil || !ok {
		t.Fatalf("ChangePassword = %v, %v", ok, err)
	}
	before := snapshotTable(t, db, "users")
	clock.Advance(time.Minute)
	ok, err := db.ReplacePasswordHash(ctx, legacyAliceID, read.PasswordHash, "rehashed-old-password")
	if err != nil || ok {
		t.Fatalf("ReplacePasswordHash after a password change = %v, %v; want false, nil", ok, err)
	}
	if after := snapshotTable(t, db, "users"); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("a stale rehash changed the users table:\n%v\n%v", before, after)
	}
	u, err := db.UserByID(ctx, legacyAliceID)
	if err != nil {
		t.Fatal(err)
	}
	if u.PasswordHash != "changed-hash" || u.TokenVersion != read.TokenVersion+1 {
		t.Fatalf("after a stale rehash: password %q, version %d", u.PasswordHash, u.TokenVersion)
	}
	if ok, err := db.ReplacePasswordHash(ctx, legacyAliceID, "changed-hash", "rehashed-new-password"); err != nil || !ok {
		t.Fatalf("ReplacePasswordHash with the current hash = %v, %v; want true, nil", ok, err)
	}
	if v := tokenVersionOf(t, db, legacyAliceID); v != read.TokenVersion+1 {
		t.Fatalf("rehash changed tokenVersion to %d", v)
	}
}
