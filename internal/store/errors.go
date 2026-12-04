package store

import (
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ErrNotFound 表示目标记录或其引用的记录不存在。
var ErrNotFound = errors.New("store: not found")

// ErrConflict 表示写入违反了唯一约束。
var ErrConflict = errors.New("store: conflict")

// ErrInUse 表示要删除的记录仍被其他记录引用。
var ErrInUse = errors.New("store: in use")

// sqliteCode 返回 err 链中 SQLite 错误的扩展结果码，不是 SQLite 错误时返回 0。
func sqliteCode(err error) int {
	var se *sqlite.Error
	if errors.As(err, &se) {
		return se.Code()
	}
	return 0
}

// isUniqueViolation 判断 err 是否为唯一约束或主键冲突。
func isUniqueViolation(err error) bool {
	switch sqliteCode(err) {
	case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
		return true
	}
	return false
}

// isForeignKeyViolation 判断 err 是否为外键约束失败。
func isForeignKeyViolation(err error) bool {
	return sqliteCode(err) == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY
}

// rowScanner 是 *sql.Row 与 *sql.Rows 共有的 Scan 方法。
type rowScanner interface {
	Scan(dest ...any) error
}

// wrapRowError 把查询错误映射为哨兵错误并附带上下文。
func wrapRowError(err error, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%s: %w", msg, ErrNotFound)
	case isUniqueViolation(err):
		return fmt.Errorf("%s: %w: %w", msg, ErrConflict, err)
	case isForeignKeyViolation(err):
		return fmt.Errorf("%s: %w: %w", msg, ErrNotFound, err)
	default:
		return fmt.Errorf("%s: %w", msg, err)
	}
}

// checkAffected 处理写语句的结果，未影响任何行时返回 ErrNotFound。
func checkAffected(res sql.Result, err error, format string, args ...any) error {
	if err != nil {
		return wrapRowError(err, format, args...)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrapRowError(err, format, args...)
	}
	if n == 0 {
		return wrapRowError(sql.ErrNoRows, format, args...)
	}
	return nil
}

// affectedAny 处理条件写语句的结果，返回是否影响了至少一行。
func affectedAny(res sql.Result, err error, format string, args ...any) (bool, error) {
	if err != nil {
		return false, wrapRowError(err, format, args...)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapRowError(err, format, args...)
	}
	return n > 0, nil
}
