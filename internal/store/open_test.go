package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDriverReturnsInt64ForIntegerDatetime(t *testing.T) {
	db := openTest(t, copyLegacyDB(t), nil)
	ctx := context.Background()

	var raw any
	if err := db.sql.QueryRowContext(ctx, `SELECT "createdAt" FROM "platforms" WHERE "id" = 'cmx69azdq0002y3e9o9acz906'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	t.Logf("integer in DATETIME column scans into any as %T (%v)", raw, raw)
	if v, ok := raw.(int64); !ok || v != 1796223853214 {
		t.Fatalf("got %T %v, want int64 1796223853214", raw, raw)
	}

	mustExec(t, db, `UPDATE "platforms" SET "createdAt" = '2025-11-20 09:05:34' WHERE "id" = 'cmx69azdq0002y3e9o9acz906'`)
	if err := db.sql.QueryRowContext(ctx, `SELECT "createdAt" FROM "platforms" WHERE "id" = 'cmx69azdq0002y3e9o9acz906'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	t.Logf("text in DATETIME column scans into any as %T (%v)", raw, raw)
	if v, ok := raw.(time.Time); !ok || !v.Equal(time.Date(2025, 11, 20, 9, 5, 34, 0, time.UTC)) {
		t.Fatalf("got %T %v, want time.Time 2025-11-20T09:05:34Z", raw, raw)
	}
}

func TestResolveDatabasePath(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := func() (string, error) { return "/root", nil }
	tests := []struct {
		url  string
		want string
	}{
		{"file:/root/.WebTOTP/data.db", "/root/.WebTOTP/data.db"},
		{"", "/root/.WebTOTP/data.db"},
		{"file:", "/root/.WebTOTP/data.db"},
		{"file:/data/data.db?connection_limit=1&socket_timeout=10", "/data/data.db"},
		{"/data/data.db", "/data/data.db"},
		{"/data/data.db?mode=rwc", "/data/data.db"},
		{"file:./dev.db", filepath.Join(cwd, "dev.db")},
		{"dev.db", filepath.Join(cwd, "dev.db")},
		{"file:/data/../data/a b#c.db", "/data/a b#c.db"},
	}
	for _, tc := range tests {
		got, err := ResolveDatabasePath(tc.url, home)
		if err != nil {
			t.Errorf("ResolveDatabasePath(%q): %v", tc.url, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ResolveDatabasePath(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}
}

func TestResolveDatabasePathHomeError(t *testing.T) {
	failing := func() (string, error) { return "", errors.New("no home") }
	if _, err := ResolveDatabasePath("", failing); err == nil {
		t.Fatal("expected error when the home directory is unavailable")
	}
	if got, err := ResolveDatabasePath("file:/x/y.db", failing); err != nil || got != "/x/y.db" {
		t.Fatalf("explicit path must not consult home: %q, %v", got, err)
	}
}

func TestResolveDatabasePathDefaultsToHOME(t *testing.T) {
	t.Setenv("HOME", "/root")
	got, err := ResolveDatabasePath("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "/root/.WebTOTP/data.db" {
		t.Fatalf("got %q", got)
	}
}

func TestOpenCreatesParentDirectoriesAndEnablesForeignKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "deeper", "data.db")
	db := openTest(t, path, nil)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file not created: %v", err)
	}
	if db.Path() != path {
		t.Fatalf("Path() = %q, want %q", db.Path(), path)
	}
	if fk := queryInt(t, db, `PRAGMA foreign_keys`); fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}
	if bt := queryInt(t, db, `PRAGMA busy_timeout`); bt != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", bt)
	}
	if n := db.sql.Stats().MaxOpenConnections; n != 1 {
		t.Fatalf("MaxOpenConnections = %d, want 1", n)
	}
}

func TestOpenPathWithSpecialCharacters(t *testing.T) {
	for _, name := range []string{"with space", "hash#dir", "query?dir", "percent%20dir", "mixed ?#%&=+ dir"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), name)
			path := filepath.Join(dir, "my otp#1.db")
			db := openTest(t, path, nil)
			if err := db.Prepare(context.Background(), PrepareOptions{HashPassword: fakeHash}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("database not at the exact path: %v", err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.Name() != "my otp#1.db" {
					t.Errorf("unexpected file %q next to the database", e.Name())
				}
			}
			if fk := queryInt(t, db, `PRAGMA foreign_keys`); fk != 1 {
				t.Fatalf("foreign_keys = %d, want 1", fk)
			}
		})
	}
}

func TestOpenUnwritableLocationNamesPath(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	readonly := filepath.Join(t.TempDir(), "readonly")
	if err := os.Mkdir(readonly, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readonly, 0o755) })

	for _, path := range []string{
		filepath.Join(readonly, "sub", "data.db"),
		filepath.Join(readonly, "data.db"),
	} {
		db, err := Open(context.Background(), path, Options{})
		if err == nil {
			_ = db.Close()
			t.Fatalf("Open(%q) succeeded, want error", path)
		}
		if !strings.Contains(err.Error(), path) {
			t.Errorf("error %q does not name %q", err, path)
		}
	}
}

func TestLegacyJournalModeUnchanged(t *testing.T) {
	path := copyLegacyDB(t)
	ctx := context.Background()
	db, err := Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Prepare(ctx, PrepareOptions{HashPassword: fakeHash}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreatePlatform(ctx, "Journal"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.ListPlatforms(ctx, 10, 0); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(path + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s exists after close (err=%v)", path+suffix, err)
		}
	}
	reopened := openTest(t, path, nil)
	if mode := queryString(t, reopened, `PRAGMA journal_mode`); mode != "delete" {
		t.Fatalf("journal_mode = %q, want delete", mode)
	}
}
