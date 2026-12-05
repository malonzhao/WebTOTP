//go:build unix

package store

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// wantMode 断言 path 的权限位等于 want。
func wantMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("mode of %s = %v, want %v", path, got, want)
	}
}

// openWithLogger 打开 path 处的数据库，日志写入返回的缓冲区，并在测试结束时关闭。
func openWithLogger(t *testing.T, path string) (*DB, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	db, err := Open(context.Background(), path, Options{Logger: slog.New(slog.NewTextHandler(logs, nil))})
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return db, logs
}

// TestOpenCreatesPrivateDirectoryAndFile 对应场景 “New data directory”：不存在的目录建为 0700，新库文件为 0600。
func TestOpenCreatesPrivateDirectoryAndFile(t *testing.T) {
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })
	root := t.TempDir()
	dir := filepath.Join(root, "data", "nested")
	path := filepath.Join(dir, "data.db")
	db, logs := openWithLogger(t, path)
	if err := db.Prepare(context.Background(), PrepareOptions{HashPassword: fakeHash}); err != nil {
		t.Fatal(err)
	}
	wantMode(t, filepath.Join(root, "data"), 0o700)
	wantMode(t, dir, 0o700)
	wantMode(t, path, 0o600)
	if logs.Len() != 0 {
		t.Fatalf("unexpected log output: %s", logs)
	}
}

// TestOpenRestrictsExistingWorldReadableFile 对应场景 “Existing world-readable database”：属于当前用户的 0644 库文件打开后变为 0600。
func TestOpenRestrictsExistingWorldReadableFile(t *testing.T) {
	for _, mode := range []os.FileMode{0o644, 0o666, 0o640, 0o604} {
		t.Run(mode.String(), func(t *testing.T) {
			path := copyLegacyDB(t)
			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(path)
			if err := os.Chmod(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			db, logs := openWithLogger(t, path)
			if err := db.Prepare(context.Background(), PrepareOptions{HashPassword: fakeHash}); err != nil {
				t.Fatal(err)
			}
			wantMode(t, path, 0o600)
			wantMode(t, dir, 0o755)
			if logs.Len() != 0 {
				t.Fatalf("unexpected log output: %s", logs)
			}
		})
	}
}

// TestOpenKeepsPrivateFileMode 确认已是 0600 或更严格的库文件权限不变。
func TestOpenKeepsPrivateFileMode(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o400} {
		t.Run(mode.String(), func(t *testing.T) {
			path := copyLegacyDB(t)
			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}
			_, logs := openWithLogger(t, path)
			wantMode(t, path, mode)
			if logs.Len() != 0 {
				t.Fatalf("unexpected log output: %s", logs)
			}
		})
	}
}

// TestRestrictFileModeWarnsOnFailure 确认无法检查或收紧权限时只记一条警告而不中止。
func TestRestrictFileModeWarnsOnFailure(t *testing.T) {
	logs := &bytes.Buffer{}
	restrictFileMode(filepath.Join(t.TempDir(), "missing.db"), slog.New(slog.NewTextHandler(logs, nil)))
	out := logs.String()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "level=WARN") || !strings.Contains(out, "missing.db") {
		t.Fatalf("log output = %q, want one warning naming the path", out)
	}
}
