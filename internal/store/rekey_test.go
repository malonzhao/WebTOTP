package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestRewriteBindingSecretsWritesEveryBinding 验证全部绑定按 rowid 顺序交给 rewrite，新密文写回、updatedAt 设为当前时间，其余列与其他表不变，schema 不变。
func TestRewriteBindingSecretsWritesEveryBinding(t *testing.T) {
	clock := &fakeClock{now: time.UnixMilli(1_900_000_000_000)}
	db := openTest(t, copyLegacyDB(t), clock)
	ctx := context.Background()
	beforeOthers := snapshotColumns(t, db, "user_platforms", []string{"id", "userId", "platformId", "accountName", "createdAt"})
	beforeUsers := snapshotTable(t, db, "users")
	beforeSchema := snapshotColumns(t, db, "sqlite_master", []string{"type", "name", "sql"})
	total := int(queryInt(t, db, `SELECT count(*) FROM "user_platforms"`))

	var seen []BindingSecret
	n, err := db.RewriteBindingSecrets(ctx, func(bindings []BindingSecret) ([]string, error) {
		seen = bindings
		out := make([]string, len(bindings))
		for i, b := range bindings {
			out[i] = "new:" + b.ID
		}
		return out, nil
	})
	if err != nil {
		t.Fatalf("RewriteBindingSecrets: %v", err)
	}
	if n != total || len(seen) != total {
		t.Fatalf("rewrote %d, saw %d, want %d", n, len(seen), total)
	}
	wantIDs := snapshotColumns(t, db, "user_platforms", []string{"id"})
	for i, b := range seen {
		if wantIDs[i] != "'"+b.ID+"'" {
			t.Fatalf("binding %d = %s, want rowid order %s", i, b.ID, wantIDs[i])
		}
		if got := queryString(t, db, `SELECT "encryptedSecret" FROM "user_platforms" WHERE "id" = ?`, b.ID); got != "new:"+b.ID {
			t.Errorf("secret of %s = %q", b.ID, got)
		}
	}
	if n := queryInt(t, db, `SELECT count(*) FROM "user_platforms" WHERE "updatedAt" = ? AND typeof("updatedAt") = 'integer'`, clock.Now().UnixMilli()); int(n) != total {
		t.Errorf("rows with updatedAt set to now = %d, want %d", n, total)
	}
	if got := snapshotColumns(t, db, "user_platforms", []string{"id", "userId", "platformId", "accountName", "createdAt"}); !slices.Equal(got, beforeOthers) {
		t.Errorf("other binding columns changed")
	}
	if got := snapshotTable(t, db, "users"); !slices.Equal(got, beforeUsers) {
		t.Errorf("users table changed")
	}
	if got := snapshotColumns(t, db, "sqlite_master", []string{"type", "name", "sql"}); !slices.Equal(got, beforeSchema) {
		t.Errorf("schema changed")
	}
}

// TestRewriteBindingSecretsRollsBack 验证 rewrite 返回错误或条数不符时整表不变。
func TestRewriteBindingSecretsRollsBack(t *testing.T) {
	sentinel := errors.New("refused")
	cases := map[string]func([]BindingSecret) ([]string, error){
		"error": func([]BindingSecret) ([]string, error) { return nil, sentinel },
		"short result": func(b []BindingSecret) ([]string, error) {
			return make([]string, len(b)-1), nil
		},
	}
	for name, rewrite := range cases {
		t.Run(name, func(t *testing.T) {
			db := openTest(t, copyLegacyDB(t), nil)
			before := snapshotTable(t, db, "user_platforms")
			n, err := db.RewriteBindingSecrets(context.Background(), rewrite)
			if err == nil || n != 0 {
				t.Fatalf("RewriteBindingSecrets = %d, %v; want an error", n, err)
			}
			if name == "error" && !errors.Is(err, sentinel) {
				t.Errorf("error %v does not wrap the rewrite error", err)
			}
			if got := snapshotTable(t, db, "user_platforms"); !slices.Equal(got, before) {
				t.Errorf("user_platforms changed after a failed rewrite")
			}
		})
	}
}

// TestRewriteBindingSecretsEmpty 验证没有绑定时成功返回 0。
func TestRewriteBindingSecretsEmpty(t *testing.T) {
	db := openFresh(t, nil)
	n, err := db.RewriteBindingSecrets(context.Background(), func(b []BindingSecret) ([]string, error) {
		return make([]string, len(b)), nil
	})
	if err != nil || n != 0 {
		t.Fatalf("RewriteBindingSecrets = %d, %v; want 0, nil", n, err)
	}
}

// TestRewriteBindingSecretsUninitialized 验证缺少 users 或 user_platforms 表时返回 ErrNotInitialized、不调用 rewrite 也不建表。
func TestRewriteBindingSecretsUninitialized(t *testing.T) {
	for _, setup := range []string{"", `CREATE TABLE "users" ("id" TEXT)`} {
		db := openTest(t, filepath.Join(t.TempDir(), "empty.db"), nil)
		if setup != "" {
			mustExec(t, db, setup)
		}
		before := snapshotColumns(t, db, "sqlite_master", []string{"name"})
		_, err := db.RewriteBindingSecrets(context.Background(), func([]BindingSecret) ([]string, error) {
			t.Fatal("rewrite called on an uninitialized database")
			return nil, nil
		})
		if !errors.Is(err, ErrNotInitialized) {
			t.Fatalf("error = %v, want ErrNotInitialized", err)
		}
		if got := snapshotColumns(t, db, "sqlite_master", []string{"name"}); !slices.Equal(got, before) {
			t.Errorf("tables changed: %v -> %v", before, got)
		}
	}
}

// TestOpenExistingMissingFile 验证文件不存在时返回 ErrDatabaseNotFound 且不创建文件或目录。
func TestOpenExistingMissingFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	path := filepath.Join(dir, "data.db")
	_, err := OpenExisting(context.Background(), path, Options{})
	if !errors.Is(err, ErrDatabaseNotFound) {
		t.Fatalf("OpenExisting error = %v, want ErrDatabaseNotFound", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("OpenExisting created %s: %v", dir, err)
	}
}

// TestOpenExistingOpensFile 验证已存在的数据库照常打开。
func TestOpenExistingOpensFile(t *testing.T) {
	path := copyLegacyDB(t)
	db, err := OpenExisting(context.Background(), path, Options{})
	if err != nil {
		t.Fatalf("OpenExisting: %v", err)
	}
	defer db.Close()
	if ok, err := db.Initialized(context.Background()); err != nil || !ok {
		t.Fatalf("Initialized = %v, %v", ok, err)
	}
}
