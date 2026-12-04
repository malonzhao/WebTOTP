//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// LockDatabase 以 <path>.lock 上非阻塞的排他 flock 取得数据库的进程间锁，锁已被占用时返回包装 ErrDatabaseLocked 的错误，返回的 unlock 可重复调用。
func LockDatabase(path string) (unlock func() error, err error) {
	abs, err := filepath.Abs(LockPath(path))
	if err != nil {
		return nil, fmt.Errorf("lock database %q: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, fmt.Errorf("lock database: create parent directory of %q: %w", abs, err)
	}
	f, err := openLockFile(abs)
	if err != nil {
		return nil, fmt.Errorf("lock database: %w", err)
	}
	if err := flock(f); err != nil {
		closeErr := f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w (lock file %s)", ErrDatabaseLocked, abs)
		}
		return nil, errors.Join(fmt.Errorf("lock database: flock %q: %w", abs, err), closeErr)
	}
	release := sync.OnceValue(func() error {
		if err := f.Close(); err != nil {
			return fmt.Errorf("unlock database: close %q: %w", abs, err)
		}
		return nil
	})
	return release, nil
}

// openLockFile 以尽可能可写的方式打开或新建 path 处的锁文件，新建的锁文件权限固定为 0644、不受 umask 影响。
func openLockFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		if err := f.Chmod(0o644); err != nil {
			return nil, errors.Join(fmt.Errorf("set mode of new lock file %q: %w", path, err), f.Close())
		}
		return f, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("create lock file %q: %w", path, err)
	}
	f, err = os.OpenFile(path, os.O_RDWR, 0)
	if err == nil {
		return f, nil
	}
	if !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.EPERM) && !errors.Is(err, syscall.EROFS) {
		return nil, fmt.Errorf("open lock file %q for writing: %w", path, err)
	}
	f, err = os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("open lock file %q read-only: %w", path, err)
	}
	return f, nil
}

// flock 对 f 取排他、非阻塞的 flock，被信号打断时重试。
func flock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
