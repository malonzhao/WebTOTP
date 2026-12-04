//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// LockDatabase 对数据库文件 path 的锁文件取排他、非阻塞的 flock，必要时以 0700 创建父目录、以 0600 创建锁文件，锁被占用时返回包装 ErrDatabaseLocked 的错误，返回的 unlock 可重复调用。
func LockDatabase(path string) (unlock func() error, err error) {
	abs, err := filepath.Abs(LockPath(path))
	if err != nil {
		return nil, fmt.Errorf("lock database %q: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, fmt.Errorf("lock database: create parent directory of %q: %w", abs, err)
	}
	f, err := os.OpenFile(abs, os.O_RDWR|os.O_CREATE, 0o600)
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

// flock 对 f 取排他、非阻塞的 flock，被信号打断时重试。
func flock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
