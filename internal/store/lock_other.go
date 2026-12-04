//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package store

// LockDatabase 在不支持 flock 的平台上不加锁，直接返回成功。
func LockDatabase(string) (unlock func() error, err error) {
	return func() error { return nil }, nil
}
