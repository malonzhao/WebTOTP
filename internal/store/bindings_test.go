package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"
)

// legacyBitbucketID 是 legacy.db 中被 admin 与 alice 共同绑定的 Bitbucket 平台 id。
const legacyBitbucketID = "cmx69b0ax0003y3ec78mbw1za"

// createBinding 以给定账号名为用户在平台上创建一个绑定。
func createBinding(t *testing.T, db *DB, userID, platformID, account string) Binding {
	t.Helper()
	b, err := db.CreateBinding(context.Background(), NewBinding{
		UserID: userID, PlatformID: platformID, AccountName: account, EncryptedSecret: "iv:ct:tag",
	})
	if err != nil {
		t.Fatalf("CreateBinding(%q): %v", account, err)
	}
	return b
}

func TestBindingCreateAndLookup(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()
			admin, err := db.UserByUsername(ctx, "admin")
			if err != nil {
				t.Fatal(err)
			}
			google, err := db.PlatformByName(ctx, "Google")
			if err != nil {
				t.Fatal(err)
			}

			b := createBinding(t, db, admin.ID, google.ID, "someone@example.com")
			if !cuidPattern.MatchString(b.ID) || b.UserID != admin.ID || b.PlatformID != google.ID ||
				b.AccountName != "someone@example.com" || b.EncryptedSecret != "iv:ct:tag" ||
				!b.CreatedAt.Equal(clock.Now()) || !b.UpdatedAt.Equal(clock.Now()) || !reflect.DeepEqual(b.Platform, google) {
				t.Fatalf("created = %+v", b)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM "user_platforms" WHERE "id" = ? AND typeof("createdAt") = 'integer' AND typeof("updatedAt") = 'integer'`, b.ID); n != 1 {
				t.Fatal("new binding timestamps are not integers")
			}

			byID, err := db.BindingByID(ctx, b.ID)
			if err != nil || !reflect.DeepEqual(byID, b) {
				t.Fatalf("BindingByID = %+v, %v", byID, err)
			}
			byAccount, err := db.BindingByAccount(ctx, admin.ID, google.ID, "someone@example.com")
			if err != nil || !reflect.DeepEqual(byAccount, b) {
				t.Fatalf("BindingByAccount = %+v, %v", byAccount, err)
			}
			if _, err := db.BindingByAccount(ctx, admin.ID, google.ID, "SOMEONE@example.com"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("account lookup must be exact: %v", err)
			}
			if _, err := db.BindingByID(ctx, "cunknown000000000000000000"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("unknown binding: %v", err)
			}

			if _, err := db.CreateBinding(ctx, NewBinding{UserID: admin.ID, PlatformID: google.ID, AccountName: "someone@example.com", EncryptedSecret: "a:b:c"}); !errors.Is(err, ErrConflict) {
				t.Fatalf("duplicate triple: err = %v, want ErrConflict", err)
			}
			if _, err := db.CreateBinding(ctx, NewBinding{UserID: admin.ID, PlatformID: "cunknown000000000000000000", AccountName: "x", EncryptedSecret: "a:b:c"}); !errors.Is(err, ErrNotFound) {
				t.Fatalf("unknown platform: err = %v, want ErrNotFound", err)
			}
			if _, err := db.CreateBinding(ctx, NewBinding{UserID: "cunknown000000000000000000", PlatformID: google.ID, AccountName: "x", EncryptedSecret: "a:b:c"}); !errors.Is(err, ErrNotFound) {
				t.Fatalf("unknown user: err = %v, want ErrNotFound", err)
			}

			other := insertUser(t, db, clock, "other-"+name)
			if _, err := db.CreateBinding(ctx, NewBinding{UserID: other, PlatformID: google.ID, AccountName: "someone@example.com", EncryptedSecret: "a:b:c"}); err != nil {
				t.Fatalf("same platform and account for another user: %v", err)
			}

			if err := db.DeleteBinding(ctx, b.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.BindingByID(ctx, b.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleted binding still found: %v", err)
			}
			if err := db.DeleteBinding(ctx, b.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("delete twice: err = %v, want ErrNotFound", err)
			}
		})
	}
}

// insertUser 用 SQL 直接插入一个测试用户并返回其 id。
func insertUser(t *testing.T, db *DB, clock *fakeClock, username string) string {
	t.Helper()
	id := NewID()
	now := clock.Now().UnixMilli()
	mustExec(t, db, `INSERT INTO "users" ("id", "username", "password", "isActive", "createdAt", "updatedAt") VALUES (?, ?, 'h', 1, ?, ?)`, id, username, now, now)
	return id
}

func TestBindingPagination(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openFresh(t, clock)
	ctx := context.Background()
	admin, err := db.UserByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	github, err := db.PlatformByName(ctx, "GitHub")
	if err != nil {
		t.Fatal(err)
	}
	var created []string
	for i := range 25 {
		clock.Advance(time.Millisecond)
		created = append(created, createBinding(t, db, admin.ID, github.ID, fmt.Sprintf("acct-%02d", i)).ID)
	}
	other := insertUser(t, db, clock, "bob")
	createBinding(t, db, other, github.ID, "acct-00")
	newestFirst := make([]string, len(created))
	for i, id := range created {
		newestFirst[len(created)-1-i] = id
	}

	page1, total, err := db.ListBindings(ctx, admin.ID, "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 25 || !reflect.DeepEqual(ids(page1), newestFirst[:20]) {
		t.Fatalf("page 1 = %v (total %d)", ids(page1), total)
	}
	if hasMore := len(page1) < total; !hasMore {
		t.Fatal("page 1 must report more")
	}
	page2, total, err := db.ListBindings(ctx, admin.ID, "", 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 25 || !reflect.DeepEqual(ids(page2), newestFirst[20:]) {
		t.Fatalf("page 2 = %v (total %d)", ids(page2), total)
	}
	if hasMore := 20+len(page2) < total; hasMore {
		t.Fatal("page 2 must be the last page")
	}
	beyond, total, err := db.ListBindings(ctx, admin.ID, "", 20, 40)
	if err != nil {
		t.Fatal(err)
	}
	if beyond == nil || len(beyond) != 0 || total != 25 {
		t.Fatalf("beyond end = %v (total %d), want empty non-nil slice and 25", beyond, total)
	}
	for _, b := range page1 {
		if b.UserID != admin.ID || b.Platform.Name != "GitHub" {
			t.Fatalf("foreign or incomplete binding in list: %+v", b)
		}
	}
	otherList, otherTotal, err := db.ListBindings(ctx, other, "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if otherTotal != 1 || len(otherList) != 1 {
		t.Fatalf("other user's list = %v (total %d)", ids(otherList), otherTotal)
	}
}

func TestBindingsByIDs(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()
			admin, err := db.UserByUsername(ctx, "admin")
			if err != nil {
				t.Fatal(err)
			}
			github, err := db.PlatformByName(ctx, "GitHub")
			if err != nil {
				t.Fatal(err)
			}
			own1 := createBinding(t, db, admin.ID, github.ID, "by-ids-1")
			own2 := createBinding(t, db, admin.ID, github.ID, "by-ids-2")
			other := insertUser(t, db, clock, "by-ids-other")
			foreign := createBinding(t, db, other, github.ID, "by-ids-1")
			const missing = "cunknown000000000000000000"

			got, err := db.BindingsByIDs(ctx, admin.ID, []string{foreign.ID, own2.ID, missing, own1.ID})
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]Binding{own1.ID: own1, own2.ID: own2}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("BindingsByIDs = %+v, want %+v", got, want)
			}

			got, err = db.BindingsByIDs(ctx, other, []string{own1.ID, foreign.ID})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, map[string]Binding{foreign.ID: foreign}) {
				t.Fatalf("other user's BindingsByIDs = %+v", got)
			}

			for _, query := range [][]string{{missing}, {foreign.ID}, nil} {
				got, err := db.BindingsByIDs(ctx, admin.ID, query)
				if err != nil || got == nil || len(got) != 0 {
					t.Fatalf("BindingsByIDs(%v) = %+v, %v, want an empty map", query, got, err)
				}
			}
		})
	}
}

func TestBindingOrderAcrossOldAndNewRows(t *testing.T) {
	clock := &fakeClock{}
	db := openLegacy(t, clock)
	ctx := context.Background()

	clock.Set(time.UnixMilli(1796223854700))
	between := createBinding(t, db, legacyAdminID, legacyBitbucketID, "between-old-rows")
	clock.Set(time.UnixMilli(1900000000000))
	newest := createBinding(t, db, legacyAdminID, legacyBitbucketID, "newest")
	tieFirst := createBinding(t, db, legacyAdminID, legacyBitbucketID, "tie-first")
	tieSecond := createBinding(t, db, legacyAdminID, legacyBitbucketID, "tie-second")

	list, total, err := db.ListBindings(ctx, legacyAdminID, "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 16 || len(list) != 16 {
		t.Fatalf("total %d, len %d, want 16", total, len(list))
	}
	if got := ids(list[:3]); !reflect.DeepEqual(got, []string{tieSecond.ID, tieFirst.ID, newest.ID}) {
		t.Fatalf("ties must list the later insert first: %v", got)
	}
	for i := 1; i < len(list); i++ {
		if list[i].CreatedAt.After(list[i-1].CreatedAt) {
			t.Fatalf("row %d (%v) is newer than row %d (%v)", i, list[i].CreatedAt, i-1, list[i-1].CreatedAt)
		}
	}
	pos := -1
	for i, b := range list {
		if b.ID == between.ID {
			pos = i
		}
	}
	if pos < 1 || !list[pos-1].CreatedAt.Equal(time.UnixMilli(1796223854702)) || !list[pos+1].CreatedAt.Equal(time.UnixMilli(1796223854691)) {
		t.Fatalf("binding created between old rows is at position %d", pos)
	}
}

func TestBindingTextTimestampIsReadable(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	const octocat = "cmx69b0gg0008y3ecq44de3dc"
	mustExec(t, db, `UPDATE "user_platforms" SET "createdAt" = '2025-11-20 09:05:34' WHERE "id" = ?`, octocat)
	b, err := db.BindingByID(ctx, octocat)
	if err != nil {
		t.Fatal(err)
	}
	if !b.CreatedAt.Equal(time.Date(2025, 11, 20, 9, 5, 34, 0, time.UTC)) {
		t.Fatalf("createdAt = %v", b.CreatedAt)
	}
	list, _, err := db.ListBindings(ctx, legacyAdminID, "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range list {
		if it.ID == octocat {
			found = it.CreatedAt.Equal(b.CreatedAt)
		}
	}
	if !found {
		t.Fatal("binding with a text timestamp missing from the list or read differently")
	}
}

func TestBindingSearchOnFreshDatabase(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1800000000000)}
	db := openFresh(t, clock)
	ctx := context.Background()
	admin, err := db.UserByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	github, _ := db.PlatformByName(ctx, "GitHub")
	google, _ := db.PlatformByName(ctx, "Google")
	accounts := map[string]string{}
	for _, a := range []struct{ platform, account string }{
		{github.ID, "octocat"}, {google.ID, "my_name"}, {google.ID, "myXname"}, {google.ID, "my%name"}, {google.ID, "Plain"},
		{google.ID, `back\slash`}, {google.ID, `backXslash`},
	} {
		clock.Advance(time.Millisecond)
		accounts[a.account] = createBinding(t, db, admin.ID, a.platform, a.account).ID
	}
	tests := []struct {
		search string
		want   []string
	}{
		{"GIT", []string{"octocat"}},
		{"plain", []string{"Plain"}},
		{"my_name", []string{"my_name"}},
		{"my%name", []string{"my%name"}},
		{"%", []string{"my%name"}},
		{"_", []string{"my_name"}},
		{`\`, []string{`back\slash`}},
		{`k\s`, []string{`back\slash`}},
		{`\%`, nil},
		{"MY_NAME", []string{"my_name"}},
		{"nothing", nil},
	}
	for _, tc := range tests {
		got, total, err := db.ListBindings(ctx, admin.ID, tc.search, 20, 0)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, a := range tc.want {
			want = append(want, accounts[a])
		}
		if want == nil {
			want = []string{}
		}
		if total != len(tc.want) || !reflect.DeepEqual(ids(got), want) {
			t.Errorf("search %q = %v (total %d), want %v", tc.search, ids(got), total, want)
		}
	}
}

func TestBindingUpdate(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()
			admin, err := db.UserByUsername(ctx, "admin")
			if err != nil {
				t.Fatal(err)
			}
			github, err := db.PlatformByName(ctx, "GitHub")
			if err != nil {
				t.Fatal(err)
			}
			google, err := db.PlatformByName(ctx, "Google")
			if err != nil {
				t.Fatal(err)
			}
			alice := createBinding(t, db, admin.ID, github.ID, "update-alice")
			bob := createBinding(t, db, admin.ID, github.ID, "update-bob")

			clock.Advance(time.Minute)
			renamed, err := db.UpdateBinding(ctx, bob.ID, github.ID, "update-carol")
			if err != nil {
				t.Fatalf("rename: %v", err)
			}
			if renamed.ID != bob.ID || renamed.UserID != admin.ID || renamed.PlatformID != github.ID ||
				renamed.AccountName != "update-carol" || renamed.EncryptedSecret != bob.EncryptedSecret ||
				!renamed.CreatedAt.Equal(bob.CreatedAt) || !renamed.UpdatedAt.Equal(clock.Now()) ||
				!renamed.UpdatedAt.After(bob.UpdatedAt) || !reflect.DeepEqual(renamed.Platform, github) {
				t.Fatalf("renamed = %+v", renamed)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM "user_platforms" WHERE "id" = ? AND typeof("updatedAt") = 'integer'`, bob.ID); n != 1 {
				t.Fatal("updated timestamp is not an integer")
			}

			clock.Advance(time.Minute)
			moved, err := db.UpdateBinding(ctx, bob.ID, google.ID, "update-carol")
			if err != nil {
				t.Fatalf("move: %v", err)
			}
			if moved.PlatformID != google.ID || !reflect.DeepEqual(moved.Platform, google) ||
				!moved.UpdatedAt.Equal(clock.Now()) || !moved.UpdatedAt.After(renamed.UpdatedAt) {
				t.Fatalf("moved = %+v", moved)
			}
			if byID, err := db.BindingByID(ctx, bob.ID); err != nil || !reflect.DeepEqual(byID, moved) {
				t.Fatalf("BindingByID after move = %+v, %v", byID, err)
			}

			before := snapshotTable(t, db, "user_platforms")
			clock.Advance(time.Minute)
			if _, err := db.UpdateBinding(ctx, bob.ID, github.ID, "update-alice"); !errors.Is(err, ErrConflict) {
				t.Fatalf("clash: err = %v, want ErrConflict", err)
			}
			if _, err := db.UpdateBinding(ctx, "cunknown000000000000000000", github.ID, "x"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("unknown binding: err = %v, want ErrNotFound", err)
			}
			if _, err := db.UpdateBinding(ctx, bob.ID, "cunknown000000000000000000", "x"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("unknown platform: err = %v, want ErrNotFound", err)
			}
			if after := snapshotTable(t, db, "user_platforms"); !reflect.DeepEqual(after, before) {
				t.Fatal("a rejected update changed the bindings")
			}
			if got, err := db.BindingByID(ctx, alice.ID); err != nil || !reflect.DeepEqual(got, alice) {
				t.Fatalf("other binding changed: %+v, %v", got, err)
			}
		})
	}
}

func TestConcurrentAccessOnSingleConnection(t *testing.T) {
	db := openLegacy(t, nil)
	ctx := context.Background()
	errs := make(chan error, 64)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			if _, err := db.CreateBinding(ctx, NewBinding{UserID: legacyAdminID, PlatformID: legacyBitbucketID, AccountName: fmt.Sprintf("concurrent-%d", i), EncryptedSecret: "a:b:c"}); err != nil {
				errs <- err
			}
			if _, _, err := db.ListBindings(ctx, legacyAdminID, "concurrent", 100, 0); err != nil {
				errs <- err
			}
			if _, _, err := db.ListPlatforms(ctx, 10, 0); err != nil {
				errs <- err
			}
			if ok, err := db.SetRefreshTokenIfVersion(ctx, legacyAliceID, 0, fmt.Sprintf("token-%d", i)); err != nil || !ok {
				errs <- fmt.Errorf("set refresh token %d = %v, %w", i, ok, err)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if _, total, err := db.ListBindings(ctx, legacyAdminID, "concurrent", 100, 0); err != nil || total != 16 {
		t.Fatalf("total = %d, err = %v", total, err)
	}
}

// setBindingCreatedAtText 把绑定的 createdAt 改写为文本存储的 createdAt。
func setBindingCreatedAtText(t *testing.T, db *DB, id, createdAt string) {
	t.Helper()
	mustExec(t, db, `UPDATE "user_platforms" SET "createdAt" = ? WHERE "id" = ?`, createdAt, id)
	if n := queryInt(t, db, `SELECT count(*) FROM "user_platforms" WHERE "id" = ? AND typeof("createdAt") = 'text'`, id); n != 1 {
		t.Fatalf("binding %s: createdAt %q is not stored as text", id, createdAt)
	}
}

func TestBindingListOrdersTextTimestampsByInstant(t *testing.T) {
	base := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	clock := &fakeClock{now: base}
	db := openFresh(t, clock)
	ctx := context.Background()
	admin, err := db.UserByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	github, err := db.PlatformByName(ctx, "GitHub")
	if err != nil {
		t.Fatal(err)
	}
	createAt := func(account string, at time.Time) string {
		clock.Set(at)
		return createBinding(t, db, admin.ID, github.ID, account).ID
	}
	int1 := createAt("int-1", base.Add(time.Hour))
	int2 := createAt("int-2", base.Add(3*time.Hour))
	int3 := createAt("int-3", base.Add(5*time.Hour))
	tieFirst := createAt("tie-first", base.Add(6*time.Hour))
	tieSecond := createAt("tie-second", base.Add(6*time.Hour))
	clock.Set(base.Add(10 * time.Hour))
	textSQL := createBinding(t, db, admin.ID, github.ID, "text-sql").ID
	textGo := createBinding(t, db, admin.ID, github.ID, "text-go").ID
	textTie := createBinding(t, db, admin.ID, github.ID, "text-tie").ID
	textRFC := createBinding(t, db, admin.ID, github.ID, "text-rfc").ID
	setBindingCreatedAtText(t, db, textSQL, "2027-01-15 02:00:00")
	setBindingCreatedAtText(t, db, textGo, base.Add(4*time.Hour).In(time.FixedZone("CET", 3600)).String())
	setBindingCreatedAtText(t, db, textTie, "2027-01-15 01:00:00.000")
	setBindingCreatedAtText(t, db, textRFC, "2027-01-14T23:00:00Z")

	want := []string{tieSecond, tieFirst, int3, textGo, int2, textSQL, textTie, int1, textRFC}
	list, total, err := db.ListBindings(ctx, admin.ID, "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != len(want) || !reflect.DeepEqual(ids(list), want) {
		t.Fatalf("list = %v (total %d), want %v", ids(list), total, want)
	}
	for i := 1; i < len(list); i++ {
		if list[i].CreatedAt.After(list[i-1].CreatedAt) {
			t.Fatalf("row %d (%v) is newer than row %d (%v)", i, list[i].CreatedAt, i-1, list[i-1].CreatedAt)
		}
	}
	page, _, err := db.ListBindings(ctx, admin.ID, "", 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids(page), want[3:6]) {
		t.Fatalf("page = %v, want %v", ids(page), want[3:6])
	}
	searched, _, err := db.ListBindings(ctx, admin.ID, "text-", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids(searched), []string{textGo, textSQL, textTie, textRFC}) {
		t.Fatalf("search = %v", ids(searched))
	}
}
