package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"regexp"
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
	db := openTest(t, filepath.Join(t.TempDir(), "otp.db"), clock)
	ctx := context.Background()
	if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash}); err != nil {
		t.Fatal(err)
	}
	legacy := openTest(t, copyLegacyDB(t), nil)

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
	if admin.PasswordHash != "hashed:admin123" || !admin.IsActive || admin.RefreshToken != nil {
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
	if v := queryInt(t, db, `SELECT count(*) FROM schema_migrations WHERE version = 1 AND appliedAt = ?`, clock.Now().UnixMilli()); v != 1 {
		t.Fatalf("schema_migrations version 1 rows = %d", v)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = '_prisma_migrations'`); n != 0 {
		t.Fatalf("_prisma_migrations must not be created")
	}
}

func TestPrepareAdoptsLegacyDatabaseWithoutChangingRows(t *testing.T) {
	db := openTest(t, copyLegacyDB(t), nil)
	ctx := context.Background()
	tables := append(append([]string{}, appTables...), "_prisma_migrations")
	before := map[string][]string{}
	for _, tbl := range tables {
		before[tbl] = snapshotTable(t, db, tbl)
	}
	schemaBefore := schemaEntries(t, db)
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
		if after := snapshotTable(t, db, tbl); !reflect.DeepEqual(before[tbl], after) {
			t.Errorf("%s changed:\n before %v\n after  %v", tbl, before[tbl], after)
		}
	}
	if len(before["users"]) != 4 || len(before["platforms"]) != 12 || len(before["user_platforms"]) != 17 || len(before["_prisma_migrations"]) != 1 {
		t.Fatalf("unexpected fixture sizes: %d users, %d platforms, %d bindings, %d migrations",
			len(before["users"]), len(before["platforms"]), len(before["user_platforms"]), len(before["_prisma_migrations"]))
	}
	if !reflect.DeepEqual(schemaBefore, schemaEntries(t, db)) {
		t.Error("schema of application tables changed")
	}
	if got := snapshotTable(t, db, "schema_migrations"); len(got) != 1 || got[0][:2] != "1|" {
		t.Fatalf("schema_migrations = %v, want version 1 only", got)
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
	db := openTest(t, filepath.Join(t.TempDir(), "otp.db"), nil)
	if err := db.Prepare(context.Background(), PrepareOptions{}); err == nil {
		t.Fatal("expected an error without HashPassword")
	}
	if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE type = 'table'`); n != 0 {
		t.Fatalf("failed preparation left %d tables behind", n)
	}
}

func TestPrepareRollsBackOnHashFailure(t *testing.T) {
	db := openTest(t, filepath.Join(t.TempDir(), "otp.db"), nil)
	boom := errors.New("boom")
	err := db.Prepare(context.Background(), PrepareOptions{HashPassword: func(string) (string, error) { return "", boom }})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapping boom", err)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE type = 'table'`); n != 0 {
		t.Fatalf("failed preparation left %d tables behind", n)
	}
}
