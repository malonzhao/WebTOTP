package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/i18n"
	"github.com/malonzhao/WebTOTP/internal/secretbox"
	"github.com/malonzhao/WebTOTP/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// legacyDBPath 是只读夹具 legacy.db 的位置。
const legacyDBPath = "../../testdata/legacy.db"

// goldenPath 是 golden.json 的位置。
const goldenPath = "../../testdata/golden.json"

// contractPath 是 contract.json 的位置。
const contractPath = "../../testdata/contract.json"

// legacy.db 中测试会直接引用的记录 id。
const (
	adminID              = "cmx69azdm0000y3e9fqr4u4tb"
	aliceID              = "cmx69azmz0000y3doo6zrze4b"
	bobID                = "cmx69azp00001y3dozzer7kmj"
	carolID              = "cmx69azqv0002y3doqzkqq2rw"
	githubPlatformID     = "cmx69azdq0002y3e9o9acz906"
	googlePlatformID     = "cmx69azdq0001y3e9urr2zcib"
	bitbucketPlatformID  = "cmx69b0ax0003y3ec78mbw1za"
	adminOctocatID       = "cmx69b0gg0008y3ecq44de3dc"
	adminGoogleID        = "cmx69b0gq0009y3ecuvlw43m8"
	adminAWSID           = "cmx69b0h2000ay3ecupvgfusy"
	aliceSlackBindingID  = "cmx69b0l6000my3ec8hnwrgn7"
	bobUndecryptableID   = "cmx69b14a0000y3ee689405u1"
	unknownID            = "cunknown000000000000000000"
	legacyPlatformCount  = 12
	legacyAdminBindCount = 12
)

// golden 是 golden.json 中测试用到的部分。
type golden struct {
	Config struct {
		EncryptionKey    string `json:"encryptionKey"`
		JWTSecret        string `json:"jwtSecret"`
		JWTRefreshSecret string `json:"jwtRefreshSecret"`
	} `json:"config"`
	Tokens []struct {
		Label string `json:"label"`
		Token string `json:"token"`
	} `json:"tokens"`
	LegacyUsers []struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Password string `json:"password"`
		IsActive bool   `json:"isActive"`
	} `json:"legacyUsers"`
	LegacyBindings []struct {
		ID          string `json:"id"`
		UserID      string `json:"userId"`
		AccountName string `json:"accountName"`
		Secret      string `json:"secret"`
		Decryptable bool   `json:"decryptable"`
		Codes       []struct {
			TimeMs int64  `json:"timeMs"`
			Code   string `json:"code"`
		} `json:"codes"`
	} `json:"legacyBindings"`
}

// loadGolden 读取并解析 golden.json。
func loadGolden(t *testing.T) golden {
	t.Helper()
	raw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("parse golden: %v", err)
	}
	return g
}

// token 返回 golden.json 中指定标签的令牌。
func (g golden) token(t *testing.T, label string) string {
	t.Helper()
	for _, tok := range g.Tokens {
		if tok.Label == label {
			return tok.Token
		}
	}
	t.Fatalf("golden token %q not found", label)
	return ""
}

// fakeClock 是测试用的可控时钟，step 非零时每次读取后自动前进 step。
type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	step  time.Duration
	reads int
}

// Now 返回当前假时刻。
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now
	c.now = c.now.Add(c.step)
	c.reads++
	return now
}

// Set 把假时刻设为 t。
func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// Advance 把假时刻前进 d。
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// SetStep 设置每次读取后自动前进的步长。
func (c *fakeClock) SetStep(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.step = d
}

// Reads 返回时钟被读取的次数。
func (c *fakeClock) Reads() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

// syncBuffer 是可并发写入的日志缓冲区。
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write 实现 io.Writer。
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String 返回已写入的全部内容。
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// testHashPassword 以 bcrypt 最低 cost 计算 `$2b$` 格式的密码哈希，供不检查 cost 的测试快速建库与改密。
func testHashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		return "", err
	}
	hash[2] = 'b'
	return string(hash), nil
}

// testDummyPasswordHash 是测试环境默认注入的低 cost dummy 哈希，进程内只生成一次。
var testDummyPasswordHash = sync.OnceValues(func() (string, error) {
	return testHashPassword("test-dummy-password-never-submitted")
})

// envOptions 是 newEnv 的可选项。
type envOptions struct {
	fresh          bool
	frontendURL    string
	accessLifetime int64
	web            http.Handler
	start          time.Time
	equalSecrets   bool
	configure      func(*Deps)
}

// testEnv 是一个处理器测试环境：数据库副本、假时钟、令牌、日志与处理器。
type testEnv struct {
	t       *testing.T
	golden  golden
	path    string
	db      *store.DB
	raw     *sql.DB
	clock   *fakeClock
	tokens  *auth.Tokens
	box     *secretbox.Box
	logs    *syncBuffer
	deps    Deps
	server  *server
	handler http.Handler
}

// newEnv 在 legacy.db 副本（或 fresh 时在新库）上构造测试环境，三处时钟共用同一个假时钟。
func newEnv(t *testing.T, opts envOptions) *testEnv {
	t.Helper()
	g := loadGolden(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	if !opts.fresh {
		copyFile(t, legacyDBPath, path)
	}
	start := opts.start
	if start.IsZero() {
		start = time.Date(2026, 12, 2, 15, 4, 22, 39_000_000, time.UTC)
	}
	clock := &fakeClock{now: start}
	db, err := store.Open(context.Background(), path, store.Options{Now: clock.Now})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Prepare(context.Background(), store.PrepareOptions{HashPassword: testHashPassword}); err != nil {
		t.Fatalf("prepare store: %v", err)
	}
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open raw connection: %v", err)
	}
	raw.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = raw.Close() })
	lifetime := opts.accessLifetime
	if lifetime == 0 {
		lifetime = 1800
	}
	refreshSecret := g.Config.JWTRefreshSecret
	if opts.equalSecrets {
		refreshSecret = g.Config.JWTSecret
	}
	tokens := auth.NewTokens(auth.TokenConfig{
		AccessSecret:          g.Config.JWTSecret,
		RefreshSecret:         refreshSecret,
		AccessLifetimeSeconds: lifetime,
		Now:                   clock.Now,
	})
	box, err := secretbox.New([]byte(g.Config.EncryptionKey))
	if err != nil {
		t.Fatalf("secretbox: %v", err)
	}
	catalog, err := i18n.Load()
	if err != nil {
		t.Fatalf("i18n: %v", err)
	}
	dummy, err := testDummyPasswordHash()
	if err != nil {
		t.Fatalf("dummy password hash: %v", err)
	}
	logs := &syncBuffer{}
	deps := Deps{
		Store:             db,
		Tokens:            tokens,
		Box:               box,
		Catalog:           catalog,
		FrontendURL:       opts.frontendURL,
		Now:               clock.Now,
		Logger:            slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Web:               opts.web,
		HashPassword:      testHashPassword,
		PasswordCost:      bcrypt.MinCost,
		DummyPasswordHash: dummy,
	}
	if opts.configure != nil {
		opts.configure(&deps)
	}
	srv := newServer(deps)
	srv.register()
	return &testEnv{
		t: t, golden: g, path: path, db: db, raw: raw, clock: clock, tokens: tokens, box: box,
		logs: logs, deps: deps, server: srv, handler: srv.handler(deps.Web),
	}
}

// copyFile 把 src 复制到 dst。
func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatalf("open %s: %v", src, err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		t.Fatalf("create %s: %v", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatalf("copy %s: %v", src, err)
	}
	if err := out.Close(); err != nil {
		t.Fatalf("close %s: %v", dst, err)
	}
}

// rawBody 是按原样发送的请求体及其 Content-Type。
type rawBody struct {
	contentType string
	data        string
}

// response 是一次请求的结果。
type response struct {
	status int
	header http.Header
	body   []byte
}

// json 把响应体解析为通用 JSON 值。
func (r *response) json(t *testing.T) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("response body is not JSON: %v: %q", err, r.body)
	}
	return v
}

// object 把响应体解析为 JSON 对象。
func (r *response) object(t *testing.T) map[string]any {
	t.Helper()
	m, ok := r.json(t).(map[string]any)
	if !ok {
		t.Fatalf("response body is not an object: %s", r.body)
	}
	return m
}

// do 直接调用处理器发送请求；body 为 nil 时不带请求体，为 rawBody 时原样发送，否则按 JSON 发送。
func (e *testEnv) do(method, target string, body any, headers ...string) *response {
	e.t.Helper()
	return serve(e.t, e.handler, method, target, body, headers...)
}

// serve 用 httptest 调用 h 并收集响应。
func serve(t *testing.T, h http.Handler, method, target string, body any, headers ...string) *response {
	t.Helper()
	var reader io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case rawBody:
		reader = strings.NewReader(b.data)
		contentType = b.contentType
	default:
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(data)
		contentType = "application/json"
	}
	req := httptest.NewRequest(method, target, reader)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return &response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

// bearer 返回携带访问令牌的 Authorization 头参数。
func bearer(token string) []string {
	return []string{"Authorization", "Bearer " + token}
}

// access 按库中当前的会话版本直接签发某用户的访问令牌，用户不存在时版本取 0。
func (e *testEnv) access(userID, username string) string {
	e.t.Helper()
	tok, err := e.tokens.IssueAccess(userID, username, e.tokenVersionOrZero(userID))
	if err != nil {
		e.t.Fatalf("issue access token: %v", err)
	}
	return tok
}

// refresh 按库中当前的会话版本直接签发某用户的刷新令牌，不写入库，用户不存在时版本取 0。
func (e *testEnv) refresh(userID, username string) string {
	e.t.Helper()
	tok, err := e.tokens.IssueRefresh(userID, username, e.tokenVersionOrZero(userID))
	if err != nil {
		e.t.Fatalf("issue refresh token: %v", err)
	}
	return tok
}

// tokenVersion 读取库中某用户的 tokenVersion。
func (e *testEnv) tokenVersion(userID string) int64 {
	e.t.Helper()
	var v int64
	if err := e.raw.QueryRow(`SELECT "tokenVersion" FROM "users" WHERE "id" = ?`, userID).Scan(&v); err != nil {
		e.t.Fatalf("read token version: %v", err)
	}
	return v
}

// tokenVersionOrZero 读取库中某用户的 tokenVersion，用户不存在时返回 0。
func (e *testEnv) tokenVersionOrZero(userID string) int64 {
	e.t.Helper()
	if e.count(`SELECT count(*) FROM "users" WHERE "id" = ?`, userID) == 0 {
		return 0
	}
	return e.tokenVersion(userID)
}

// passwordHash 读取库中某用户的密码哈希。
func (e *testEnv) passwordHash(userID string) string {
	e.t.Helper()
	var h string
	if err := e.raw.QueryRow(`SELECT "password" FROM "users" WHERE "id" = ?`, userID).Scan(&h); err != nil {
		e.t.Fatalf("read password hash: %v", err)
	}
	return h
}

// wantRefreshRejected 断言刷新端点以无效令牌的 401 拒绝 token。
func (e *testEnv) wantRefreshRejected(token string) {
	e.t.Helper()
	resp := e.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": token})
	wantStatus(e.t, resp, http.StatusUnauthorized)
	if string(resp.body) != `{"message":"Invalid token","error":"Unauthorized","statusCode":401}` {
		e.t.Fatalf("refresh rejection body = %s", resp.body)
	}
}

// login 通过 API 登录并返回令牌对。
func (e *testEnv) login(username, password string) (string, string) {
	e.t.Helper()
	resp := e.do("POST", "/api/auth/login", map[string]any{"username": username, "password": password})
	wantStatus(e.t, resp, http.StatusOK)
	m := resp.object(e.t)
	return m["accessToken"].(string), m["refreshToken"].(string)
}

// storedRefreshToken 读取库中某用户的 refreshToken，为 NULL 时返回 nil。
func (e *testEnv) storedRefreshToken(userID string) *string {
	e.t.Helper()
	var v sql.NullString
	if err := e.raw.QueryRow(`SELECT "refreshToken" FROM "users" WHERE "id" = ?`, userID).Scan(&v); err != nil {
		e.t.Fatalf("read refresh token: %v", err)
	}
	if !v.Valid {
		return nil
	}
	return &v.String
}

// storeRefreshToken 以哈希形式把 token 写成某用户存储的 refreshToken，模拟该用户当前持有它。
func (e *testEnv) storeRefreshToken(userID, token string) {
	e.t.Helper()
	e.exec(`UPDATE "users" SET "refreshToken" = ? WHERE "id" = ?`, store.HashRefreshToken(token), userID)
}

// wantStoredRefreshToken 断言某用户存储的 refreshToken 是 token 的哈希。
func (e *testEnv) wantStoredRefreshToken(userID, token string) {
	e.t.Helper()
	if stored := e.storedRefreshToken(userID); stored == nil || *stored != store.HashRefreshToken(token) {
		e.t.Fatalf("stored refresh token of %s = %v, want the hash of the issued token", userID, stored)
	}
}

// exec 在测试连接上执行一条 SQL。
func (e *testEnv) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.raw.Exec(query, args...); err != nil {
		e.t.Fatalf("exec %q: %v", query, err)
	}
}

// count 返回一条 count 查询的结果。
func (e *testEnv) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.raw.QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatalf("count %q: %v", query, err)
	}
	return n
}

// snapshot 返回某表全部行的文本快照，用于断言请求没有改动数据。
func (e *testEnv) snapshot(table string) string {
	e.t.Helper()
	rows, err := e.raw.Query(`SELECT * FROM "` + table + `" ORDER BY rowid`)
	if err != nil {
		e.t.Fatalf("snapshot %s: %v", table, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		e.t.Fatalf("snapshot %s: %v", table, err)
	}
	var sb strings.Builder
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			e.t.Fatalf("snapshot %s: %v", table, err)
		}
		for _, v := range vals {
			sb.WriteString(strings.ReplaceAll(strings.TrimSpace(fmtAny(v)), "\n", " "))
			sb.WriteByte('|')
		}
		sb.WriteByte('\n')
	}
	if err := rows.Err(); err != nil {
		e.t.Fatalf("snapshot %s: %v", table, err)
	}
	return sb.String()
}

// snapshotAll 返回三张业务表的快照。
func (e *testEnv) snapshotAll() string {
	e.t.Helper()
	return e.snapshot("users") + e.snapshot("platforms") + e.snapshot("user_platforms")
}

// fmtAny 把扫描出的列值格式化为文本。
func fmtAny(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(x)
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// wantStatus 断言响应状态码。
func wantStatus(t *testing.T, r *response, status int) {
	t.Helper()
	if r.status != status {
		t.Fatalf("status = %d, want %d; body %s", r.status, status, r.body)
	}
}

// wantBody 断言响应体与期望的 JSON 文本语义相同。
func wantBody(t *testing.T, r *response, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad expected JSON %q: %v", want, err)
	}
	if got := r.json(t); !reflect.DeepEqual(got, w) {
		t.Fatalf("body = %s, want %s", r.body, want)
	}
}

// wantError 断言响应是给定状态码与消息的业务错误。
func wantError(t *testing.T, r *response, status int, message string) {
	t.Helper()
	wantStatus(t, r, status)
	want, _ := encodeJSON(errorBody{Message: message, Error: http.StatusText(status), StatusCode: status})
	if string(r.body) != string(want) {
		t.Fatalf("body = %s, want %s", r.body, want)
	}
}

// wantValidation 断言响应是给定消息列表的 400 校验错误。
func wantValidation(t *testing.T, r *response, messages ...string) {
	t.Helper()
	wantStatus(t, r, http.StatusBadRequest)
	want, _ := encodeJSON(errorBody{Message: messages, Error: "Bad Request", StatusCode: http.StatusBadRequest})
	if string(r.body) != string(want) {
		t.Fatalf("body = %s, want %s", r.body, want)
	}
}

// wantGuard401 断言响应是 bearer 鉴权失败的 401。
func wantGuard401(t *testing.T, r *response) {
	t.Helper()
	wantStatus(t, r, http.StatusUnauthorized)
	if string(r.body) != `{"message":"Unauthorized","statusCode":401}` {
		t.Fatalf("body = %s, want guard 401 body", r.body)
	}
}

// tokenClaims 解码 JWT 的 payload（不校验签名）。
func tokenClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("not a JWT: %q", token)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(payload, &m); err != nil {
		t.Fatalf("parse payload: %v", err)
	}
	return m
}
