//go:build linux

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"

	"github.com/malonzhao/WebTOTP/internal/config"
)

// dropPrivileges 在以 root 运行且设置了 WEBTOTP_RUN_AS 时，把数据库 path 的目录与数据库文件交给目标用户，再切换到该用户与组并清空附加组。
func dropPrivileges(path string, lookup config.LookupFunc, logger *slog.Logger) error {
	target, ok, err := privilegeDropTarget(lookup, os.Geteuid())
	if err != nil || !ok {
		return err
	}
	dir, err := databaseDirectory(path)
	if err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("drop privileges: create parent directory %q: %w", parent, err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("drop privileges: create directory %q: %w", dir, err)
	}
	if err := os.Chown(dir, target.uid, target.gid); err != nil {
		return fmt.Errorf("drop privileges: change owner of %q to %s: %w", dir, target, err)
	}
	plan, err := planOwnership(path)
	if err != nil {
		return err
	}
	for _, name := range plan.symlinks {
		logger.Warn("not changing the owner of a symbolic link in the database directory", "path", name)
	}
	for _, name := range plan.files {
		if err := os.Lchown(name, target.uid, target.gid); err != nil {
			return fmt.Errorf("drop privileges: change owner of %q to %s: %w", name, target, err)
		}
	}
	if err := syscall.Setgroups([]int{}); err != nil {
		return fmt.Errorf("drop privileges: clear supplementary groups: %w", err)
	}
	if err := syscall.Setgid(target.gid); err != nil {
		return fmt.Errorf("drop privileges: set group ID to %d: %w", target.gid, err)
	}
	if err := syscall.Setuid(target.uid); err != nil {
		return fmt.Errorf("drop privileges: set user ID to %d: %w", target.uid, err)
	}
	uid, euid, gid, egid := syscall.Getuid(), syscall.Geteuid(), syscall.Getgid(), syscall.Getegid()
	if uid != target.uid || euid != target.uid || gid != target.gid || egid != target.gid {
		return fmt.Errorf("drop privileges: process runs as uid %d (effective %d) and gid %d (effective %d), want %s", uid, euid, gid, egid, target)
	}
	logger.Info("dropped root privileges", "uid", target.uid, "gid", target.gid, "directory", plan.dir)
	return nil
}
