package store

import "errors"

// lockSuffix 是数据库锁文件相对数据库文件追加的后缀。
const lockSuffix = ".lock"

// ErrDatabaseLocked 表示数据库锁已被另一个 WebTOTP 进程持有。
var ErrDatabaseLocked = errors.New("the database is in use by another WebTOTP process")

// LockPath 返回数据库文件 path 对应的锁文件路径。
func LockPath(path string) string {
	return path + lockSuffix
}
