package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// appTables 是应用自己的三张表。
var appTables = []string{"users", "platforms", "user_platforms"}

// schemaEntries 读取 sqlite_master 中属于应用三张表的表与索引定义，键为对象名。
func schemaEntries(t *testing.T, db *DB) map[string]sql.NullString {
	t.Helper()
	rows, err := db.sql.QueryContext(context.Background(),
		`SELECT name, sql FROM sqlite_master WHERE tbl_name IN ('users', 'platforms', 'user_platforms')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]sql.NullString{}
	for rows.Next() {
		var (
			name string
			def  sql.NullString
		)
		if err := rows.Scan(&name, &def); err != nil {
			t.Fatal(err)
		}
		out[name] = def
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPrepareEmptyDatabaseMatchesLegacySchemaAndSeeds(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1763629534111)}
	db := openTest(t, filepath.Join(t.TempDir(), "data.db"), clock)
	ctx := context.Background()
	if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash, AdminPassword: testAdminPassword}); err != nil {
		t.Fatal(err)
	}
	legacy := openLegacy(t, nil)

	got, want := schemaEntries(t, db), schemaEntries(t, legacy)
	if len(want) != 12 {
		t.Fatalf("legacy schema has %d entries, want 12 (3 tables, 3 autoindexes, 6 indexes)", len(want))
	}
	if !reflect.DeepEqual(got, want) {
		for name, def := range want {
			if got[name] != def {
				t.Errorf("%s:\n got  %q\n want %q", name, got[name].String, def.String)
			}
		}
		for name := range got {
			if _, ok := want[name]; !ok {
				t.Errorf("unexpected schema object %s", name)
			}
		}
	}

	users := snapshotTable(t, db, "users")
	if len(users) != 1 {
		t.Fatalf("users = %v, want one admin", users)
	}
	admin, err := db.UserByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if admin.PasswordHash != "hashed:"+testAdminPassword || !admin.IsActive || admin.RefreshToken != nil || admin.TokenVersion != 0 || admin.SecondaryPasswordHash != "" {
		t.Fatalf("admin = %+v", admin)
	}
	if !admin.CreatedAt.Equal(clock.Now()) || !admin.UpdatedAt.Equal(clock.Now()) {
		t.Fatalf("admin timestamps = %v / %v", admin.CreatedAt, admin.UpdatedAt)
	}
	if !regexp.MustCompile(`^c[a-z0-9]{24}$`).MatchString(admin.ID) {
		t.Fatalf("admin id %q is not cuid-shaped", admin.ID)
	}

	platforms, total, err := db.ListPlatforms(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range platforms {
		names = append(names, p.Name)
	}
	if total != 4 || !reflect.DeepEqual(names, []string{"GitHub", "Google", "Microsoft", "Facebook"}) {
		t.Fatalf("platforms = %v (total %d)", names, total)
	}

	for _, q := range []string{
		`SELECT count(*) FROM "users" WHERE typeof("createdAt") != 'integer' OR typeof("updatedAt") != 'integer' OR typeof("isActive") != 'integer'`,
		`SELECT count(*) FROM "platforms" WHERE typeof("createdAt") != 'integer' OR typeof("updatedAt") != 'integer'`,
	} {
		if n := queryInt(t, db, q); n != 0 {
			t.Errorf("%s = %d, want 0", q, n)
		}
	}
	if got := snapshotTable(t, db, "schema_migrations"); !reflect.DeepEqual(got, []string{
		fmt.Sprintf("1|%d", clock.Now().UnixMilli()),
		fmt.Sprintf("2|%d", clock.Now().UnixMilli()),
		fmt.Sprintf("3|%d", clock.Now().UnixMilli()),
	}) {
		t.Fatalf("schema_migrations = %v, want versions 1 to 3 applied now", got)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE "secondaryPassword" IS NOT NULL`); n != 0 {
		t.Fatalf("%d users have a secondaryPassword after seeding", n)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = '_prisma_migrations'`); n != 0 {
		t.Fatalf("_prisma_migrations must not be created")
	}
}

// tokenVersionColumnDef 是迁移 2 追加到 users 定义末尾的列定义。
const tokenVersionColumnDef = `, "tokenVersion" INTEGER NOT NULL DEFAULT 0)`

// secondaryPasswordColumnDef 是迁移 3 追加到 users 定义末尾的列定义。
const secondaryPasswordColumnDef = `, "secondaryPassword" TEXT)`

// allSchemaEntries 读取 sqlite_master 中除 schema_migrations 外的全部对象定义，键为对象名。
func allSchemaEntries(t *testing.T, db *DB) map[string]sql.NullString {
	t.Helper()
	rows, err := db.sql.QueryContext(context.Background(), `SELECT name, sql FROM sqlite_master WHERE tbl_name != 'schema_migrations'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]sql.NullString{}
	for rows.Next() {
		var (
			name string
			def  sql.NullString
		)
		if err := rows.Scan(&name, &def); err != nil {
			t.Fatal(err)
		}
		out[name] = def
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestPrepareAdoptsLegacyDatabaseKeepingRows 对应任务 2.1 与场景 “Startup leaves existing data untouched”：除清空的 refreshToken 与新增的 tokenVersion、secondaryPassword 外，四张表的每一列、索引与 _prisma_migrations 记录都不变。
func TestPrepareAdoptsLegacyDatabaseKeepingRows(t *testing.T) {
	db := openTest(t, copyLegacyDB(t), nil)
	ctx := context.Background()
	tables := append(append([]string{}, appTables...), "_prisma_migrations")
	kept := map[string][]string{}
	before := map[string][]string{}
	for _, tbl := range tables {
		cols, err := tableColumns(ctx, db.sql, tbl)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cols {
			if !(tbl == "users" && c == "refreshToken") {
				kept[tbl] = append(kept[tbl], c)
			}
		}
		before[tbl] = snapshotColumns(t, db, tbl, kept[tbl])
	}
	usersColumnsBefore, err := tableColumns(ctx, db.sql, "users")
	if err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE "refreshToken" IS NOT NULL`); n == 0 {
		t.Fatal("fixture has no stored refresh token to clear")
	}
	schemaBefore := allSchemaEntries(t, db)
	hashCalled := false
	hash := func(p string) (string, error) {
		hashCalled = true
		return fakeHash(p)
	}

	if err := db.Prepare(ctx, PrepareOptions{HashPassword: hash}); err != nil {
		t.Fatal(err)
	}

	if hashCalled {
		t.Error("adoption must not seed and therefore must not hash a password")
	}
	for _, tbl := range tables {
		if after := snapshotColumns(t, db, tbl, kept[tbl]); !reflect.DeepEqual(before[tbl], after) {
			t.Errorf("%s changed:\n before %v\n after  %v", tbl, before[tbl], after)
		}
	}
	if len(before["users"]) != 4 || len(before["platforms"]) != 12 || len(before["user_platforms"]) != 17 || len(before["_prisma_migrations"]) != 1 {
		t.Fatalf("unexpected fixture sizes: %d users, %d platforms, %d bindings, %d migrations",
			len(before["users"]), len(before["platforms"]), len(before["user_platforms"]), len(before["_prisma_migrations"]))
	}
	if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE "refreshToken" IS NOT NULL`); n != 0 {
		t.Errorf("%d users still have a stored refresh token", n)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE typeof("tokenVersion") != 'integer' OR "tokenVersion" != 0`); n != 0 {
		t.Errorf("%d users have a tokenVersion other than integer 0", n)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE "secondaryPassword" IS NOT NULL`); n != 0 {
		t.Errorf("%d users have a secondaryPassword after adoption", n)
	}
	usersColumnsAfter, err := tableColumns(ctx, db.sql, "users")
	if err != nil {
		t.Fatal(err)
	}
	if want := append(append([]string{}, usersColumnsBefore...), "tokenVersion", "secondaryPassword"); !reflect.DeepEqual(usersColumnsAfter, want) {
		t.Errorf("users columns = %v, want %v", usersColumnsAfter, want)
	}
	schemaAfter := allSchemaEntries(t, db)
	wantSchema := map[string]sql.NullString{}
	for name, def := range schemaBefore {
		wantSchema[name] = def
	}
	usersDef := schemaBefore["users"].String
	wantSchema["users"] = sql.NullString{String: strings.TrimSuffix(strings.TrimSuffix(usersDef, ")")+tokenVersionColumnDef, ")") + secondaryPasswordColumnDef, Valid: true}
	if !reflect.DeepEqual(schemaAfter, wantSchema) {
		t.Errorf("schema changed beyond the added columns:\n before %v\n after  %v", schemaBefore, schemaAfter)
	}
	if got := snapshotColumns(t, db, "schema_migrations", []string{"version"}); !reflect.DeepEqual(got, []string{"1", "2", "3"}) {
		t.Fatalf("schema_migrations versions = %v, want 1 to 3", got)
	}
}

// TestPrepareAppliesMigration2Once 对应任务 2.1：迁移 2 在新库与早期版本的库上都只执行一次，并记录在 schema_migrations。
func TestPrepareAppliesMigration2Once(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			ctx := context.Background()
			if got := snapshotTable(t, db, "schema_migrations"); !reflect.DeepEqual(got, []string{"1|1800000000000", "2|1800000000000", "3|1800000000000"}) {
				t.Fatalf("schema_migrations = %v", got)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('users') WHERE name = 'tokenVersion' AND type = 'INTEGER' AND "notnull" = 1 AND dflt_value = '0'`); n != 1 {
				t.Fatalf("users.tokenVersion column missing or not INTEGER NOT NULL DEFAULT 0")
			}
			admin, err := db.UserByUsername(ctx, "admin")
			if err != nil {
				t.Fatal(err)
			}
			token := "kept-token"
			mustSetRefreshToken(t, db, admin.ID, token)
			if ok, err := db.RevokeRefreshToken(ctx, admin.ID, token); err != nil || !ok {
				t.Fatalf("RevokeRefreshToken = %v, %v", ok, err)
			}
			mustSetRefreshToken(t, db, admin.ID, token)
			before := snapshotTable(t, db, "users")
			clock.Advance(time.Hour)
			if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash}); err != nil {
				t.Fatal(err)
			}
			if after := snapshotTable(t, db, "users"); !reflect.DeepEqual(before, after) {
				t.Fatalf("second Prepare changed users:\n before %v\n after  %v", before, after)
			}
			u, err := db.UserByID(ctx, admin.ID)
			if err != nil {
				t.Fatal(err)
			}
			if u.RefreshToken == nil || *u.RefreshToken != HashRefreshToken(token) || u.TokenVersion != 1 {
				t.Fatalf("admin after second Prepare = %+v", u)
			}
			if got := snapshotTable(t, db, "schema_migrations"); !reflect.DeepEqual(got, []string{"1|1800000000000", "2|1800000000000", "3|1800000000000"}) {
				t.Fatalf("schema_migrations after second Prepare = %v", got)
			}
		})
	}
}

// prepareThrough 只用前 n 个迁移步骤对 db 执行 Prepare，得到上一个版本启动后留下的数据库。
func prepareThrough(t *testing.T, db *DB, n int) {
	t.Helper()
	saved := migrations
	migrations = migrations[:n]
	defer func() { migrations = saved }()
	if err := db.Prepare(context.Background(), PrepareOptions{HashPassword: fakeHash, AdminPassword: testAdminPassword}); err != nil {
		t.Fatalf("Prepare through migration %d: %v", n, err)
	}
}

// otherTables 返回除 users 与 schema_migrations 外的全部表名。
func otherTables(t *testing.T, db *DB) []string {
	t.Helper()
	rows, err := db.sql.QueryContext(context.Background(),
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT IN ('users', 'schema_migrations') ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// userIDs 按 rowid 顺序返回全部用户 id。
func userIDs(t *testing.T, db *DB) []string {
	t.Helper()
	var out []string
	for _, v := range snapshotColumns(t, db, "users", []string{"id"}) {
		out = append(out, strings.Trim(v, "'"))
	}
	return out
}

// TestPrepareMigration3KeepsPreviousVersionData 对应场景 “Upgrade from the previous version”：迁移 3 只追加一个全为 NULL 的 secondaryPassword 列，已存储的 refreshToken 与其他所有值、表和索引都不变。
func TestPrepareMigration3KeepsPreviousVersionData(t *testing.T) {
	for name, path := range map[string]func(*testing.T) string{
		"fresh":  func(t *testing.T) string { return filepath.Join(t.TempDir(), "data.db") },
		"legacy": copyLegacyDB,
	} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := openTest(t, path(t), clock)
			ctx := context.Background()
			prepareThrough(t, db, 2)
			if n := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('users') WHERE name = 'secondaryPassword'`); n != 0 {
				t.Fatal("previous-version database already has users.secondaryPassword")
			}
			ids := userIDs(t, db)
			for _, id := range ids {
				mustSetRefreshToken(t, db, id, "token-"+id)
			}
			if ok, err := db.RevokeRefreshToken(ctx, ids[0], "token-"+ids[0]); err != nil || !ok {
				t.Fatalf("RevokeRefreshToken = %v, %v", ok, err)
			}
			mustSetRefreshToken(t, db, ids[0], "token-"+ids[0])

			usersColumnsBefore, err := tableColumns(ctx, db.sql, "users")
			if err != nil {
				t.Fatal(err)
			}
			usersBefore := snapshotTable(t, db, "users")
			tables := otherTables(t, db)
			before := map[string][]string{}
			for _, tbl := range tables {
				before[tbl] = snapshotTable(t, db, tbl)
			}
			schemaBefore := allSchemaEntries(t, db)
			migrationsBefore := snapshotTable(t, db, "schema_migrations")

			clock.Advance(time.Hour)
			if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash}); err != nil {
				t.Fatal(err)
			}

			usersColumnsAfter, err := tableColumns(ctx, db.sql, "users")
			if err != nil {
				t.Fatal(err)
			}
			if want := append(append([]string{}, usersColumnsBefore...), "secondaryPassword"); !reflect.DeepEqual(usersColumnsAfter, want) {
				t.Fatalf("users columns = %v, want %v", usersColumnsAfter, want)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('users') WHERE name = 'secondaryPassword' AND type = 'TEXT' AND "notnull" = 0 AND dflt_value IS NULL`); n != 1 {
				t.Fatal("users.secondaryPassword is not a nullable TEXT column without a default")
			}
			if after := snapshotColumns(t, db, "users", usersColumnsBefore); !reflect.DeepEqual(usersBefore, after) {
				t.Errorf("users changed:\n before %v\n after  %v", usersBefore, after)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM "users" WHERE typeof("secondaryPassword") != 'null'`); n != 0 {
				t.Errorf("%d users have a non-NULL secondaryPassword", n)
			}
			for _, id := range ids {
				u, err := db.UserByID(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				if u.RefreshToken == nil || *u.RefreshToken != HashRefreshToken("token-"+id) || u.SecondaryPasswordHash != "" {
					t.Errorf("user %s after migration 3 = %+v", id, u)
				}
			}
			if u, err := db.UserByID(ctx, ids[0]); err != nil || u.TokenVersion != 1 {
				t.Errorf("first user tokenVersion = %d, %v; want 1", u.TokenVersion, err)
			}
			for _, tbl := range tables {
				if after := snapshotTable(t, db, tbl); !reflect.DeepEqual(before[tbl], after) {
					t.Errorf("%s changed:\n before %v\n after  %v", tbl, before[tbl], after)
				}
			}
			wantSchema := map[string]sql.NullString{}
			for name, def := range schemaBefore {
				wantSchema[name] = def
			}
			wantSchema["users"] = sql.NullString{String: strings.TrimSuffix(schemaBefore["users"].String, ")") + secondaryPasswordColumnDef, Valid: true}
			if schemaAfter := allSchemaEntries(t, db); !reflect.DeepEqual(schemaAfter, wantSchema) {
				t.Errorf("schema changed beyond the added column:\n want %v\n got  %v", wantSchema, schemaAfter)
			}
			if got, want := snapshotTable(t, db, "schema_migrations"), append(migrationsBefore, fmt.Sprintf("3|%d", clock.Now().UnixMilli())); !reflect.DeepEqual(got, want) {
				t.Fatalf("schema_migrations = %v, want %v", got, want)
			}
		})
	}
}

// TestPrepareAppliesMigration3Once 确认迁移 3 在新库与早期版本的库上都只执行一次，再次 Prepare 不改动已设置的 secondaryPassword。
func TestPrepareAppliesMigration3Once(t *testing.T) {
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
			if err := db.SetSecondaryPassword(ctx, admin.ID, "hashed:Second-123"); err != nil {
				t.Fatal(err)
			}
			before := snapshotTable(t, db, "users")
			migrationsBefore := snapshotTable(t, db, "schema_migrations")
			clock.Advance(time.Hour)
			if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash}); err != nil {
				t.Fatal(err)
			}
			if after := snapshotTable(t, db, "users"); !reflect.DeepEqual(before, after) {
				t.Fatalf("second Prepare changed users:\n before %v\n after  %v", before, after)
			}
			if got := snapshotTable(t, db, "schema_migrations"); !reflect.DeepEqual(got, migrationsBefore) {
				t.Fatalf("schema_migrations after second Prepare = %v, want %v", got, migrationsBefore)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM pragma_table_info('users') WHERE name = 'secondaryPassword'`); n != 1 {
				t.Fatalf("users has %d secondaryPassword columns, want 1", n)
			}
			u, err := db.UserByID(ctx, admin.ID)
			if err != nil {
				t.Fatal(err)
			}
			if u.SecondaryPasswordHash != "hashed:Second-123" || u.RefreshToken == nil || *u.RefreshToken != HashRefreshToken("kept-token") {
				t.Fatalf("admin after second Prepare = %+v", u)
			}
		})
	}
}

func TestPrepareDoesNotReseedRenamedAdminOrDeletedPlatform(t *testing.T) {
	check := func(t *testing.T, db *DB) {
		t.Helper()
		ctx := context.Background()
		mustExec(t, db, `UPDATE "users" SET "username" = 'root' WHERE "username" = 'admin'`)
		mustExec(t, db, `DELETE FROM "platforms" WHERE "name" = 'Facebook'`)
		if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.UserByUsername(ctx, "admin"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("admin user: err = %v, want ErrNotFound", err)
		}
		if _, err := db.PlatformByName(ctx, "Facebook"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Facebook platform: err = %v, want ErrNotFound", err)
		}
	}
	t.Run("legacy copy before adoption", func(t *testing.T) {
		check(t, openTest(t, copyLegacyDB(t), nil))
	})
	t.Run("fresh database after first preparation", func(t *testing.T) {
		check(t, openFresh(t, nil))
	})
}

func TestPrepareIsIdempotent(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *fakeClock) *DB{"fresh": openFresh, "legacy": openLegacy} {
		t.Run(name, func(t *testing.T) {
			clock := &fakeClock{now: time.UnixMilli(1800000000000)}
			db := open(t, clock)
			tables := append(append([]string{}, appTables...), "schema_migrations")
			before := map[string][]string{}
			for _, tbl := range tables {
				before[tbl] = snapshotTable(t, db, tbl)
			}
			clock.Advance(time.Hour)
			if err := db.Prepare(context.Background(), PrepareOptions{}); err != nil {
				t.Fatal(err)
			}
			for _, tbl := range tables {
				if after := snapshotTable(t, db, tbl); !reflect.DeepEqual(before[tbl], after) {
					t.Errorf("%s changed on second Prepare", tbl)
				}
			}
		})
	}
}

func TestPrepareRequiresHashForSeeding(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "data.db"), nil)
	if err := db.Prepare(context.Background(), PrepareOptions{}); err == nil {
		t.Fatal("expected an error without HashPassword")
	}
	if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE type = 'table'`); n != 0 {
		t.Fatalf("failed preparation left %d tables behind", n)
	}
}

func TestPrepareRollsBackOnHashFailure(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "data.db"), nil)
	boom := errors.New("boom")
	err := db.Prepare(context.Background(), PrepareOptions{HashPassword: func(string) (string, error) { return "", boom }})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapping boom", err)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE type = 'table'`); n != 0 {
		t.Fatalf("failed preparation left %d tables behind", n)
	}
}

// testAdminPassword 是测试用、满足长度要求的 ADMIN_PASSWORD。
const testAdminPassword = "store-test-admin-password"

// generatedPasswordPattern 匹配生成的 20 位字母数字管理员密码。
var generatedPasswordPattern = regexp.MustCompile(`^[A-Za-z0-9]{20}$`)

// stableUserColumns 是迁移 2 与迁移 3 不会改动的 users 列。
var stableUserColumns = []string{"id", "username", "password", "isActive", "createdAt", "updatedAt"}

// adminPasswordHash 读取 admin 用户存储的密码哈希。
func adminPasswordHash(t *testing.T, db *DB) string {
	t.Helper()
	return queryString(t, db, `SELECT "password" FROM "users" WHERE "username" = 'admin'`)
}

// TestPrepareSeedsAdminFromAdminPassword 对应首次初始化场景 “Empty data volume”：管理员密码取自 ADMIN_PASSWORD 且不生成密码。
func TestPrepareSeedsAdminFromAdminPassword(t *testing.T) {
	for _, password := range []string{testAdminPassword, "十二个字符的管理员密码测试"} {
		t.Run(password, func(t *testing.T) {
			db := openTest(t, filepath.Join(t.TempDir(), "data.db"), nil)
			generated := 0
			err := db.Prepare(context.Background(), PrepareOptions{
				HashPassword:             fakeHash,
				AdminPassword:            password,
				OnAdminPasswordGenerated: func(string) { generated++ },
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := adminPasswordHash(t, db); got != "hashed:"+password {
				t.Fatalf("admin password hash = %q, want hashed:%s", got, password)
			}
			if generated != 0 {
				t.Fatalf("OnAdminPasswordGenerated called %d times, want 0", generated)
			}
			if n := queryInt(t, db, `SELECT count(*) FROM "platforms"`); n != int64(len(SeedPlatforms)) {
				t.Fatalf("platforms = %d, want %d", n, len(SeedPlatforms))
			}
		})
	}
}

// TestPrepareGeneratesAdminPasswordOnce 对应首次初始化场景 “Empty data volume without an administrator password”：生成的密码只报告一次且不是 admin123。
func TestPrepareGeneratesAdminPasswordOnce(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "data.db"), nil)
	var reported []string
	opts := PrepareOptions{
		HashPassword:             fakeHash,
		OnAdminPasswordGenerated: func(p string) { reported = append(reported, p) },
	}
	if err := db.Prepare(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if len(reported) != 1 {
		t.Fatalf("OnAdminPasswordGenerated called %d times, want 1", len(reported))
	}
	password := reported[0]
	if !generatedPasswordPattern.MatchString(password) {
		t.Fatalf("generated password %q is not 20 alphanumeric characters", password)
	}
	if got := adminPasswordHash(t, db); got != "hashed:"+password || got == "hashed:admin123" {
		t.Fatalf("admin password hash = %q, want hashed:<generated>", got)
	}
	if err := db.Prepare(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if len(reported) != 1 {
		t.Fatalf("second Prepare reported a password again: %v", reported)
	}
}

// TestPrepareRejectsShortAdminPassword 对应首次初始化场景 “Administrator password too short”：按字符计数，拒绝时不留下任何表且错误不含取值。
func TestPrepareRejectsShortAdminPassword(t *testing.T) {
	for i, password := range []string{"admin123", "elevenchars", "密码密码密码密码密码密"} {
		t.Run(fmt.Sprintf("case %d", i), func(t *testing.T) {
			db := openTest(t, filepath.Join(t.TempDir(), "data.db"), nil)
			hashed := false
			err := db.Prepare(context.Background(), PrepareOptions{
				HashPassword:  func(p string) (string, error) { hashed = true; return fakeHash(p) },
				AdminPassword: password,
			})
			if err == nil {
				t.Fatal("Prepare succeeded, want error")
			}
			if !strings.Contains(err.Error(), "ADMIN_PASSWORD") || strings.Contains(err.Error(), password) {
				t.Fatalf("error %q does not name ADMIN_PASSWORD or contains the value", err)
			}
			if hashed {
				t.Fatal("password was hashed before the length check")
			}
			if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE type = 'table'`); n != 0 {
				t.Fatalf("rejected preparation left %d tables behind", n)
			}
		})
	}
}

// TestPrepareIgnoresAdminPasswordOnInitializedDatabase 对应首次初始化场景 “Administrator password on an initialized database”：已有库的密码不变。
func TestPrepareIgnoresAdminPasswordOnInitializedDatabase(t *testing.T) {
	for name, open := range map[string]func(*testing.T) *DB{
		"legacy": func(t *testing.T) *DB { return openTest(t, copyLegacyDB(t), nil) },
		"fresh":  func(t *testing.T) *DB { return openFresh(t, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			db := open(t)
			before := snapshotColumns(t, db, "users", stableUserColumns)
			generated := 0
			for _, password := range []string{"short", testAdminPassword} {
				err := db.Prepare(context.Background(), PrepareOptions{
					HashPassword:             fakeHash,
					AdminPassword:            password,
					OnAdminPasswordGenerated: func(string) { generated++ },
				})
				if err != nil {
					t.Fatalf("Prepare with ADMIN_PASSWORD %q: %v", password, err)
				}
			}
			if after := snapshotColumns(t, db, "users", stableUserColumns); !reflect.DeepEqual(before, after) {
				t.Fatalf("users changed:\n before %v\n after  %v", before, after)
			}
			if generated != 0 {
				t.Fatalf("OnAdminPasswordGenerated called %d times, want 0", generated)
			}
		})
	}
}

func TestPrepareDoesNotReportPasswordWhenRolledBack(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "data.db"), nil)
	boom := errors.New("boom")
	reported := 0
	err := db.Prepare(context.Background(), PrepareOptions{
		HashPassword:             func(string) (string, error) { return "", boom },
		OnAdminPasswordGenerated: func(string) { reported++ },
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapping boom", err)
	}
	if reported != 0 {
		t.Fatalf("OnAdminPasswordGenerated called %d times after a rollback", reported)
	}
}

func TestInitialized(t *testing.T) {
	ctx := context.Background()
	db := openTest(t, filepath.Join(t.TempDir(), "data.db"), nil)
	if ok, err := db.Initialized(ctx); err != nil || ok {
		t.Fatalf("empty database Initialized = %v, %v; want false", ok, err)
	}
	if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash}); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Initialized(ctx); err != nil || !ok {
		t.Fatalf("prepared database Initialized = %v, %v; want true", ok, err)
	}
	legacy := openTest(t, copyLegacyDB(t), nil)
	if ok, err := legacy.Initialized(ctx); err != nil || !ok {
		t.Fatalf("legacy database Initialized = %v, %v; want true", ok, err)
	}
}

func TestCheckAdminPassword(t *testing.T) {
	tests := []struct {
		password string
		wantErr  bool
	}{
		{"", true},
		{"admin123", true},
		{"elevenchars", true},
		{"twelve-chars", false},
		{"密码密码密码密码密码密", true},
		{"密码密码密码密码密码密码", false},
	}
	for _, tc := range tests {
		err := CheckAdminPassword(tc.password)
		if (err != nil) != tc.wantErr {
			t.Errorf("CheckAdminPassword(%q) = %v, wantErr %v", tc.password, err, tc.wantErr)
		}
		if err != nil && (!strings.Contains(err.Error(), "ADMIN_PASSWORD") || (tc.password != "" && strings.Contains(err.Error(), tc.password))) {
			t.Errorf("error %q does not name ADMIN_PASSWORD or contains the value", err)
		}
	}
}

func TestGenerateAdminPassword(t *testing.T) {
	seen := map[string]bool{}
	chars := map[rune]bool{}
	for range 500 {
		p, err := GenerateAdminPassword()
		if err != nil {
			t.Fatal(err)
		}
		if !generatedPasswordPattern.MatchString(p) {
			t.Fatalf("generated password %q is not 20 alphanumeric characters", p)
		}
		if seen[p] {
			t.Fatalf("generated password %q twice", p)
		}
		seen[p] = true
		for _, r := range p {
			chars[r] = true
		}
	}
	if len(chars) != len(adminPasswordAlphabet) {
		t.Fatalf("500 passwords used %d distinct characters, want all %d", len(chars), len(adminPasswordAlphabet))
	}
	if adminPasswordByteLimit != 248 {
		t.Fatalf("adminPasswordByteLimit = %d, want 248", adminPasswordByteLimit)
	}
}
