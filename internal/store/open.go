package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// busyTimeoutMillis 是每个连接等待数据库锁的毫秒数。
const busyTimeoutMillis = 5000

// ErrDatabaseNotFound 表示数据库文件不存在。
var ErrDatabaseNotFound = errors.New("database file does not exist")

// DB 是对单个 SQLite 数据库文件的访问句柄，所有仓储方法都挂在它上面。
type DB struct {
	sql   *sql.DB
	path  string
	now   func() time.Time
	newID func() string
}

// Options 是 Open 的可选注入项，零值使用系统时钟、NewID 与丢弃输出的 logger。
type Options struct {
	Now    func() time.Time
	NewID  func() string
	Logger *slog.Logger
}

// ResolveDatabasePath 把 DATABASE_URL 解析成绝对文件路径，空串时使用 homeDir 返回目录下的 .WebTOTP/data.db。
func ResolveDatabasePath(databaseURL string, homeDir func() (string, error)) (string, error) {
	raw := strings.TrimPrefix(databaseURL, "file:")
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" {
		if homeDir == nil {
			homeDir = os.UserHomeDir
		}
		home, err := homeDir()
		if err != nil {
			return "", fmt.Errorf("resolve default database path: %w", err)
		}
		if home == "" {
			return "", errors.New("resolve default database path: home directory is empty")
		}
		raw = filepath.Join(home, ".WebTOTP", "data.db")
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", fmt.Errorf("resolve database path %q: %w", raw, err)
	}
	return abs, nil
}

// Open 打开 path 处的数据库文件，必要时以 0700 创建父目录，确认连接可用后收紧数据库文件的权限。
func Open(ctx context.Context, path string, opts Options) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("open database %q: %w", path, err)
	}
	if err := registerFunctions(); err != nil {
		return nil, fmt.Errorf("open database %q: %w", abs, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, fmt.Errorf("open database %q: create parent directory: %w", abs, err)
	}
	conn, err := sql.Open("sqlite", dataSourceName(abs))
	if err != nil {
		return nil, fmt.Errorf("open database %q: %w", abs, err)
	}
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxLifetime(0)
	conn.SetConnMaxIdleTime(0)
	if err := probe(ctx, conn); err != nil {
		return nil, errors.Join(fmt.Errorf("open database %q: %w", abs, err), conn.Close())
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	restrictFileMode(abs, logger)
	db := &DB{sql: conn, path: abs, now: opts.Now, newID: opts.NewID}
	if db.now == nil {
		db.now = time.Now
	}
	if db.newID == nil {
		db.newID = NewID
	}
	return db, nil
}

// OpenExisting 与 Open 相同，但 path 处没有数据库文件时返回包装 ErrDatabaseNotFound 的错误，且不创建任何文件或目录。
func OpenExisting(ctx context.Context, path string, opts Options) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("open database %q: %w", path, err)
	}
	info, err := os.Stat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("open database %q: %w", abs, ErrDatabaseNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("open database %q: %w", abs, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("open database %q: not a regular file", abs)
	}
	return Open(ctx, abs, opts)
}

// dataSourceName 构造驱动使用的 file: URI，对路径做百分号转义并设置外键与忙等待超时。
func dataSourceName(path string) string {
	query := url.Values{}
	query.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMillis))
	query.Add("_pragma", "foreign_keys(1)")
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: query.Encode()}
	return u.String()
}

// probe 实际建立连接并读取一次数据库头，确认文件可以打开。
func probe(ctx context.Context, conn *sql.DB) error {
	if err := conn.PingContext(ctx); err != nil {
		return err
	}
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master`).Scan(&n); err != nil {
		return err
	}
	return nil
}

// Path 返回数据库文件的绝对路径。
func (db *DB) Path() string {
	return db.path
}

// Close 关闭数据库连接。
func (db *DB) Close() error {
	if err := db.sql.Close(); err != nil {
		return fmt.Errorf("close database %q: %w", db.path, err)
	}
	return nil
}
