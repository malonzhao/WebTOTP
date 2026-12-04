package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// injectedTestVersion 是经 -ldflags 注入测试可执行文件的版本号。
const injectedTestVersion = "9.8.7-test"

// versionedBinaryPath 以 -ldflags "-X main.version=ver" 把当前包构建为独立的可执行文件并返回其路径，构建失败时终止测试。
func versionedBinaryPath(t *testing.T, ver string) string {
	t.Helper()
	name := "webtotp-" + ver
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(buildDir, name)
	cmd := exec.Command("go", "build", "-ldflags", "-X main.version="+ver, "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(fmt.Errorf("go build with version %s: %w\n%s", ver, err, out))
	}
	return bin
}

// serverStartedLine 返回输出中 server started 日志条目所在的行，没有时终止测试。
func serverStartedLine(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "server started") {
			return line
		}
	}
	t.Fatalf("output has no server started entry\n%s", out)
	return ""
}

// assertVersionFlag 断言以 --version 运行 bin 时不需要任何环境变量、以状态 0 退出、stdout 恰为 want 加换行且 stderr 为空。
func assertVersionFlag(t *testing.T, bin, want string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), exitTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.Env = []string{}
	cmd.Dir = emptyWorkDir(t)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("--version: %v\nstdout: %q\nstderr: %q", err, stdout.String(), stderr.String())
	}
	if got := stdout.String(); got != want+"\n" {
		t.Errorf("--version stdout = %q, want %q", got, want+"\n")
	}
	if got := stderr.String(); got != "" {
		t.Errorf("--version stderr = %q, want empty", got)
	}
}

// assertStartupLogsVersion 断言 bin 启动服务器后 server started 日志条目带有 version=want。
func assertStartupLogsVersion(t *testing.T, bin, want string) {
	t.Helper()
	port := freePort(t)
	p := startBinary(t, bin, baseEnv(t, t.TempDir(), port), emptyWorkDir(t))
	p.waitReady(t, port)
	if line := serverStartedLine(t, p.stderr.String()); !strings.Contains(line, " version="+want+" ") {
		t.Errorf("server started entry does not contain version=%s: %s", want, line)
	}
}

// TestVersionDefaultsToDev 对应场景 “Local build without version information”：未注入版本时 --version 打印 dev 并退出 0，启动日志带 version=dev。
func TestVersionDefaultsToDev(t *testing.T) {
	bin := binaryPath(t)
	assertVersionFlag(t, bin, "dev")
	assertStartupLogsVersion(t, bin, "dev")
}

// TestInjectedVersion 对应场景 “Released image”：以 -ldflags 注入的版本号同时出现在 --version 输出与启动日志中。
func TestInjectedVersion(t *testing.T) {
	bin := versionedBinaryPath(t, injectedTestVersion)
	assertVersionFlag(t, bin, injectedTestVersion)
	assertStartupLogsVersion(t, bin, injectedTestVersion)
}
