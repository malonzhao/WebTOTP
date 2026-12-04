//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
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

// goldenFixture 是 testdata/golden.json 的位置。
const goldenFixture = "../../testdata/golden.json"

// legacyUserPasswords 是 legacy.db 中可登录用户的密码。
var legacyUserPasswords = map[string]string{
	"admin": legacyAdminPassword,
	"alice": "alice-pass-1",
}

// codeInstants 是比较轮换前后验证码时使用的固定时刻。
var codeInstants = []time.Time{
	time.UnixMilli(1_700_000_000_000),
	time.UnixMilli(1_700_000_010_000),
	time.UnixMilli(2_000_000_000_000),
}

// goldenBinding 是 golden.json 中记录的一个 legacy.db 绑定。
type goldenBinding struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Secret      string `json:"secret"`
	Decryptable bool   `json:"decryptable"`
}

// bindingRow 是 user_platforms 中与轮换相关的列，时间列保留 quote() 后的存储形式。
type bindingRow struct {
	EncryptedSecret string
	CreatedAt       string
	UpdatedAt       string
	UpdatedAtMillis int64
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

// readBindingRows 读出 path 处数据库的全部绑定，以 id 为键。
func readBindingRows(t *testing.T, path string) map[string]bindingRow {
	t.Helper()
	out := map[string]bindingRow{}
	withSQL(t, path, func(db *sql.DB) {
		rows, err := db.Query(`SELECT "id", "encryptedSecret", quote("createdAt"), quote("updatedAt"), CAST("updatedAt" AS INTEGER) FROM "user_platforms"`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var r bindingRow
			if err := rows.Scan(&id, &r.EncryptedSecret, &r.CreatedAt, &r.UpdatedAt, &r.UpdatedAtMillis); err != nil {
				t.Fatal(err)
			}
			out[id] = r
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	})
	return out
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

// readFileBytes 返回 path 的完整内容。
func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// rotationEnv 返回只含 rotate-key 所需变量的环境：HOME、TMPDIR、DATABASE_URL、ENCRYPTION_KEY 与 NEW_ENCRYPTION_KEY。
func rotationEnv(t *testing.T, root, currentKey, newKey string) testEnv {
	t.Helper()
	env := baseEnv(t, root, 0)
	for _, k := range []string{"PORT", "JWT_SECRET", "JWT_REFRESH_SECRET", "ADMIN_PASSWORD"} {
		delete(env, k)
	}
	env["ENCRYPTION_KEY"] = currentKey
	env["NEW_ENCRYPTION_KEY"] = newKey
	return env
}

// rotate 运行一次 rotate-key 并返回退出状态与输出。
func rotate(t *testing.T, env testEnv, workDir string) (int, string) {
	t.Helper()
	p := start(t, env, workDir, "rotate-key")
	code := p.waitExit(t)
	return code, p.stderr.String()
}

// batchCodes 用访问令牌请求一批绑定的验证码，返回服务器时刻与 id 到验证码的映射。
func batchCodes(t *testing.T, base, accessToken string, ids []string) (time.Time, map[string]string) {
	t.Helper()
	body, err := json.Marshal(map[string][]string{"ids": ids})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, base+"/api/user-platforms/otp/batch", bytes.NewReader(body))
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
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("batch codes status = %d, body %s", resp.StatusCode, raw)
	}
	var view struct {
		Items []struct {
			ID    string `json:"id"`
			Token string `json:"token"`
		} `json:"items"`
		ServerTime int64 `json:"serverTime"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatalf("decode batch codes: %v", err)
	}
	codes := map[string]string{}
	for _, it := range view.Items {
		codes[it.ID] = it.Token
	}
	return time.UnixMilli(view.ServerTime), codes
}

// assertAPICodes 在 root 下的数据库上以 key 启动服务器，断言每个可登录用户的验证码 API 结果与用 plaintexts 在服务器时刻算出的验证码一致。
func assertAPICodes(t *testing.T, root, key string, bindings []goldenBinding, plaintexts map[string]string) {
	t.Helper()
	port := freePort(t)
	env := baseEnv(t, root, port)
	env["ENCRYPTION_KEY"] = key
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	checked := 0
	for _, user := range slices.Sorted(maps.Keys(legacyUserPasswords)) {
		var ids []string
		for _, b := range bindings {
			if b.Username == user {
				ids = append(ids, b.ID)
			}
		}
		tokens := login(t, baseURL(port), user, legacyUserPasswords[user])
		at, codes := batchCodes(t, baseURL(port), tokens.AccessToken, ids)
		for _, id := range ids {
			if want := totp.Code(plaintexts[id], at); codes[id] != want {
				t.Errorf("API code of %s = %q, want %q", id, codes[id], want)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no binding codes were checked through the API")
	}
	p.stop(t, syscall.SIGTERM)
}

// TestRotateKeySucceeds 对应场景 “Successful rotation”：报告的条数正确且退出 0，新密钥解出的明文与轮换前一致，同一时刻的验证码前后相同，用新密钥启动的服务器经 API 给出相同的验证码。
func TestRotateKeySucceeds(t *testing.T) {
	root := t.TempDir()
	copyLegacyInto(t, root)
	bindings := removeUndecryptable(t, root, loadGoldenBindings(t))
	dbPath := databasePath(root)

	oldBox := mustBox(t, legacyEncryptionKey)
	newBox := mustBox(t, testNewEncryptionKey)
	before := readBindingRows(t, dbPath)
	if len(before) != len(bindings) {
		t.Fatalf("bindings before rotation = %d, want %d", len(before), len(bindings))
	}
	plaintexts := map[string]string{}
	codesBefore := map[string][]string{}
	for _, b := range bindings {
		secret, err := oldBox.Decrypt(before[b.ID].EncryptedSecret)
		if err != nil || secret != b.Secret {
			t.Fatalf("binding %s decrypts to %q, %v before rotation; golden secret %q", b.ID, secret, err, b.Secret)
		}
		plaintexts[b.ID] = secret
		for _, at := range codeInstants {
			codesBefore[b.ID] = append(codesBefore[b.ID], totp.Code(secret, at))
		}
	}
	assertAPICodes(t, root, legacyEncryptionKey, bindings, plaintexts)

	started := time.Now().UnixMilli()
	code, out := rotate(t, rotationEnv(t, root, legacyEncryptionKey, testNewEncryptionKey), emptyWorkDir(t))
	if code != 0 {
		t.Fatalf("rotate-key exit status = %d, want 0\n%s", code, out)
	}
	want := `level=INFO msg="encryption key rotated" reencrypted=` + strconv.Itoa(len(bindings)) + " database=" + dbPath
	if !strings.Contains(out, want) {
		t.Errorf("output does not contain %q\n%s", want, out)
	}
	assertNotContains(t, out, legacyEncryptionKey, testNewEncryptionKey)

	after := readBindingRows(t, dbPath)
	if !slices.Equal(slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(before))) {
		t.Fatalf("binding ids changed: %v -> %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
	for _, b := range bindings {
		row := after[b.ID]
		if row.EncryptedSecret == before[b.ID].EncryptedSecret {
			t.Errorf("binding %s kept its ciphertext", b.ID)
		}
		if _, err := oldBox.Decrypt(row.EncryptedSecret); err == nil {
			t.Errorf("binding %s still decrypts with the old key", b.ID)
		}
		secret, err := newBox.Decrypt(row.EncryptedSecret)
		if err != nil || secret != plaintexts[b.ID] {
			t.Errorf("binding %s decrypts to %q, %v with the new key; want %q", b.ID, secret, err, plaintexts[b.ID])
			continue
		}
		for i, at := range codeInstants {
			if got := totp.Code(secret, at); got != codesBefore[b.ID][i] {
				t.Errorf("binding %s code at %v = %s after rotation, %s before", b.ID, at, got, codesBefore[b.ID][i])
			}
		}
		if row.CreatedAt != before[b.ID].CreatedAt {
			t.Errorf("binding %s createdAt changed: %s -> %s", b.ID, before[b.ID].CreatedAt, row.CreatedAt)
		}
		if row.UpdatedAtMillis < started || row.UpdatedAt != strconv.FormatInt(row.UpdatedAtMillis, 10) {
			t.Errorf("binding %s updatedAt = %s, want integer milliseconds at or after %d", b.ID, row.UpdatedAt, started)
		}
	}

	assertAPICodes(t, root, testNewEncryptionKey, bindings, plaintexts)
}

// TestRotateKeyWrongCurrentKey 对应场景 “Wrong current key”：非零退出、报出无法解密的绑定数，user_platforms 的密文与 updatedAt 以及整个库文件逐字节不变。
func TestRotateKeyWrongCurrentKey(t *testing.T) {
	cases := []struct {
		name string
		key  string
		want string
	}{
		{name: "wrong key", key: testEncryptionKey, want: "17 of 17 bindings cannot be decrypted with ENCRYPTION_KEY"},
		{name: "one undecryptable binding", key: legacyEncryptionKey, want: "1 of 17 bindings cannot be decrypted with ENCRYPTION_KEY"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			copyLegacyInto(t, root)
			dbPath := databasePath(root)
			rowsBefore := readBindingRows(t, dbPath)
			fileBefore := readFileBytes(t, dbPath)
			code, out := rotate(t, rotationEnv(t, root, c.key, testNewEncryptionKey), emptyWorkDir(t))
			if code == 0 {
				t.Fatalf("rotate-key exit status = 0, want non-zero\n%s", out)
			}
			if !strings.Contains(out, "level=ERROR") || !strings.Contains(out, c.want) || !strings.Contains(out, "nothing was changed") {
				t.Errorf("output does not report %q\n%s", c.want, out)
			}
			if strings.Contains(out, "encryption key rotated") {
				t.Errorf("output reports success\n%s", out)
			}
			assertNotContains(t, out, c.key, testNewEncryptionKey)
			if got := readBindingRows(t, dbPath); !maps.Equal(got, rowsBefore) {
				t.Errorf("user_platforms changed")
			}
			if !bytes.Equal(readFileBytes(t, dbPath), fileBefore) {
				t.Errorf("database file changed")
			}
		})
	}
}

// TestRotateKeyWhileServerRunning 对应场景 “Server still running”：服务器运行时 rotate-key 非零退出并提示先停止服务器，库内绑定不变，服务器继续正常服务。
func TestRotateKeyWhileServerRunning(t *testing.T) {
	root := t.TempDir()
	copyLegacyInto(t, root)
	dbPath := databasePath(root)
	rowsBefore := readBindingRows(t, dbPath)
	port := freePort(t)
	env := baseEnv(t, root, port)
	env["ENCRYPTION_KEY"] = legacyEncryptionKey
	server := start(t, env, emptyWorkDir(t))
	server.waitReady(t, port)

	code, out := rotate(t, rotationEnv(t, root, legacyEncryptionKey, testNewEncryptionKey), emptyWorkDir(t))
	if code == 0 {
		t.Fatalf("rotate-key exit status = 0, want non-zero\n%s", out)
	}
	for _, want := range []string{"the database is in use by another WebTOTP process", store.LockPath(dbPath), "stop the WebTOTP server"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q\n%s", want, out)
		}
	}
	assertNotContains(t, out, legacyEncryptionKey, testNewEncryptionKey)

	tokens := login(t, baseURL(port), "alice", "alice-pass-1")
	if names := platformNames(t, baseURL(port), tokens.AccessToken); len(names) == 0 {
		t.Fatal("server no longer lists platforms")
	}
	server.stop(t, syscall.SIGTERM)
	if got := readBindingRows(t, dbPath); !maps.Equal(got, rowsBefore) {
		t.Errorf("user_platforms changed")
	}
}

// TestServerStartDuringRotation 对应场景 “Server start during rotation”：持有数据库锁模拟进行中的 rotate-key，此时启动服务器非零退出并说明数据库正在使用，库文件不被打开或修改；释放锁后服务器正常启动。
func TestServerStartDuringRotation(t *testing.T) {
	root := t.TempDir()
	copyLegacyInto(t, root)
	dbPath := databasePath(root)
	fileBefore := readFileBytes(t, dbPath)
	unlock, err := store.LockDatabase(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := unlock(); err != nil {
			t.Error(err)
		}
	})
	port := freePort(t)
	env := baseEnv(t, root, port)
	env["ENCRYPTION_KEY"] = legacyEncryptionKey
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{"level=ERROR", "the database is in use by another WebTOTP process", store.LockPath(dbPath)})
	assertNotContains(t, out, legacyEncryptionKey, testJWTSecret, testRefreshSecret)
	if !bytes.Equal(readFileBytes(t, dbPath), fileBefore) {
		t.Errorf("database file changed while the lock was held")
	}

	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	p := start(t, env, emptyWorkDir(t))
	p.waitReady(t, port)
	login(t, baseURL(port), "alice", "alice-pass-1")
	p.stop(t, syscall.SIGTERM)
}

// TestSecondServerOnSameDatabaseFails 对应任务 6.1：同一个库上的第二个服务器非零退出并点名锁文件，第一个继续服务并以状态 0 退出。
func TestSecondServerOnSameDatabaseFails(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	first := start(t, env, emptyWorkDir(t))
	first.waitReady(t, port)

	secondPort := freePort(t)
	secondEnv := baseEnv(t, root, secondPort)
	expectStartupFailure(t, secondEnv, emptyWorkDir(t), secondPort, []string{"level=ERROR", "the database is in use by another WebTOTP process", store.LockPath(databasePath(root))})

	assertSeededLogin(t, port)
	first.stop(t, syscall.SIGTERM)
	assertSingleFileDatabase(t, databasePath(root))
}

// TestRotateKeyRejectsKeys 验证新密钥缺失、无效、公开或与当前密钥相同以及当前密钥无效时都非零退出、点名变量、不取锁也不改动数据库。
func TestRotateKeyRejectsKeys(t *testing.T) {
	cases := []struct {
		name    string
		current string
		next    string
		unset   bool
		want    string
	}{
		{name: "missing", current: legacyEncryptionKey, unset: true, want: "NEW_ENCRYPTION_KEY is required"},
		{name: "short", current: legacyEncryptionKey, next: testNewEncryptionKey[:31], want: "NEW_ENCRYPTION_KEY must be exactly 32 bytes"},
		{name: "invalid UTF-8", current: legacyEncryptionKey, next: "\xff" + testNewEncryptionKey[1:], want: "NEW_ENCRYPTION_KEY must be valid UTF-8"},
		{name: "placeholder", current: legacyEncryptionKey, next: config.PlaceholderEncryptionKey, want: "NEW_ENCRYPTION_KEY equals a value published in the WebTOTP examples"},
		{name: "old compose value", current: legacyEncryptionKey, next: oldComposeValues["ENCRYPTION_KEY"], want: "NEW_ENCRYPTION_KEY equals a value published in the WebTOTP examples"},
		{name: "unchanged", current: legacyEncryptionKey, next: legacyEncryptionKey, want: "NEW_ENCRYPTION_KEY equals ENCRYPTION_KEY"},
		{name: "invalid current key", current: legacyEncryptionKey[:31], next: testNewEncryptionKey, want: "ENCRYPTION_KEY must be exactly 32 bytes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			copyLegacyInto(t, root)
			dbPath := databasePath(root)
			fileBefore := readFileBytes(t, dbPath)
			env := rotationEnv(t, root, c.current, c.next)
			if c.unset {
				delete(env, "NEW_ENCRYPTION_KEY")
			}
			code, out := rotate(t, env, emptyWorkDir(t))
			if code == 0 {
				t.Fatalf("rotate-key exit status = 0, want non-zero\n%s", out)
			}
			if !strings.Contains(out, c.want) {
				t.Errorf("output does not contain %q\n%s", c.want, out)
			}
			assertNotContains(t, out, c.current, c.next, legacyEncryptionKey)
			if !bytes.Equal(readFileBytes(t, dbPath), fileBefore) {
				t.Errorf("database file changed")
			}
			if _, err := os.Stat(store.LockPath(dbPath)); !os.IsNotExist(err) {
				t.Errorf("lock file created before the configuration was accepted: %v", err)
			}
		})
	}
}

// TestRotateKeyMissingDatabase 验证库文件不存在时非零退出并点名路径，且不创建库文件、锁文件或目录。
func TestRotateKeyMissingDatabase(t *testing.T) {
	t.Run("DATABASE_URL", func(t *testing.T) {
		root := t.TempDir()
		dbPath := databasePath(root)
		code, out := rotate(t, rotationEnv(t, root, legacyEncryptionKey, testNewEncryptionKey), emptyWorkDir(t))
		if code == 0 {
			t.Fatalf("rotate-key exit status = 0, want non-zero\n%s", out)
		}
		for _, want := range []string{"database file does not exist", dbPath} {
			if !strings.Contains(out, want) {
				t.Errorf("output does not contain %q\n%s", want, out)
			}
		}
		if _, err := os.Stat(filepath.Dir(dbPath)); !os.IsNotExist(err) {
			t.Errorf("rotate-key created %s: %v", filepath.Dir(dbPath), err)
		}
	})
	t.Run("default path", func(t *testing.T) {
		root := t.TempDir()
		env := rotationEnv(t, root, legacyEncryptionKey, testNewEncryptionKey)
		delete(env, "DATABASE_URL")
		code, out := rotate(t, env, emptyWorkDir(t))
		dbPath := filepath.Join(env["HOME"], ".otp", "otp.db")
		if code == 0 || !strings.Contains(out, dbPath) {
			t.Fatalf("rotate-key exit status = %d, want non-zero naming %s\n%s", code, dbPath, out)
		}
		if _, err := os.Stat(filepath.Dir(dbPath)); !os.IsNotExist(err) {
			t.Errorf("rotate-key created %s: %v", filepath.Dir(dbPath), err)
		}
	})
}

// TestRotateKeyUninitializedDatabase 验证没有 users 与 user_platforms 表的库文件让 rotate-key 非零退出且不建表。
func TestRotateKeyUninitializedDatabase(t *testing.T) {
	root := t.TempDir()
	dbPath := databasePath(root)
	writeFile(t, filepath.Dir(dbPath), filepath.Base(dbPath), "")
	code, out := rotate(t, rotationEnv(t, root, legacyEncryptionKey, testNewEncryptionKey), emptyWorkDir(t))
	if code == 0 {
		t.Fatalf("rotate-key exit status = 0, want non-zero\n%s", out)
	}
	if !strings.Contains(out, "the database is not initialized") {
		t.Errorf("output does not report an uninitialized database\n%s", out)
	}
	assertNoTables(t, dbPath)
}

// TestRotateKeyZeroBindingsFromDotEnv 验证密钥只写在工作目录 .env、进程环境没有 JWT_SECRET 时 rotate-key 照常运行，没有绑定的库报告 0 条并以状态 0 退出。
func TestRotateKeyZeroBindingsFromDotEnv(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	server := start(t, baseEnv(t, root, port), emptyWorkDir(t))
	server.waitReady(t, port)
	server.stop(t, syscall.SIGTERM)

	env := rotationEnv(t, root, "", "")
	delete(env, "ENCRYPTION_KEY")
	delete(env, "NEW_ENCRYPTION_KEY")
	workDir := emptyWorkDir(t)
	writeFile(t, workDir, ".env", "ENCRYPTION_KEY="+testEncryptionKey+"\nNEW_ENCRYPTION_KEY="+testNewEncryptionKey+"\n")
	code, out := rotate(t, env, workDir)
	if code != 0 {
		t.Fatalf("rotate-key exit status = %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, `msg="encryption key rotated" reencrypted=0 `) {
		t.Errorf("output does not report 0 re-encrypted bindings\n%s", out)
	}
	assertNotContains(t, out, testEncryptionKey, testNewEncryptionKey)
}
