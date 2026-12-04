package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/malonzhao/WebTOTP/internal/config"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// runAsVariable 是指定以 root 启动时要降到的 UID:GID 的环境变量名。
const runAsVariable = "WEBTOTP_RUN_AS"

// runAsTarget 是降权的目标用户与组。
type runAsTarget struct {
	uid int
	gid int
}

// String 返回 UID:GID 形式的目标。
func (t runAsTarget) String() string {
	return strconv.Itoa(t.uid) + ":" + strconv.Itoa(t.gid)
}

// privilegeDropTarget 只从进程环境 lookup 读取 WEBTOTP_RUN_AS，变量未设置、为空或 euid 不为 0 时不降权，否则返回解析出的目标，取值非法时返回点名该变量的错误。
func privilegeDropTarget(lookup config.LookupFunc, euid int) (runAsTarget, bool, error) {
	raw, ok := lookup(runAsVariable)
	if !ok || raw == "" || euid != 0 {
		return runAsTarget{}, false, nil
	}
	target, err := parseRunAs(raw)
	if err != nil {
		return runAsTarget{}, false, err
	}
	return target, true, nil
}

// parseRunAs 把 UID:GID 解析为两个大于 0 的十进制整数。
func parseRunAs(raw string) (runAsTarget, error) {
	invalid := fmt.Errorf("%s must be UID:GID with two decimal numbers greater than 0, got %q", runAsVariable, raw)
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return runAsTarget{}, invalid
	}
	ids := make([]int, len(parts))
	for i, part := range parts {
		id, err := strconv.ParseUint(part, 10, 31)
		if err != nil || id == 0 {
			return runAsTarget{}, invalid
		}
		ids[i] = int(id)
	}
	return runAsTarget{uid: ids[0], gid: ids[1]}, nil
}

// ownershipPlan 是降权前要交给目标用户的数据库目录与文件。
type ownershipPlan struct {
	dir      string
	files    []string
	symlinks []string
}

// databaseDirectory 返回降权时要交给目标用户的数据库 path 所在目录，该目录是文件系统根目录时返回错误。
func databaseDirectory(path string) (string, error) {
	dir := filepath.Dir(path)
	if filepath.Dir(dir) == dir {
		return "", fmt.Errorf("drop privileges: refusing to change the owner of the root directory %q; set DATABASE_URL to a file inside a dedicated directory", dir)
	}
	return dir, nil
}

// planOwnership 返回数据库 path 所在目录，以及 path、其 -journal 与锁文件中存在且不是符号链接的文件，符号链接单独列出且不跟随，目录是根目录时返回错误。
func planOwnership(path string) (ownershipPlan, error) {
	dir, err := databaseDirectory(path)
	if err != nil {
		return ownershipPlan{}, err
	}
	plan := ownershipPlan{dir: dir}
	for _, name := range []string{path, path + "-journal", store.LockPath(path)} {
		info, err := os.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return ownershipPlan{}, fmt.Errorf("drop privileges: inspect %q: %w", name, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			plan.symlinks = append(plan.symlinks, name)
			continue
		}
		plan.files = append(plan.files, name)
	}
	return plan, nil
}
