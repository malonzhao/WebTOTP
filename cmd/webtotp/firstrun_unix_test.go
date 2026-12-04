//go:build unix

package main

import (
	"database/sql"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/malonzhao/WebTOTP/internal/store"
)

// legacyDBFixture 是只读夹具 legacy.db 的位置。
const legacyDBFixture = "../../testdata/legacy.db"

// legacyEncryptionKey 是 legacy.db 中密文所用、未公开的 ENCRYPTION_KEY。
const legacyEncryptionKey = "0123456789abcdef0123456789abcdef"

// legacyAdminPassword 是 legacy.db 中 admin 用户的密码。
const legacyAdminPassword = "admin123"

// oldComposeValues 是本变更之前 docker/docker-compose.yaml 发布的三个密钥。
var oldComposeValues = map[string]string{
	"ENCRYPTION_KEY":     "abcdefghijklmnopqrstuvwxyz123456",
	"JWT_SECRET":         "webtotp_secret_key",
	"JWT_REFRESH_SECRET": "webtotp_refresh_secret_key",
}

// generatedPasswordLine 匹配记录生成管理员密码的日志行并取出密码。
var generatedPasswordLine = regexp.MustCompile(`level=WARN msg="initial administrator password generated" username=admin password=([A-Za-z0-9]+) `)

// databasePath 返回 baseEnv 在 root 下配置的数据库文件路径。
func databasePath(root string) string {
	return filepath.Join(root, "data", "otp.db")
}

// copyLegacyInto 把 legacy.db 复制到 root 下的数据库位置。
func copyLegacyInto(t *testing.T, root string) {
	t.Helper()
	src, err := os.Open(legacyDBFixture)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst := databasePath(root)
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, src); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// assertNoTables 断言 path 处的数据库不存在或不含任何表。
func assertNoTables(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("database %s has %d tables after a refused first start", path, n)
	}
}

// assertLoginRejected 断言给定账号登录返回 401。
func assertLoginRejected(t *testing.T, port int, username, password string) {
	t.Helper()
	if status, raw := postLogin(t, baseURL(port), username, password); status != http.StatusUnauthorized {
		t.Fatalf("login as %s with a wrong password = %d %s, want 401", username, status, raw)
	}
}

// warnLines 返回 out 中级别为 WARN 且包含 want 的日志行。
func warnLines(out, want string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "level=WARN") && strings.Contains(line, want) {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestNewDatabaseWithOldComposeValuesFails 对应场景 “New installation with the example Compose values”：空数据目录用旧 Compose 密钥启动时非零退出、点名每个变量且不建任何表。
func TestNewDatabaseWithOldComposeValuesFails(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	for k, v := range oldComposeValues {
		env[k] = v
	}
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{"ENCRYPTION_KEY", "JWT_SECRET", "JWT_REFRESH_SECRET", "level=ERROR"})
	assertNotContains(t, out, oldComposeValues["ENCRYPTION_KEY"], oldComposeValues["JWT_SECRET"], oldComposeValues["JWT_REFRESH_SECRET"], testAdminPassword)
	var errorLines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "level=ERROR") {
			errorLines = append(errorLines, line)
		}
	}
	if len(errorLines) != 1 || !strings.Contains(errorLines[0], "ENCRYPTION_KEY") || !strings.Contains(errorLines[0], "JWT_SECRET") {
		t.Errorf("want one error entry naming ENCRYPTION_KEY and JWT_SECRET, got %q", errorLines)
	}
	assertNoTables(t, databasePath(root))
}

// TestNewDatabaseWithEqualJWTSecretsFails 对应场景 “Equal JWT secrets on a new installation”。
func TestNewDatabaseWithEqualJWTSecretsFails(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	env["JWT_REFRESH_SECRET"] = testJWTSecret
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{"JWT_SECRET and JWT_REFRESH_SECRET are equal"})
	assertNotContains(t, out, testEncryptionKey, testJWTSecret, testAdminPassword)
	assertNoTables(t, databasePath(root))
}

// TestLegacyDatabaseWithPublishedSecretsStartsWithWarnings 对应场景 “Existing installation with an example encryption key”：legacy.db 副本带公开密钥照常启动，每个弱点一条警告，ENCRYPTION_KEY 那条点名 rotate-key。
func TestLegacyDatabaseWithPublishedSecretsStartsWithWarnings(t *testing.T) {
	root := t.TempDir()
	copyLegacyInto(t, root)
	port := freePort(t)
	env := baseEnv(t, root, port)
	delete(env, "ADMIN_PASSWORD")
	for k, v := range oldComposeValues {
		env[k] = v
	}
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	tokens := login(t, baseURL(port), "alice", "alice-pass-1")
	if names := platformNames(t, baseURL(port), tokens.AccessToken); len(names) == 0 {
		t.Fatal("legacy platforms are not listed")
	}
	p.stop(t, syscall.SIGTERM)
	out := p.stderr.String()

	weak := warnLines(out, `msg="weak secret"`)
	if len(weak) != 5 {
		t.Errorf("weak secret warnings = %d, want 5 (one per weakness)\n%s", len(weak), strings.Join(weak, "\n"))
	}
	keyWarnings := warnLines(out, "problem=\"ENCRYPTION_KEY")
	if len(keyWarnings) != 1 || !strings.Contains(keyWarnings[0], "rotate-key") {
		t.Errorf("ENCRYPTION_KEY warning does not name rotate-key: %q", keyWarnings)
	}
	for _, name := range []string{"JWT_SECRET", "JWT_REFRESH_SECRET"} {
		if len(warnLines(out, "variables="+name+" ")) == 0 {
			t.Errorf("missing warning for %s", name)
		}
	}
	if strings.Contains(out, "initial administrator password generated") {
		t.Error("an initialized database must not generate an administrator password")
	}
	assertNotContains(t, out, oldComposeValues["ENCRYPTION_KEY"], oldComposeValues["JWT_SECRET"], oldComposeValues["JWT_REFRESH_SECRET"], tokens.AccessToken, tokens.RefreshToken)
}

// TestFirstRunWithAdminPassword 对应首次初始化场景 “Empty data volume”：ADMIN_PASSWORD 可登录并列出四个平台，admin123 被拒，且不生成密码。
func TestFirstRunWithAdminPassword(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	p := start(t, baseEnv(t, root, port), emptyWorkDir(t))
	p.waitReady(t, port)
	assertSeededLogin(t, port)
	assertLoginRejected(t, port, store.SeedUsername, "admin123")
	p.stop(t, syscall.SIGTERM)
	out := p.stderr.String()
	if strings.Contains(out, "initial administrator password generated") {
		t.Error("a password was generated although ADMIN_PASSWORD is set")
	}
	assertNotContains(t, out, testAdminPassword)
	if _, err := os.Stat(databasePath(root)); err != nil {
		t.Fatalf("database file not created: %v", err)
	}
}

// TestFirstRunGeneratesAdminPassword 对应首次初始化场景 “Empty data volume without an administrator password”：日志恰好一条生成的密码，它能登录而 admin123 被拒，重启后不再记录。
func TestFirstRunGeneratesAdminPassword(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	delete(env, "ADMIN_PASSWORD")
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	out := p.stderr.String()
	matches := generatedPasswordLine.FindAllStringSubmatch(out, -1)
	if len(matches) != 1 {
		t.Fatalf("generated password entries = %d, want 1\n%s", len(matches), out)
	}
	password := matches[0][1]
	if len(password) != store.GeneratedAdminPasswordLength {
		t.Fatalf("generated password has %d characters, want %d", len(password), store.GeneratedAdminPasswordLength)
	}
	if !strings.Contains(matches[0][0], "password=") || !strings.Contains(out, "change this password") {
		t.Errorf("generated password entry lacks the change-password hint\n%s", out)
	}
	tokens := login(t, baseURL(port), store.SeedUsername, password)
	if names := platformNames(t, baseURL(port), tokens.AccessToken); len(names) != len(store.SeedPlatforms) {
		t.Fatalf("platforms = %v, want %d", names, len(store.SeedPlatforms))
	}
	assertLoginRejected(t, port, store.SeedUsername, "admin123")
	p.stop(t, syscall.SIGTERM)

	port = freePort(t)
	env["PORT"] = strconv.Itoa(port)
	again := start(t, env, emptyWorkDir(t))
	again.waitReady(t, port)
	login(t, baseURL(port), store.SeedUsername, password)
	again.stop(t, syscall.SIGTERM)
	if strings.Contains(again.stderr.String(), "initial administrator password generated") {
		t.Error("restart on the initialized database logged a generated password again")
	}
}

// TestFirstRunShortAdminPasswordFails 对应首次初始化场景 “Administrator password too short”：非零退出、点名 ADMIN_PASSWORD、不含取值且不建任何表。
func TestFirstRunShortAdminPasswordFails(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	env["ADMIN_PASSWORD"] = "short-pw-11"
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{"ADMIN_PASSWORD"})
	assertNotContains(t, out, "short-pw-11", testEncryptionKey, testJWTSecret, testRefreshSecret)
	assertNoTables(t, databasePath(root))
}

// TestAdminPasswordIgnoredOnInitializedDatabase 对应首次初始化场景 “Administrator password on an initialized database”：记一条 info，原密码仍可登录而 ADMIN_PASSWORD 不行。
func TestAdminPasswordIgnoredOnInitializedDatabase(t *testing.T) {
	root := t.TempDir()
	copyLegacyInto(t, root)
	port := freePort(t)
	env := baseEnv(t, root, port)
	env["ENCRYPTION_KEY"] = legacyEncryptionKey
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	login(t, baseURL(port), store.SeedUsername, legacyAdminPassword)
	assertLoginRejected(t, port, store.SeedUsername, testAdminPassword)
	p.stop(t, syscall.SIGTERM)
	out := p.stderr.String()
	var infoLines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "level=INFO") && strings.Contains(line, "ADMIN_PASSWORD is ignored") {
			infoLines = append(infoLines, line)
		}
	}
	if len(infoLines) != 1 {
		t.Errorf("info entries about the ignored ADMIN_PASSWORD = %d, want 1\n%s", len(infoLines), out)
	}
	if len(warnLines(out, `msg="weak secret"`)) != 0 {
		t.Errorf("unexpected weak secret warnings\n%s", out)
	}
	assertNotContains(t, out, testAdminPassword, legacyEncryptionKey)
}
