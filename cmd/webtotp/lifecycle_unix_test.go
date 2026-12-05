//go:build unix

package main

import (
	"bytes"
	"database/sql"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/config"
	"github.com/malonzhao/WebTOTP/internal/store"
	"github.com/malonzhao/WebTOTP/internal/webui"
)

// stop 向子进程发送信号并断言其以状态 0 退出。
func (p *process) stop(t *testing.T, sig syscall.Signal) {
	t.Helper()
	if err := p.cmd.Process.Signal(sig); err != nil {
		t.Fatalf("send %v: %v", sig, err)
	}
	if code := p.waitExit(t); code != 0 {
		t.Fatalf("exit status after %v = %d, want 0\n%s", sig, code, p.stderr.String())
	}
}

// assertSeededLogin 断言种子账号可以登录并列出四个默认平台，返回登录得到的令牌对。
func assertSeededLogin(t *testing.T, port int) tokenPair {
	t.Helper()
	tokens := login(t, baseURL(port), store.SeedUsername, testAdminPassword)
	names := platformNames(t, baseURL(port), tokens.AccessToken)
	want := slices.Sorted(slices.Values(store.SeedPlatforms))
	if got := slices.Sorted(slices.Values(names)); !slices.Equal(got, want) {
		t.Fatalf("platforms = %v, want %v", names, want)
	}
	return tokens
}

// assertSingleFileDatabase 断言数据目录里没有日志伴生文件，并且数据库通过完整性检查。
func assertSingleFileDatabase(t *testing.T, dbPath string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if strings.HasSuffix(e.Name(), suffix) {
				t.Errorf("data directory contains %s after shutdown", e.Name())
			}
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		t.Fatal(err)
	}
	if result != "ok" {
		t.Fatalf("integrity_check = %q, want ok", result)
	}
}

// TestGracefulShutdown 验证首次启动完成初始化、种子账号可用，SIGTERM 与 SIGINT 都让进程以状态 0 退出且数据库保持单文件、完整。
func TestGracefulShutdown(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			root := t.TempDir()
			port := freePort(t)
			env := baseEnv(t, root, port)
			p := start(t, env, emptyWorkDir(t))
			p.waitReady(t, port)
			tokens := assertSeededLogin(t, port)
			p.stop(t, sig)
			assertSingleFileDatabase(t, filepath.Join(root, "data", "data.db"))
			assertNotContains(t, p.stderr.String(), testEncryptionKey, testJWTSecret, testRefreshSecret, testAdminPassword, tokens.AccessToken, tokens.RefreshToken)
		})
	}
}

// TestDefaultDatabaseUnderHome 验证未设置 DATABASE_URL 时数据库位于 $HOME/.WebTOTP/data.db。
func TestDefaultDatabaseUnderHome(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	delete(env, "DATABASE_URL")
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	assertSeededLogin(t, port)
	p.stop(t, syscall.SIGTERM)
	want := filepath.Join(env["HOME"], ".WebTOTP", "data.db")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("database not created at %s: %v", want, err)
	}
	if !strings.Contains(p.stderr.String(), want) {
		t.Errorf("startup log does not name database path %s", want)
	}
	assertSingleFileDatabase(t, want)
}

// TestDefaultDatabaseIgnoresLegacyLocation 验证 $HOME/.otp/otp.db 已存在时服务器仍在 $HOME/.WebTOTP/data.db 新建数据库，且旧文件字节不变、旁边没有产生任何副产物。
func TestDefaultDatabaseIgnoresLegacyLocation(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	delete(env, "DATABASE_URL")
	legacyDir := filepath.Join(env["HOME"], ".otp")
	legacy := []byte("legacy-bytes-that-must-stay-untouched\x00\x01\x02")
	writeFile(t, legacyDir, "otp.db", string(legacy))
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	assertSeededLogin(t, port)
	p.stop(t, syscall.SIGTERM)
	want := filepath.Join(env["HOME"], ".WebTOTP", "data.db")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("database not created at %s: %v", want, err)
	}
	if !strings.Contains(p.stderr.String(), want) {
		t.Errorf("startup log does not name database path %s", want)
	}
	assertSingleFileDatabase(t, want)
	got, err := os.ReadFile(filepath.Join(legacyDir, "otp.db"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, legacy) {
		t.Errorf("legacy database changed: got %q want %q", got, legacy)
	}
	entries, err := os.ReadDir(legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "otp.db" {
		t.Errorf("legacy directory has unexpected entries: %v", entries)
	}
}

// TestWebDirOverride 验证 --web-dir 与 WEB_DIR 指定的目录提供 Web 文件，且 --web-dir 优先。
func TestWebDirOverride(t *testing.T) {
	root := t.TempDir()
	flagDir := filepath.Join(root, "flag-web")
	envDir := filepath.Join(root, "env-web")
	writeFile(t, flagDir, "index.html", "<p>served-from-flag-dir</p>")
	writeFile(t, envDir, "index.html", "<p>served-from-env-dir</p>")

	cases := []struct {
		name   string
		args   []string
		webEnv string
		want   string
	}{
		{name: "flag", args: []string{"--web-dir", flagDir}, want: "served-from-flag-dir"},
		{name: "environment", webEnv: envDir, want: "served-from-env-dir"},
		{name: "flag wins", args: []string{"--web-dir=" + flagDir}, webEnv: envDir, want: "served-from-flag-dir"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			port := freePort(t)
			env := baseEnv(t, t.TempDir(), port)
			if c.webEnv != "" {
				env["WEB_DIR"] = c.webEnv
			}
			p := start(t, env, emptyWorkDir(t), c.args...)
			p.waitReady(t, port)
			status, _, body := get(t, baseURL(port)+"/")
			if status != http.StatusOK || !strings.Contains(body, c.want) {
				t.Fatalf("GET / = %d %q, want 200 containing %q", status, body, c.want)
			}
			status, _, body = get(t, baseURL(port)+"/some/client/route")
			if status != http.StatusOK || !strings.Contains(body, c.want) {
				t.Fatalf("GET /some/client/route = %d %q, want 200 containing %q", status, body, c.want)
			}
			if !strings.Contains(p.stderr.String(), "web=directory") {
				t.Errorf("startup log does not report the directory web source")
			}
			p.stop(t, syscall.SIGTERM)
		})
	}
}

// TestWithoutWebBundle 验证没有内嵌产物也未指定目录时照常提供 API、记录警告且 / 返回 404；内嵌产物存在时改为断言返回 HTML。
func TestWithoutWebBundle(t *testing.T) {
	_, embedded := webui.Embedded()
	port := freePort(t)
	p := start(t, baseEnv(t, t.TempDir(), port), emptyWorkDir(t))
	p.waitReady(t, port)
	assertSeededLogin(t, port)
	status, header, body := get(t, baseURL(port)+"/")
	out := p.stderr.String()
	if embedded {
		t.Log("embedded web bundle present; checking that it is served instead of the absent-bundle behavior")
		if status != http.StatusOK || !strings.HasPrefix(header.Get("Content-Type"), "text/html") {
			t.Fatalf("GET / = %d %s, want 200 text/html", status, header.Get("Content-Type"))
		}
		if !strings.Contains(out, "web=embedded") {
			t.Errorf("startup log does not report the embedded web source")
		}
	} else {
		if status != http.StatusNotFound {
			t.Fatalf("GET / = %d %q, want 404", status, body)
		}
		if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "no web app is available") {
			t.Errorf("missing warning about the absent web app")
		}
		if !strings.Contains(out, "web=none") {
			t.Errorf("startup log does not report the absent web source")
		}
	}
	p.stop(t, syscall.SIGTERM)
}

// TestRefreshSecretDerived 验证未设置 JWT_REFRESH_SECRET 时照常启动、记录点名该变量的警告，签发的 refresh token 用派生密钥签名且旧回退常量无法校验。
func TestRefreshSecretDerived(t *testing.T) {
	port := freePort(t)
	env := baseEnv(t, t.TempDir(), port)
	delete(env, "JWT_REFRESH_SECRET")
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	tokens := assertSeededLogin(t, port)
	p.stop(t, syscall.SIGTERM)
	out := p.stderr.String()
	warned := false
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "level=WARN") && strings.Contains(line, "JWT_REFRESH_SECRET") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("missing warning naming JWT_REFRESH_SECRET")
	}
	derivedKey := config.DeriveRefreshSecret(testJWTSecret)
	derived := auth.NewTokens(auth.TokenConfig{AccessSecret: testJWTSecret, RefreshSecret: derivedKey})
	if _, err := derived.VerifyRefresh(tokens.RefreshToken); err != nil {
		t.Errorf("refresh token is not signed with the derived key: %v", err)
	}
	oldFallback := auth.NewTokens(auth.TokenConfig{AccessSecret: testJWTSecret, RefreshSecret: "default-refresh-secret"})
	if _, err := oldFallback.VerifyRefresh(tokens.RefreshToken); err == nil {
		t.Errorf("refresh token verifies under the earlier public fallback value")
	}
	assertNotContains(t, out, derivedKey, testEncryptionKey, testJWTSecret, testAdminPassword, tokens.AccessToken, tokens.RefreshToken)
}

// TestDotEnvInWorkingDirectory 验证工作目录的 .env 补足缺失变量，且进程环境中的 PORT 优先于 .env。
func TestDotEnvInWorkingDirectory(t *testing.T) {
	const dotEnvSecret = "jwt-secret-only-in-dotenv-77aa-0123456789"
	port := freePort(t)
	dotEnvPort := freePort(t)
	workDir := emptyWorkDir(t)
	writeFile(t, workDir, ".env", "# test configuration\nJWT_SECRET="+dotEnvSecret+"\nPORT="+strconv.Itoa(dotEnvPort)+"\n")
	env := baseEnv(t, t.TempDir(), port)
	delete(env, "JWT_SECRET")
	p := start(t, env, workDir)
	p.waitReady(t, port)
	tokens := assertSeededLogin(t, port)
	accessTokens := auth.NewTokens(auth.TokenConfig{AccessSecret: dotEnvSecret, RefreshSecret: testRefreshSecret})
	if _, err := accessTokens.VerifyAccess(tokens.AccessToken); err != nil {
		t.Errorf("access token is not signed with the JWT_SECRET from .env: %v", err)
	}
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(dotEnvPort), 500*time.Millisecond); err == nil {
		conn.Close()
		t.Errorf("port %d from .env accepts connections; the process environment PORT should win", dotEnvPort)
	}
	p.stop(t, syscall.SIGTERM)
	assertNotContains(t, p.stderr.String(), dotEnvSecret, testEncryptionKey, testRefreshSecret, tokens.AccessToken, tokens.RefreshToken)
}

// TestUnwritableDatabaseLocationFails 验证数据库位置不可写时以非零状态退出并点名路径。
func TestUnwritableDatabaseLocationFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses directory permissions")
	}
	root := t.TempDir()
	readOnly := filepath.Join(root, "read-only")
	if err := os.Mkdir(readOnly, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(readOnly, 0o700); err != nil {
			t.Error(err)
		}
	})
	dbPath := filepath.Join(readOnly, "data", "data.db")
	port := freePort(t)
	env := baseEnv(t, root, port)
	env["DATABASE_URL"] = "file:" + dbPath
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{dbPath})
	assertNotContains(t, out, testEncryptionKey, testJWTSecret, testRefreshSecret)
}
