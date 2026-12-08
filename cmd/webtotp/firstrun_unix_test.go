//go:build unix

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/config"
	"github.com/malonzhao/WebTOTP/internal/store"
	"github.com/malonzhao/WebTOTP/internal/totp"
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

// goldenFixture 是 testdata/golden.json 的位置。
const goldenFixture = "../../testdata/golden.json"

// legacyUserPasswords 是 legacy.db 中可登录用户的密码。
var legacyUserPasswords = map[string]string{
	"admin": legacyAdminPassword,
	"alice": "alice-pass-1",
}

// goldenBinding 是 golden.json 中记录的一个 legacy.db 绑定。
type goldenBinding struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Secret      string `json:"secret"`
	Decryptable bool   `json:"decryptable"`
}

// loadGoldenBindings 读取 golden.json 中的 legacy.db 绑定。
func loadGoldenBindings(t *testing.T) []goldenBinding {
	t.Helper()
	raw, err := os.ReadFile(goldenFixture)
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		LegacyBindings []goldenBinding `json:"legacyBindings"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.LegacyBindings) == 0 {
		t.Fatal("golden.json lists no legacy bindings")
	}
	return golden.LegacyBindings
}

// withSQL 以 database/sql 打开 path 处的数据库并把连接交给 fn。
func withSQL(t *testing.T, path string, fn func(db *sql.DB)) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	fn(db)
}

// removeUndecryptable 从 root 下的 legacy.db 副本中删除 golden.json 标记为无法解密的绑定，返回剩余的绑定。
func removeUndecryptable(t *testing.T, root string, golden []goldenBinding) []goldenBinding {
	t.Helper()
	var kept []goldenBinding
	withSQL(t, databasePath(root), func(db *sql.DB) {
		for _, b := range golden {
			if b.Decryptable {
				kept = append(kept, b)
				continue
			}
			if _, err := db.Exec(`DELETE FROM "user_platforms" WHERE "id" = ?`, b.ID); err != nil {
				t.Fatal(err)
			}
		}
	})
	return kept
}

// servedCodeSecondaryPassword 是 assertServedCodes 为每个用户设置的二级密码。
const servedCodeSecondaryPassword = "served-codes-secondary"

// apiJSON 以访问令牌向 base 上的 path 发送 JSON 请求，状态码不等于 status 时测试失败，返回解析后的响应体。
func apiJSON(t *testing.T, base, method, path, accessToken string, body any, status int) map[string]any {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(method, base+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != status {
		t.Fatalf("%s %s status = %d, want %d; body %s", method, path, resp.StatusCode, status, raw)
	}
	var view map[string]any
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatalf("decode %s %s: %v", method, path, err)
	}
	return view
}

// revealedCode 是一次 reveal 返回的验证码及其服务器时刻。
type revealedCode struct {
	code string
	at   time.Time
}

// revealCodes 用登录密码为用户设置二级密码、校验得到 reveal grant，再逐个 reveal 绑定，返回 id 到验证码与服务器时刻的映射。
func revealCodes(t *testing.T, base, password, accessToken string, ids []string) map[string]revealedCode {
	t.Helper()
	apiJSON(t, base, http.MethodPut, "/api/users/secondary-password", accessToken, map[string]string{
		"currentPassword":          password,
		"newSecondaryPassword":     servedCodeSecondaryPassword,
		"confirmSecondaryPassword": servedCodeSecondaryPassword,
	}, http.StatusOK)
	verified := apiJSON(t, base, http.MethodPost, "/api/users/secondary-password/verify", accessToken,
		map[string]string{"secondaryPassword": servedCodeSecondaryPassword}, http.StatusOK)
	grant, ok := verified["revealGrant"].(string)
	if !ok || grant == "" {
		t.Fatalf("verification returned no reveal grant: %v", verified)
	}
	codes := map[string]revealedCode{}
	for _, id := range ids {
		view := apiJSON(t, base, http.MethodPost, "/api/user-platforms/"+id+"/reveal", accessToken,
			map[string]string{"grant": grant, "purpose": "copy"}, http.StatusOK)
		code, _ := view["token"].(string)
		serverTime, _ := view["serverTime"].(float64)
		codes[id] = revealedCode{code: code, at: time.UnixMilli(int64(serverTime))}
	}
	return codes
}

// assertServedCodes 断言 port 上运行的服务器为每个可登录用户 reveal 出的验证码与用 plaintexts 在服务器时刻算出的验证码一致。
func assertServedCodes(t *testing.T, port int, bindings []goldenBinding, plaintexts map[string]string) {
	t.Helper()
	checked := 0
	for _, user := range slices.Sorted(maps.Keys(legacyUserPasswords)) {
		var ids []string
		for _, b := range bindings {
			if b.Username == user {
				ids = append(ids, b.ID)
			}
		}
		password := legacyUserPasswords[user]
		tokens := login(t, baseURL(port), user, password)
		codes := revealCodes(t, baseURL(port), password, tokens.AccessToken, ids)
		for _, id := range ids {
			if want := totp.Code(plaintexts[id], codes[id].at); codes[id].code != want {
				t.Errorf("API code of %s = %q, want %q", id, codes[id].code, want)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no binding codes were checked through the API")
	}
}

// rekeyLegacyCopy 是把 root 下 legacy.db 副本中可解密的绑定改为以 key 加密的夹具准备函数，返回这些绑定及其明文。
func rekeyLegacyCopy(t *testing.T, root, key string) ([]goldenBinding, map[string]string) {
	t.Helper()
	bindings := removeUndecryptable(t, root, loadGoldenBindings(t))
	oldBox, newBox := mustBox(t, legacyEncryptionKey), mustBox(t, key)
	ctx := context.Background()
	db, err := store.OpenExisting(ctx, databasePath(root), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	n, err := db.RewriteBindingSecrets(ctx, func(current []store.BindingSecret) ([]string, error) {
		out := make([]string, len(current))
		for i, b := range current {
			secret, err := oldBox.Decrypt(b.EncryptedSecret)
			if err != nil {
				return nil, fmt.Errorf("decrypt binding %s: %w", b.ID, err)
			}
			if out[i], err = newBox.Encrypt(secret); err != nil {
				return nil, fmt.Errorf("encrypt binding %s: %w", b.ID, err)
			}
		}
		return out, nil
	})
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	if n != len(bindings) {
		t.Fatalf("re-encrypted %d bindings, want %d", n, len(bindings))
	}
	plaintexts := map[string]string{}
	for _, b := range bindings {
		plaintexts[b.ID] = b.Secret
	}
	return bindings, plaintexts
}

// databasePath 返回 baseEnv 在 root 下配置的数据库文件路径。
func databasePath(root string) string {
	return filepath.Join(root, "data", "data.db")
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

// TestLegacyDatabaseWithPublishedSecretsStartsWithWarnings 对应场景 “Existing installation with an example encryption key”：密文改为以公开密钥加密的 legacy.db 副本带公开密钥照常启动并给出与明文一致的验证码，每个弱点一条警告，ENCRYPTION_KEY 那条点名 rotate-key。
func TestLegacyDatabaseWithPublishedSecretsStartsWithWarnings(t *testing.T) {
	cases := []struct {
		name string
		key  string
	}{
		{"old compose value", oldComposeValues["ENCRYPTION_KEY"]},
		{"placeholder", config.PlaceholderEncryptionKey},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			copyLegacyInto(t, root)
			bindings, plaintexts := rekeyLegacyCopy(t, root, c.key)
			port := freePort(t)
			env := baseEnv(t, root, port)
			delete(env, "ADMIN_PASSWORD")
			for k, v := range oldComposeValues {
				env[k] = v
			}
			env["ENCRYPTION_KEY"] = c.key
			p := start(t, env, emptyWorkDir(t))
			p.waitReady(t, port)
			tokens := login(t, baseURL(port), "alice", "alice-pass-1")
			if names := platformNames(t, baseURL(port), tokens.AccessToken); len(names) == 0 {
				t.Fatal("legacy platforms are not listed")
			}
			assertServedCodes(t, port, bindings, plaintexts)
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
			assertNotContains(t, out, c.key, oldComposeValues["JWT_SECRET"], oldComposeValues["JWT_REFRESH_SECRET"], tokens.AccessToken, tokens.RefreshToken)
		})
	}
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
