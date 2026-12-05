//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package store

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestLockDatabaseCreatesLockFile 验证锁文件位于 <数据库路径>.lock，缺失的父目录建为 0700、锁文件为 0644，且不创建数据库文件。
func TestLockDatabaseCreatesLockFile(t *testing.T) {
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })
	root := t.TempDir()
	dbPath := filepath.Join(root, "data", "nested", "data.db")
	unlock, err := LockDatabase(dbPath, nil)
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
	wantMode(t, dbPath+".lock", 0o644)
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("database file exists after locking: %v", err)
	}
}

// TestLockDatabaseIsExclusive 验证锁被持有时再次加锁返回可用 errors.Is 识别的 ErrDatabaseLocked 且点名锁文件，释放后可以重新加锁，unlock 可重复调用。
func TestLockDatabaseIsExclusive(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data.db")
	unlock, err := LockDatabase(dbPath, nil)
	if err != nil {
		t.Fatalf("first LockDatabase: %v", err)
	}
	_, err = LockDatabase(dbPath, nil)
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
	again, err := LockDatabase(dbPath, nil)
	if err != nil {
		t.Fatalf("LockDatabase after unlock: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

// TestLockDatabaseReadOnlyLockFile 验证进程对已有锁文件只有读权限时仍能加锁并保持排他，对应锁文件由另一个用户创建的情形。
func TestLockDatabaseReadOnlyLockFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses file permissions")
	}
	dbPath := filepath.Join(t.TempDir(), "data.db")
	writeLockFile(t, dbPath, 0o444)
	if f, err := os.OpenFile(LockPath(dbPath), os.O_RDWR, 0); err == nil {
		f.Close()
		t.Fatal("the lock file is writable, so the test cannot exercise a read-only lock file")
	}
	unlock, err := LockDatabase(dbPath, nil)
	if err != nil {
		t.Fatalf("LockDatabase on a read-only lock file: %v", err)
	}
	t.Cleanup(func() {
		if err := unlock(); err != nil {
			t.Error(err)
		}
	})
	if _, err := LockDatabase(dbPath, nil); !errors.Is(err, ErrDatabaseLocked) {
		t.Fatalf("second LockDatabase error = %v, want ErrDatabaseLocked", err)
	}
	wantMode(t, LockPath(dbPath), 0o444)
}

// TestLockDatabaseNewLockFileIgnoresUmask 验证 umask 为 077 时新建的锁文件仍为 0644，对应 sudo 下由 root 建出锁文件、再以其他用户运行服务器的情形。
func TestLockDatabaseNewLockFileIgnoresUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	dbPath := filepath.Join(t.TempDir(), "data.db")
	unlock, err := LockDatabase(dbPath, nil)
	if err != nil {
		t.Fatalf("LockDatabase: %v", err)
	}
	t.Cleanup(func() {
		if err := unlock(); err != nil {
			t.Error(err)
		}
	})
	wantMode(t, LockPath(dbPath), 0o644)
}

// TestLockDatabaseWritableLockFile 验证已有的可写锁文件以读写方式打开、加锁后保持排他，且权限不被改动。
func TestLockDatabaseWritableLockFile(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data.db")
	writeLockFile(t, dbPath, 0o600)
	f, err := openLockFile(LockPath(dbPath), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("openLockFile: %v", err)
	}
	if _, err := f.Write([]byte("x")); err != nil {
		t.Errorf("lock file opened without write access: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	unlock, err := LockDatabase(dbPath, nil)
	if err != nil {
		t.Fatalf("LockDatabase on a writable lock file: %v", err)
	}
	t.Cleanup(func() {
		if err := unlock(); err != nil {
			t.Error(err)
		}
	})
	if _, err := LockDatabase(dbPath, nil); !errors.Is(err, ErrDatabaseLocked) {
		t.Fatalf("second LockDatabase error = %v, want ErrDatabaseLocked", err)
	}
	wantMode(t, LockPath(dbPath), 0o600)
}

// writeLockFile 在 dbPath 对应的锁文件位置写入空文件并把权限设为 mode，不受 umask 影响。
func writeLockFile(t *testing.T, dbPath string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(LockPath(dbPath), nil, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(LockPath(dbPath), mode); err != nil {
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
	dbPath := filepath.Join(dir, "data.db")
	_, err := LockDatabase(dbPath, nil)
	if err == nil || errors.Is(err, ErrDatabaseLocked) {
		t.Fatalf("LockDatabase error = %v, want a non-lock error", err)
	}
	if !strings.Contains(err.Error(), dbPath) {
		t.Errorf("error %q does not name the path", err)
	}
}
