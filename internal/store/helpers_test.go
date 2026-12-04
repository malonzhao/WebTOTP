package store

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// legacyDBPath 是只读夹具 legacy.db 的位置。
const legacyDBPath = "../../testdata/legacy.db"

// legacyAdminID 是 legacy.db 中 admin 用户的 id。
const legacyAdminID = "cmx69azdm0000y3e9fqr4u4tb"

// legacyAliceID 是 legacy.db 中 alice 用户的 id。
const legacyAliceID = "cmx69azmz0000y3doo6zrze4b"

// legacyBobID 是 legacy.db 中 bob 用户的 id。
const legacyBobID = "cmx69azp00001y3dozzer7kmj"

// fakeClock 是测试用的可控时钟。
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

// Now 返回当前假时刻。
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Set 把假时刻设为 t。
func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// Advance 把假时刻前进 d。
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeHash 是测试用的假密码哈希函数。
func fakeHash(password string) (string, error) {
	return "hashed:" + password, nil
}

// copyLegacyDB 把 legacy.db 复制到临时目录并返回副本路径。
func copyLegacyDB(t *testing.T) string {
	t.Helper()
	src, err := os.Open(legacyDBPath)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer src.Close()
	dst := filepath.Join(t.TempDir(), "legacy.db")
	out, err := os.Create(dst)
	if err != nil {
		t.Fatalf("create copy: %v", err)
	}
	if _, err := io.Copy(out, src); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}
	if err := out.Close(); err != nil {
		t.Fatalf("close copy: %v", err)
	}
	return dst
}

// openTest 打开 path 处的数据库并在测试结束时关闭。
func openTest(t *testing.T, path string, clock *fakeClock) *DB {
	t.Helper()
	opts := Options{}
	if clock != nil {
		opts.Now = clock.Now
	}
	db, err := Open(context.Background(), path, opts)
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return db
}

// openLegacy 打开一份已准备好的 legacy.db 副本。
func openLegacy(t *testing.T, clock *fakeClock) *DB {
	t.Helper()
	db := openTest(t, copyLegacyDB(t), clock)
	if err := db.Prepare(context.Background(), PrepareOptions{HashPassword: fakeHash}); err != nil {
		t.Fatalf("Prepare legacy: %v", err)
	}
	return db
}

// openFresh 在临时目录新建并准备一个数据库。
func openFresh(t *testing.T, clock *fakeClock) *DB {
	t.Helper()
	db := openTest(t, filepath.Join(t.TempDir(), "fresh.db"), clock)
	if err := db.Prepare(context.Background(), PrepareOptions{HashPassword: fakeHash}); err != nil {
		t.Fatalf("Prepare fresh: %v", err)
	}
	return db
}

// mustExec 执行一条测试用 SQL。
func mustExec(t *testing.T, db *DB, query string, args ...any) {
	t.Helper()
	if _, err := db.sql.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

// queryString 执行返回单个文本值的查询。
func queryString(t *testing.T, db *DB, query string, args ...any) string {
	t.Helper()
	var s string
	if err := db.sql.QueryRowContext(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return s
}

// queryInt 执行返回单个整数值的查询。
func queryInt(t *testing.T, db *DB, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.sql.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return n
}

// snapshotTable 以 quote() 形式按 rowid 顺序读出整张表，保留每个值的存储类型。
func snapshotTable(t *testing.T, db *DB, table string) []string {
	t.Helper()
	ctx := context.Background()
	cols, err := tableColumns(ctx, db.sql, table)
	if err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	return snapshotColumns(t, db, table, cols)
}

// snapshotColumns 以 quote() 形式按 rowid 顺序读出表的指定列，保留每个值的存储类型。
func snapshotColumns(t *testing.T, db *DB, table string, cols []string) []string {
	t.Helper()
	ctx := context.Background()
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = fmt.Sprintf(`quote("%s")`, c)
	}
	rows, err := db.sql.QueryContext(ctx, fmt.Sprintf(`SELECT %s FROM "%s" ORDER BY rowid`, strings.Join(quoted, ` || '|' || `), table))
	if err != nil {
		t.Fatalf("snapshot %s: %v", table, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("snapshot %s: %v", table, err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("snapshot %s: %v", table, err)
	}
	return out
}

// tableColumns 返回表的列名。
func tableColumns(ctx context.Context, conn *sql.DB, table string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, `SELECT name FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

// ids 提取绑定或平台列表的 id 序列。
func ids[T Binding | Platform](items []T) []string {
	out := make([]string, len(items))
	for i, it := range items {
		switch v := any(it).(type) {
		case Binding:
			out[i] = v.ID
		case Platform:
			out[i] = v.ID
		}
	}
	return out
}
