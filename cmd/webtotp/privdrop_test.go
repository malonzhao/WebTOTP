package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/malonzhao/WebTOTP/internal/store"
)

// TestPrivilegeDropTarget 验证只有设置了非空 WEBTOTP_RUN_AS 且以 UID 0 运行时才降权，非 root 时不解析取值，取值必须是两个大于 0 的十进制整数。
func TestPrivilegeDropTarget(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		euid    int
		want    runAsTarget
		wantOK  bool
		wantErr bool
	}{
		{name: "unset", euid: 0},
		{name: "empty", env: map[string]string{runAsVariable: ""}, euid: 0},
		{name: "not root", env: map[string]string{runAsVariable: "65532:65532"}, euid: 1000},
		{name: "not root with invalid value", env: map[string]string{runAsVariable: "a:b"}, euid: 1000},
		{name: "valid", env: map[string]string{runAsVariable: "65532:65532"}, euid: 0, want: runAsTarget{uid: 65532, gid: 65532}, wantOK: true},
		{name: "different uid and gid", env: map[string]string{runAsVariable: "1000:2000"}, euid: 0, want: runAsTarget{uid: 1000, gid: 2000}, wantOK: true},
		{name: "root target", env: map[string]string{runAsVariable: "0:0"}, euid: 0, wantErr: true},
		{name: "root group", env: map[string]string{runAsVariable: "65532:0"}, euid: 0, wantErr: true},
		{name: "missing group", env: map[string]string{runAsVariable: "65532"}, euid: 0, wantErr: true},
		{name: "empty group", env: map[string]string{runAsVariable: "65532:"}, euid: 0, wantErr: true},
		{name: "names", env: map[string]string{runAsVariable: "a:b"}, euid: 0, wantErr: true},
		{name: "negative", env: map[string]string{runAsVariable: "-1:5"}, euid: 0, wantErr: true},
		{name: "signed", env: map[string]string{runAsVariable: "+5:5"}, euid: 0, wantErr: true},
		{name: "three fields", env: map[string]string{runAsVariable: "65532:65532:1"}, euid: 0, wantErr: true},
		{name: "surrounding space", env: map[string]string{runAsVariable: " 65532:65532"}, euid: 0, wantErr: true},
		{name: "too large", env: map[string]string{runAsVariable: "4294967296:1"}, euid: 0, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(key string) (string, bool) {
				value, ok := tc.env[key]
				return value, ok
			}
			got, ok, err := privilegeDropTarget(lookup, tc.euid)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("privilegeDropTarget = %v, %v; want an error", got, ok)
				}
				if !strings.Contains(err.Error(), runAsVariable) {
					t.Fatalf("error %q does not name %s", err, runAsVariable)
				}
				return
			}
			if err != nil {
				t.Fatalf("privilegeDropTarget error: %v", err)
			}
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("privilegeDropTarget = %v, %v; want %v, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestPlanOwnership 验证降权只选中数据库目录、数据库文件与锁文件，不跟随符号链接，也不碰目录里的其他文件与子目录。
func TestPlanOwnership(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	path := filepath.Join(dir, "data.db")
	writeFile(t, dir, "data.db", "database")
	writeFile(t, dir, filepath.Base(store.LockPath(path)), "")
	writeFile(t, dir, "notes.txt", "unrelated")
	writeFile(t, filepath.Join(dir, "nested"), "data.db", "unrelated")
	outside := filepath.Join(root, "outside.txt")
	writeFile(t, root, "outside.txt", "outside the data directory")
	if err := os.Symlink(outside, path+"-journal"); err != nil {
		t.Skipf("cannot create a symbolic link: %v", err)
	}

	plan, err := planOwnership(path)
	if err != nil {
		t.Fatalf("planOwnership: %v", err)
	}
	if plan.dir != dir {
		t.Errorf("dir = %q, want %q", plan.dir, dir)
	}
	if want := []string{path, store.LockPath(path)}; !slices.Equal(plan.files, want) {
		t.Errorf("files = %v, want %v", plan.files, want)
	}
	if want := []string{path + "-journal"}; !slices.Equal(plan.symlinks, want) {
		t.Errorf("symlinks = %v, want %v", plan.symlinks, want)
	}
}

// TestPlanOwnershipRefusesRootDirectory 验证数据库位于文件系统根目录时拒绝降权并说明如何修正 DATABASE_URL，位于根目录下的子目录时照常选中该子目录。
func TestPlanOwnershipRefusesRootDirectory(t *testing.T) {
	root := string(filepath.Separator)
	if vol := filepath.VolumeName(os.TempDir()); vol != "" {
		root = vol + root
	}
	for _, check := range []struct {
		name string
		call func(string) error
	}{
		{name: "databaseDirectory", call: func(p string) error { _, err := databaseDirectory(p); return err }},
		{name: "planOwnership", call: func(p string) error { _, err := planOwnership(p); return err }},
	} {
		t.Run(check.name, func(t *testing.T) {
			err := check.call(filepath.Join(root, "data.db"))
			if err == nil {
				t.Fatalf("%s accepted a database in the root directory", check.name)
			}
			for _, want := range []string{"drop privileges", "root directory", "DATABASE_URL"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
	sub := filepath.Join(root, "otp")
	if dir, err := databaseDirectory(filepath.Join(sub, "data.db")); err != nil || dir != sub {
		t.Fatalf("databaseDirectory = %q, %v; want %q", dir, err, sub)
	}
}

// TestPlanOwnershipNewDirectory 验证数据库目录与文件尚不存在时只选中目录、不报错。
func TestPlanOwnershipNewDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	plan, err := planOwnership(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatalf("planOwnership: %v", err)
	}
	if plan.dir != dir || len(plan.files) != 0 || len(plan.symlinks) != 0 {
		t.Fatalf("plan = %+v, want only the directory %q", plan, dir)
	}
}
