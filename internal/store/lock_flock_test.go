//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestLockDatabaseCreatesPrivateLockFile 验证锁文件位于 <数据库路径>.lock，缺失的父目录建为 0700、锁文件为 0600，且不创建数据库文件。
func TestLockDatabaseCreatesPrivateLockFile(t *testing.T) {
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })
	root := t.TempDir()
	dbPath := filepath.Join(root, "data", "nested", "otp.db")
	unlock, err := LockDatabase(dbPath)
	if err != nil {
		t.Fatalf("LockDatabase: %v", err)
	}
	t.Cleanup(func() {
		if err := unlock(); err != nil {
			t.Error(err)
		}
	})
	if got := LockPath(dbPath); got != dbPath+".lock" {
		t.Fatalf("LockPath = %q, want %q", got, dbPath+".lock")
	}
	wantMode(t, filepath.Join(root, "data"), 0o700)
	wantMode(t, filepath.Join(root, "data", "nested"), 0o700)
	wantMode(t, dbPath+".lock", 0o600)
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("database file exists after locking: %v", err)
	}
}

// TestLockDatabaseIsExclusive 验证锁被持有时再次加锁返回可用 errors.Is 识别的 ErrDatabaseLocked 且点名锁文件，释放后可以重新加锁，unlock 可重复调用。
func TestLockDatabaseIsExclusive(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "otp.db")
	unlock, err := LockDatabase(dbPath)
	if err != nil {
		t.Fatalf("first LockDatabase: %v", err)
	}
	_, err = LockDatabase(dbPath)
	if !errors.Is(err, ErrDatabaseLocked) {
		t.Fatalf("second LockDatabase error = %v, want ErrDatabaseLocked", err)
	}
	if !strings.Contains(err.Error(), dbPath+".lock") {
		t.Errorf("error %q does not name the lock file", err)
	}
	if err := unlock(); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if err := unlock(); err != nil {
		t.Fatalf("second unlock: %v", err)
	}
	again, err := LockDatabase(dbPath)
	if err != nil {
		t.Fatalf("LockDatabase after unlock: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

// TestLockDatabaseUnwritableDirectory 验证无法创建锁文件时返回点名路径、但不是 ErrDatabaseLocked 的错误。
func TestLockDatabaseUnwritableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses directory permissions")
	}
	dir := filepath.Join(t.TempDir(), "read-only")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	dbPath := filepath.Join(dir, "otp.db")
	_, err := LockDatabase(dbPath)
	if err == nil || errors.Is(err, ErrDatabaseLocked) {
		t.Fatalf("LockDatabase error = %v, want a non-lock error", err)
	}
	if !strings.Contains(err.Error(), dbPath) {
		t.Errorf("error %q does not name the path", err)
	}
}
