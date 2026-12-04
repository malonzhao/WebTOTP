//go:build unix

package store

import (
	"log/slog"
	"os"
	"syscall"
)

// privateFileMode 是数据库文件收紧后的权限。
const privateFileMode os.FileMode = 0o600

// restrictFileMode 在 path 属于当前进程用户且对 group 或 other 开放时把它改为 0600，失败时记一条警告而不返回错误。
func restrictFileMode(path string, logger *slog.Logger) {
	info, err := os.Stat(path)
	if err != nil {
		logger.Warn("cannot inspect database file permissions", "path", path, "error", err)
		return
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || uint64(st.Uid) != uint64(os.Getuid()) {
		return
	}
	if info.Mode().Perm()&0o077 == 0 {
		return
	}
	if err := os.Chmod(path, privateFileMode); err != nil {
		logger.Warn("cannot restrict database file permissions", "path", path, "mode", info.Mode().Perm().String(), "error", err)
	}
}
