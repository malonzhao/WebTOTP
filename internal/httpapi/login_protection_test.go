package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/config"
)

// defaultRemoteAddr 是 httptest 请求默认的对端地址对应的客户端地址。
const defaultRemoteAddr = "192.0.2.1"

// tooManyAttemptsMessage 是英文的登录限流消息。
const tooManyAttemptsMessage = "Too many login attempts, please try again later"

// invalidCredentialsBody 是英文的登录凭据无效响应体。
const invalidCredentialsBody = `{"message":"Invalid username or password","error":"Unauthorized","statusCode":401}`

// loginFrom 以给定对端地址发送一次登录请求，headers 为成对的头名与值。
func (e *testEnv) loginFrom(remoteAddr, username, password string, headers ...string) *response {
	e.t.Helper()
	data, err := json.Marshal(map[string]any{"username": username, "password": password})
	if err != nil {
		e.t.Fatalf("marshal login body: %v", err)
	}
	req := httptest.NewRequest("POST", "/api/auth/login", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return &response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

// useFastPasswordHashes 把 legacy.db 中每个用户的密码哈希换成同一密码的低 cost 哈希，供不关心 cost 的测试提速。
func (e *testEnv) useFastPasswordHashes() {
	e.t.Helper()
	for _, u := range e.golden.LegacyUsers {
		h, err := testHashPassword(u.Password)
		if err != nil {
			e.t.Fatalf("hash password of %s: %v", u.Username, err)
		}
		e.exec(`UPDATE "users" SET "password" = ? WHERE "id" = ?`, h, u.ID)
	}
}

// wantThrottled 断言响应是带 Retry-After 的 429 且不含令牌，返回 Retry-After 的秒数。
func wantThrottled(t *testing.T, r *response) string {
	t.Helper()
	wantError(t, r, http.StatusTooManyRequests, tooManyAttemptsMessage)
	retry := r.header.Get("Retry-After")
	if retry == "" {
		t.Fatal("429 response has no Retry-After header")
	}
	if bytes.Contains(r.body, []byte("Token")) {
		t.Fatalf("429 response carries a token: %s", r.body)
	}
	return retry
}

// countingVerifier 统计密码比较次数并记录每次比较的哈希，可并发使用。
type countingVerifier struct {
	mu     sync.Mutex
	hashes []string
	verify func(hash, password string) bool
}

// Verify 记录本次比较的哈希后交给底层实现。
func (c *countingVerifier) Verify(hash, password string) bool {
	c.mu.Lock()
	c.hashes = append(c.hashes, hash)
	c.mu.Unlock()
	return c.verify(hash, password)
}

// take 返回并清空已记录的哈希。
func (c *countingVerifier) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.hashes
	c.hashes = nil
	return out
}

// capturedRecord 是捕获的一条日志记录及其属性。
type capturedRecord struct {
	level   slog.Level
	message string
	attrs   map[string]string
}

// captureHandler 是记录全部日志并同时写出 JSON 文本的 slog.Handler。
type captureHandler struct {
	mu      *sync.Mutex
	records *[]capturedRecord
	text    *bytes.Buffer
	json    slog.Handler
	attrs   []slog.Attr
}

// newCaptureHandler 返回一个空的捕获 handler。
func newCaptureHandler() *captureHandler {
	text := &bytes.Buffer{}
	return &captureHandler{
		mu:      &sync.Mutex{},
		records: &[]capturedRecord{},
		text:    text,
		json:    slog.NewJSONHandler(text, &slog.HandlerOptions{Level: slog.LevelDebug}),
	}
}

// Enabled 实现 slog.Handler。
func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }

// Handle 实现 slog.Handler。
func (h *captureHandler) Handle(ctx context.Context, r slog.Record) error {
	rec := capturedRecord{level: r.Level, message: r.Message, attrs: map[string]string{}}
	for _, a := range h.attrs {
		rec.attrs[a.Key] = a.Value.String()
	}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.String()
		return true
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.records = append(*h.records, rec)
	return h.json.Handle(ctx, r)
}

// WithAttrs 实现 slog.Handler。
func (h *captureHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	c.json = h.json.WithAttrs(attrs)
	return &c
}

// WithGroup 实现 slog.Handler。
func (h *captureHandler) WithGroup(name string) slog.Handler {
	c := *h
	c.json = h.json.WithGroup(name)
	return &c
}

// loginFailures 返回捕获到的全部 login failed 警告记录。
func (h *captureHandler) loginFailures() []capturedRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []capturedRecord
	for _, r := range *h.records {
		if r.message == "login failed" {
			out = append(out, r)
		}
	}
	return out
}

// output 返回已写出的全部 JSON 日志文本。
func (h *captureHandler) output() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.text.String()
}

// mustProxies 解析 TRUSTED_PROXIES 形式的列表。
func mustProxies(t *testing.T, raw string) []netip.Prefix {
	t.Helper()
	prefixes, err := config.ParseTrustedProxies(raw)
	if err != nil {
		t.Fatalf("parse trusted proxies %q: %v", raw, err)
	}
	return prefixes
}

// clientAddrOf 以给定可信代理、对端地址与 X-Forwarded-For 头值计算客户端地址。
func clientAddrOf(t *testing.T, proxies, remoteAddr string, forwarded ...string) string {
	t.Helper()
	s := newServer(Deps{TrustedProxies: mustProxies(t, proxies)})
	req := httptest.NewRequest("POST", "/api/auth/login", nil)
	req.RemoteAddr = remoteAddr
	for _, v := range forwarded {
		req.Header.Add("X-Forwarded-For", v)
	}
	return s.clientAddr(req)
}

// TestServerRuntime_NoTrustedProxiesConfigured 对应场景 “No trusted proxies configured”：未配置可信代理时忽略 X-Forwarded-For。
func TestServerRuntime_NoTrustedProxiesConfigured(t *testing.T) {
	if got := clientAddrOf(t, "", "203.0.113.5:40000", "198.51.100.7"); got != "203.0.113.5" {
		t.Fatalf("client address = %q, want 203.0.113.5", got)
	}
	if got := clientAddrOf(t, "", "[::ffff:203.0.113.5]:40000"); got != "203.0.113.5" {
		t.Fatalf("IPv4-mapped peer = %q, want 203.0.113.5", got)
	}
	if got := clientAddrOf(t, "", "[2001:db8::1]:40000", "198.51.100.7"); got != "2001:db8::1" {
		t.Fatalf("IPv6 peer = %q, want 2001:db8::1", got)
	}
}

// TestServerRuntime_RequestThroughTrustedProxy 对应场景 “Request through a trusted proxy”，并覆盖多个头值与整条链都可信的情形。
func TestServerRuntime_RequestThroughTrustedProxy(t *testing.T) {
	cases := []struct {
		name      string
		remote    string
		forwarded []string
		want      string
	}{
		{"spec example", "172.18.0.2:5000", []string{"198.51.100.7, 172.18.0.3"}, "198.51.100.7"},
		{"split across headers", "172.18.0.2:5000", []string{"198.51.100.7", "172.18.0.3"}, "198.51.100.7"},
		{"right-most untrusted wins", "172.18.0.2:5000", []string{"203.0.113.9, 198.51.100.7, 172.18.0.3"}, "198.51.100.7"},
		{"IPv4-mapped peer", "[::ffff:172.18.0.2]:5000", []string{"198.51.100.7"}, "198.51.100.7"},
		{"IPv4-mapped entry", "172.18.0.2:5000", []string{"::ffff:198.51.100.7"}, "198.51.100.7"},
		{"whole chain trusted", "172.18.0.2:5000", []string{"172.20.0.4, 172.18.0.3"}, "172.20.0.4"},
		{"no header", "172.18.0.2:5000", nil, "172.18.0.2"},
	}
	for _, tc := range cases {
		if got := clientAddrOf(t, "172.16.0.0/12", tc.remote, tc.forwarded...); got != tc.want {
			t.Errorf("%s: client address = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestClientAddrUntrustedPeerForgedHeader 确认不可信对端伪造的 X-Forwarded-For 被忽略。
func TestClientAddrUntrustedPeerForgedHeader(t *testing.T) {
	for _, forwarded := range []string{"198.51.100.7", "172.18.0.3", "198.51.100.7, 172.18.0.3"} {
		if got := clientAddrOf(t, "172.16.0.0/12", "203.0.113.5:40000", forwarded); got != "203.0.113.5" {
			t.Errorf("forged %q: client address = %q, want 203.0.113.5", forwarded, got)
		}
	}
}

// TestClientAddrUnparsableEntry 确认遇到无法解析的条目时停止遍历并取最后一个可信跳。
func TestClientAddrUnparsableEntry(t *testing.T) {
	cases := []struct {
		forwarded string
		want      string
	}{
		{"198.51.100.7, garbage, 172.18.0.3", "172.18.0.3"},
		{"198.51.100.7, 172.18.0.3, garbage", "172.18.0.2"},
		{"198.51.100.7:4000", "172.18.0.2"},
		{"198.51.100.7, ", "172.18.0.2"},
		{"unknown", "172.18.0.2"},
	}
	for _, tc := range cases {
		if got := clientAddrOf(t, "172.16.0.0/12", "172.18.0.2:5000", tc.forwarded); got != tc.want {
			t.Errorf("%q: client address = %q, want %q", tc.forwarded, got, tc.want)
		}
	}
}

// TestUserAuth_RepeatedWrongPasswordsForOneUsername 对应场景 “Repeated wrong passwords for one username”。
func TestUserAuth_RepeatedWrongPasswordsForOneUsername(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.useFastPasswordHashes()
	for i := range 5 {
		wantError(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": fmt.Sprintf("wrong-%d", i)}),
			http.StatusUnauthorized, "Invalid username or password")
	}
	before := env.snapshotAll()
	env.clock.Advance(10 * time.Second)
	resp := env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"})
	if retry := wantThrottled(t, resp); retry != "20" {
		t.Fatalf("Retry-After = %q, want 20", retry)
	}
	if after := env.snapshotAll(); after != before {
		t.Fatal("a throttled login changed stored data")
	}
	env.clock.Advance(19*time.Second + 500*time.Millisecond)
	resp = env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"}, "Accept-Language", "zh-CN")
	wantError(t, resp, http.StatusTooManyRequests, "登录尝试次数过多，请稍后再试")
	if retry := resp.header.Get("Retry-After"); retry != "1" {
		t.Fatalf("Retry-After = %q, want 1 (rounded up)", retry)
	}
	resp = env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"}, "Accept-Language", "zh-TW")
	wantError(t, resp, http.StatusTooManyRequests, "登入嘗試次數過多，請稍後再試")
}

// TestUserAuth_BackoffEnds 对应场景 “Backoff ends”：退避期过后正确密码登录成功，且用户名的失败计数清零。
func TestUserAuth_BackoffEnds(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.useFastPasswordHashes()
	for range 5 {
		wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}), http.StatusUnauthorized)
	}
	wantThrottled(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"}))
	env.clock.Advance(30 * time.Second)
	env.login("admin", "admin123")
	env.server.limiter.mu.Lock()
	_, userKept := env.server.limiter.usernames.get(usernameKey("admin"))
	_, addrKept := env.server.limiter.addresses.get(defaultRemoteAddr)
	env.server.limiter.mu.Unlock()
	if userKept || addrKept {
		t.Fatalf("successful login kept limiter records: username %v, address %v", userKept, addrKept)
	}
	for range 4 {
		wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}), http.StatusUnauthorized)
	}
	env.login("admin", "admin123")
}

// TestUserAuth_ManyUsernamesFromOneAddress 对应场景 “Many usernames from one address”，客户端地址按可信代理规则取自 X-Forwarded-For。
func TestUserAuth_ManyUsernamesFromOneAddress(t *testing.T) {
	env := newEnv(t, envOptions{configure: func(d *Deps) { d.TrustedProxies = mustProxies(t, "172.16.0.0/12") }})
	env.useFastPasswordHashes()
	const proxy = "172.18.0.2:5000"
	attacker := []string{"X-Forwarded-For", "198.51.100.7"}
	for i := range 10 {
		env.clock.Advance(time.Minute)
		wantStatus(t, env.loginFrom(proxy, fmt.Sprintf("user-%d", i), "guess", attacker...), http.StatusUnauthorized)
	}
	wantThrottled(t, env.loginFrom(proxy, "bob", "short1", attacker...))
	wantThrottled(t, env.loginFrom("198.51.100.7:1234", "admin", "admin123"))
	wantStatus(t, env.loginFrom(proxy, "admin", "admin123", "X-Forwarded-For", "203.0.113.5"), http.StatusOK)
	wantStatus(t, env.loginFrom("203.0.113.6:1234", "alice", "alice-pass-1"), http.StatusOK)
}

// TestAddressFailuresSlideOutOfWindow 确认地址维度只统计最近 15 分钟内的失败。
func TestAddressFailuresSlideOutOfWindow(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.useFastPasswordHashes()
	for i := range 9 {
		wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": fmt.Sprintf("user-%d", i), "password": "x"}), http.StatusUnauthorized)
	}
	env.clock.Advance(15 * time.Minute)
	wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "user-9", "password": "x"}), http.StatusUnauthorized)
	env.login("admin", "admin123")
}

// TestThrottledAttemptsDoNotExtendLock 确认被限流的尝试既不做密码比较也不延长锁定。
func TestThrottledAttemptsDoNotExtendLock(t *testing.T) {
	verifier := &countingVerifier{verify: auth.VerifyPassword}
	env := newEnv(t, envOptions{configure: func(d *Deps) { d.VerifyPassword = verifier.Verify }})
	env.useFastPasswordHashes()
	for range 5 {
		wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}), http.StatusUnauthorized)
	}
	verifier.take()
	for i := range 29 {
		env.clock.Advance(time.Second)
		resp := env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"})
		if retry := wantThrottled(t, resp); retry != fmt.Sprint(29-i) {
			t.Fatalf("attempt %d: Retry-After = %q, want %d", i, retry, 29-i)
		}
	}
	if n := len(verifier.take()); n != 0 {
		t.Fatalf("throttled attempts ran %d password comparisons", n)
	}
	env.clock.Advance(time.Second)
	wantBody(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}), invalidCredentialsBody)
	if retry := wantThrottled(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"})); retry != "60" {
		t.Fatalf("Retry-After after the sixth failure = %q, want 60", retry)
	}
}

// peekLock 在锁内返回地址或用户名距离解锁的最长剩余时间，不修改任何记录。
func peekLock(l *loginLimiter, address, username string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lockedFor(address, usernameKey(username), now)
}

// forceFailure 在锁内不经限流检查直接记一次失败，用于单独检查计数与淘汰。
func forceFailure(l *loginLimiter, address, username string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.countFailure(address, usernameKey(username), now)
}

// reset 清空限流器的全部记录。
func (l *loginLimiter) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.addresses.clear()
	l.usernames.clear()
}

// clear 删除映射中的全部键。
func (m *boundedMap[V]) clear() {
	m.order.Init()
	clear(m.items)
}

// len 返回映射当前的键数。
func (m *boundedMap[V]) len() int {
	return len(m.items)
}

// TestLoginBackoffGrowth 确认退避按 30 秒、60 秒、120 秒……翻倍并封顶 15 分钟，用户名与地址两个维度一致。
func TestLoginBackoffGrowth(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for i, w := range want {
		if got := loginBackoff(i); got != w {
			t.Errorf("loginBackoff(%d) = %v, want %v", i, got, w)
		}
	}
	if got := loginBackoff(1 << 20); got != maxLoginBackoff {
		t.Errorf("loginBackoff(huge) = %v, want %v", got, maxLoginBackoff)
	}

	l := newLoginLimiter(100)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range usernameFailureThreshold - 1 {
		if wait := l.reserve(fmt.Sprintf("10.0.0.%d", i), "admin", now); wait != 0 {
			t.Fatalf("attempt %d was refused for %v", i+1, wait)
		}
		if wait := peekLock(l, "", "admin", now); wait != 0 {
			t.Fatalf("username locked after %d failures", i+1)
		}
	}
	for i, w := range want {
		if wait := l.reserve(fmt.Sprintf("10.0.1.%d", i), "admin", now); wait != 0 {
			t.Fatalf("attempt %d was refused for %v", usernameFailureThreshold+i, wait)
		}
		if wait := peekLock(l, "", "admin", now); wait != w {
			t.Fatalf("username failure %d: lock = %v, want %v", usernameFailureThreshold+i, wait, w)
		}
		now = now.Add(w)
		if wait := peekLock(l, "", "admin", now); wait != 0 {
			t.Fatalf("username failure %d: still locked after %v", usernameFailureThreshold+i, w)
		}
	}

	l = newLoginLimiter(100)
	now = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range addressFailureThreshold - 1 {
		l.reserve("198.51.100.7", fmt.Sprintf("user-%d", i), now)
	}
	if wait := peekLock(l, "198.51.100.7", "", now); wait != 0 {
		t.Fatalf("address locked after %d failures", addressFailureThreshold-1)
	}
	for i, w := range want[:2] {
		if wait := l.reserve("198.51.100.7", fmt.Sprintf("other-%d", i), now); wait != 0 {
			t.Fatalf("address attempt %d was refused for %v", addressFailureThreshold+i, wait)
		}
		if wait := peekLock(l, "198.51.100.7", "", now); wait != w {
			t.Fatalf("address failure %d: lock = %v, want %v", addressFailureThreshold+i, wait, w)
		}
		now = now.Add(w)
	}
}

// TestLoginLimiterReserveCountsBeforeComparison 确认预占在放行的同时计数、达到阈值立刻锁定，被拒绝的预占不计数也不延长锁定，凭据通过后清除两个键。
func TestLoginLimiterReserveCountsBeforeComparison(t *testing.T) {
	l := newLoginLimiter(100)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range usernameFailureThreshold {
		if wait := l.reserve("198.51.100.7", "admin", now); wait != 0 {
			t.Fatalf("reservation %d refused for %v", i+1, wait)
		}
	}
	if wait := l.reserve("198.51.100.7", "admin", now); wait != baseLoginBackoff {
		t.Fatalf("reservation after the threshold = %v, want %v", wait, baseLoginBackoff)
	}
	for range 50 {
		l.reserve("198.51.100.7", "admin", now.Add(10*time.Second))
	}
	l.mu.Lock()
	user, _ := l.usernames.get(usernameKey("admin"))
	addr, _ := l.addresses.get("198.51.100.7")
	failures, addrFailures, lockedUntil := user.failures, len(addr.failures), user.lockedUntil
	l.mu.Unlock()
	if failures != usernameFailureThreshold || addrFailures != usernameFailureThreshold || !lockedUntil.Equal(now.Add(baseLoginBackoff)) {
		t.Fatalf("refused reservations changed the records: %d/%d failures, locked until %v", failures, addrFailures, lockedUntil)
	}
	l.recordSuccess("198.51.100.7", "admin")
	if wait := l.reserve("198.51.100.7", "admin", now); wait != 0 {
		t.Fatalf("reservation after success refused for %v", wait)
	}
}

// TestLoginLimiterEvictsOldestAtCapacity 确认两张表达到容量后淘汰最久未更新的键，且不会超过容量。
func TestLoginLimiterEvictsOldestAtCapacity(t *testing.T) {
	l := newLoginLimiter(3)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for range 5 {
		forceFailure(l, "a1", "u1", now)
	}
	forceFailure(l, "a2", "u2", now)
	forceFailure(l, "a3", "u3", now)
	if peekLock(l, "", "u1", now) == 0 {
		t.Fatal("u1 is not locked after five failures")
	}
	forceFailure(l, "a1", "u1", now)
	forceFailure(l, "a4", "u4", now)
	if n := l.usernames.len(); n != 3 {
		t.Fatalf("username table holds %d keys, want 3", n)
	}
	if n := l.addresses.len(); n != 3 {
		t.Fatalf("address table holds %d keys, want 3", n)
	}
	if _, ok := l.usernames.get(usernameKey("u2")); ok {
		t.Error("username u2 was kept, want it evicted as the oldest")
	}
	for _, key := range []string{"u1", "u3", "u4"} {
		if _, ok := l.usernames.get(usernameKey(key)); !ok {
			t.Errorf("username %s was evicted", key)
		}
	}
	if _, ok := l.addresses.get("a2"); ok {
		t.Error("address a2 was kept, want it evicted as the oldest")
	}
	if peekLock(l, "", "u1", now) == 0 {
		t.Fatal("recently updated u1 lost its lock")
	}
	for i := range 100 {
		l.reserve(fmt.Sprintf("b%d", i), fmt.Sprintf("v%d", i), now)
	}
	if l.usernames.len() != 3 || l.addresses.len() != 3 || l.usernames.order.Len() != 3 || l.addresses.order.Len() != 3 {
		t.Fatalf("tables grew beyond capacity: %d/%d keys", l.usernames.len(), l.addresses.len())
	}
	if newLoginLimiter(loginLimiterCapacity).usernames.capacity != 10_000 {
		t.Fatal("default limiter capacity is not 10,000")
	}
}

// TestLoginLimiterConcurrentUse 在 -race 下确认限流器可被并发调用。
func TestLoginLimiterConcurrentUse(t *testing.T) {
	l := newLoginLimiter(50)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				addr, user := fmt.Sprintf("10.0.%d.%d", g, i%7), fmt.Sprintf("user-%d", i%11)
				l.reserve(addr, user, now)
				if i%13 == 0 {
					l.recordSuccess(addr, user)
				}
			}
		})
	}
	wg.Wait()
	if l.usernames.len() > 50 || l.addresses.len() > 50 {
		t.Fatalf("tables exceed capacity: %d/%d", l.usernames.len(), l.addresses.len())
	}
}

// TestLoginLimiterUsernameKeyIsFixedSize 确认用户名表的键是定长摘要，与提交的用户名长度无关，且仍按完整用户名精确区分。
func TestLoginLimiterUsernameKeyIsFixedSize(t *testing.T) {
	l := newLoginLimiter(100)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	long := strings.Repeat("x", maxBodyBytes)
	sibling := long[:len(long)-1] + "y"
	for _, username := range []string{"", "a", "admin", long, sibling} {
		forceFailure(l, "198.51.100.7", username, now)
	}
	if n := l.usernames.len(); n != 5 {
		t.Fatalf("username table holds %d keys, want 5", n)
	}
	for key, el := range l.usernames.items {
		if len(key) != sha256.Size || el.Value.(*boundedEntry[usernameRecord]).key != key {
			t.Fatalf("username table key has %d bytes, want %d", len(key), sha256.Size)
		}
	}
	if _, ok := l.usernames.get(usernameKey(long)); !ok {
		t.Fatal("long username has no record under its digest")
	}
	if _, ok := l.usernames.get(long); ok {
		t.Fatal("long username is stored under its raw value")
	}
	if usernameKey(long) == usernameKey(sibling) {
		t.Fatal("two different long usernames share a key")
	}
}

// TestLoginLimiterLocksLongUsername 确认超长用户名连续失败 5 次后照常锁定，只差最后一个字节的用户名不受影响。
func TestLoginLimiterLocksLongUsername(t *testing.T) {
	l := newLoginLimiter(100)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	long := strings.Repeat("é", maxBodyBytes/4)
	sibling := long + "x"
	for i := range usernameFailureThreshold {
		if wait := l.reserve(fmt.Sprintf("10.0.0.%d", i), long, now); wait != 0 {
			t.Fatalf("reservation %d refused for %v", i+1, wait)
		}
	}
	if wait := l.reserve("10.0.1.1", long, now); wait != baseLoginBackoff {
		t.Fatalf("reservation after the threshold = %v, want %v", wait, baseLoginBackoff)
	}
	if wait := l.reserve("10.0.1.2", sibling, now); wait != 0 {
		t.Fatalf("a different long username was refused for %v", wait)
	}
	l.recordSuccess("10.0.1.3", long)
	if wait := l.reserve("10.0.1.4", long, now); wait != 0 {
		t.Fatalf("reservation after success refused for %v", wait)
	}
}

// TestLongUsernameLoginIsThrottled 确认经由登录接口提交的超长用户名在 5 次失败后对任何地址都返回 429。
func TestLongUsernameLoginIsThrottled(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.useFastPasswordHashes()
	long := strings.Repeat("u", 50_000)
	for i := range usernameFailureThreshold {
		wantBody(t, env.loginFrom(fmt.Sprintf("203.0.113.%d:4000", i+1), long, "wrong"), invalidCredentialsBody)
	}
	wantThrottled(t, env.loginFrom("198.51.100.9:4000", long, "wrong"))
	wantStatus(t, env.loginFrom("198.51.100.9:4000", "admin", "admin123"), http.StatusOK)
}

// TestTruncateUsername 确认超过 128 字节的用户名在 UTF-8 字符边界截断，未超过时原样返回。
func TestTruncateUsername(t *testing.T) {
	a := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct {
		name      string
		in        string
		want      string
		truncated bool
	}{
		{"empty", "", "", false},
		{"exactly 128 bytes", a(128), a(128), false},
		{"128 bytes ending in a two-byte rune", a(126) + "é", a(126) + "é", false},
		{"129 ASCII bytes", a(129), a(128), true},
		{"two-byte rune across the limit", a(127) + "é", a(127), true},
		{"two-byte rune ending at the limit", a(126) + "é" + "x", a(126) + "é", true},
		{"three-byte rune across the limit", a(126) + "€" + "b", a(126), true},
		{"four-byte rune across the limit", a(125) + "😀", a(125), true},
		{"multibyte only", strings.Repeat("中", 100), strings.Repeat("中", 42), true},
		{"very long", a(maxBodyBytes), a(128), true},
	}
	for _, tc := range cases {
		got, truncated := truncateUsername(tc.in)
		if got != tc.want || truncated != tc.truncated {
			t.Errorf("%s: truncateUsername = %q (%d bytes), %v; want %q (%d bytes), %v", tc.name, got, len(got), truncated, tc.want, len(tc.want), tc.truncated)
		}
		if !utf8.ValidString(got) || len(got) > maxLoggedUsernameBytes {
			t.Errorf("%s: result %q is not valid UTF-8 within %d bytes", tc.name, got, maxLoggedUsernameBytes)
		}
	}
}

// TestFailedLoginLogTruncatesLongUsername 确认失败与被限流登录的日志只记用户名的前 128 字节并标注 username_truncated，未截断的记录不带该属性。
func TestFailedLoginLogTruncatesLongUsername(t *testing.T) {
	capture := newCaptureHandler()
	env := newEnv(t, envOptions{configure: func(d *Deps) { d.Logger = slog.New(capture) }})
	env.useFastPasswordHashes()
	long := strings.Repeat("a", 127) + "é" + strings.Repeat("z", 40_000)
	for range usernameFailureThreshold {
		wantStatus(t, env.loginFrom("203.0.113.5:4000", long, "wrong"), http.StatusUnauthorized)
	}
	wantThrottled(t, env.loginFrom("203.0.113.5:4000", long, "wrong"))
	wantStatus(t, env.loginFrom("203.0.113.6:4000", "ghost", "wrong"), http.StatusUnauthorized)
	records := capture.loginFailures()
	if len(records) != usernameFailureThreshold+2 {
		t.Fatalf("%d login failure records, want %d", len(records), usernameFailureThreshold+2)
	}
	for i, r := range records[:usernameFailureThreshold+1] {
		reason := loginReasonUnknownUser
		if i == usernameFailureThreshold {
			reason = loginReasonThrottled
		}
		want := map[string]string{"username": strings.Repeat("a", 127), "username_truncated": "true", "client_ip": "203.0.113.5", "reason": reason}
		if !reflect.DeepEqual(r.attrs, want) {
			t.Errorf("record %d = %v, want %v", i, r.attrs, want)
		}
	}
	want := map[string]string{"username": "ghost", "client_ip": "203.0.113.6", "reason": loginReasonUnknownUser}
	if last := records[len(records)-1]; !reflect.DeepEqual(last.attrs, want) {
		t.Errorf("short username record = %v, want %v", last.attrs, want)
	}
	out := capture.output()
	if strings.Contains(out, strings.Repeat("a", 127)+"é") || strings.Contains(out, "zz") {
		t.Fatal("log output contains the username beyond 128 bytes")
	}
	if !strings.Contains(out, `"username_truncated":true`) {
		t.Fatalf("JSON log output lacks a boolean username_truncated attribute: %s", out)
	}
}

// gatedVerifier 是在 gate 关闭前阻塞每次比较的 verifier，用于让并发请求同时停在密码比较处。
type gatedVerifier struct {
	mu    sync.Mutex
	calls int
	gate  chan struct{}
}

// Verify 记一次比较并阻塞到 gate 关闭，之后总是返回不匹配。
func (g *gatedVerifier) Verify(string, string) bool {
	g.mu.Lock()
	g.calls++
	g.mu.Unlock()
	<-g.gate
	return false
}

// count 返回已开始的比较次数。
func (g *gatedVerifier) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

// TestConcurrentWrongPasswordsAreCappedByReservation 确认并发的错误密码请求在任何比较结束前就被预占计数：同一用户名最多比较 5 次、同一地址最多比较 10 次，其余请求返回 429。
func TestConcurrentWrongPasswordsAreCappedByReservation(t *testing.T) {
	const n = 40
	cases := []struct {
		name     string
		username func(i int) string
		limit    int
	}{
		{"one username", func(int) string { return "admin" }, usernameFailureThreshold},
		{"many usernames from one address", func(i int) string { return fmt.Sprintf("user-%d", i) }, addressFailureThreshold},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			verifier := &gatedVerifier{gate: make(chan struct{})}
			env := newEnv(t, envOptions{configure: func(d *Deps) { d.VerifyPassword = verifier.Verify }})
			statuses := make(chan int, n)
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() {
					statuses <- env.loginFrom("198.51.100.7:4000", tc.username(i), "wrong-guess").status
				})
			}
			deadline := time.Now().Add(30 * time.Second)
			for verifier.count()+len(statuses) < n && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			blocked := verifier.count()
			close(verifier.gate)
			wg.Wait()
			close(statuses)
			counts := map[int]int{}
			for status := range statuses {
				counts[status]++
			}
			if blocked != tc.limit || verifier.count() != tc.limit {
				t.Fatalf("%d comparisons started before any finished and %d in total, want %d", blocked, verifier.count(), tc.limit)
			}
			if counts[http.StatusUnauthorized] != tc.limit || counts[http.StatusTooManyRequests] != n-tc.limit {
				t.Fatalf("statuses = %v, want %d x 401 and %d x 429", counts, tc.limit, n-tc.limit)
			}
		})
	}
}

// TestBadRequestLoginsAreNotCounted 确认请求体校验失败的 400 不计入失败次数。
func TestBadRequestLoginsAreNotCounted(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.useFastPasswordHashes()
	for range 20 {
		wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin"}), http.StatusBadRequest)
	}
	env.login("admin", "admin123")
}

// TestLoginComparesPasswordExactlyOnce 确认通过校验且未被限流的每个登录恰好做一次密码比较，未知与停用用户比较 dummy 哈希。
func TestLoginComparesPasswordExactlyOnce(t *testing.T) {
	verifier := &countingVerifier{verify: auth.VerifyPassword}
	env := newEnv(t, envOptions{configure: func(d *Deps) { d.VerifyPassword = verifier.Verify }})
	env.useFastPasswordHashes()
	dummy := env.deps.DummyPasswordHash
	adminHash, carolHash := env.passwordHash(adminID), env.passwordHash(carolID)
	cases := []struct {
		name     string
		username string
		password string
		status   int
		hash     string
	}{
		{"valid credentials", "admin", "admin123", http.StatusOK, adminHash},
		{"wrong password", "admin", "wrong", http.StatusUnauthorized, adminHash},
		{"unknown user", "nobody", "whatever", http.StatusUnauthorized, dummy},
		{"disabled user with its password", "carol", "carol-pass-1", http.StatusUnauthorized, dummy},
	}
	for _, tc := range cases {
		wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": tc.username, "password": tc.password}), tc.status)
		if got := verifier.take(); len(got) != 1 || got[0] != tc.hash {
			t.Errorf("%s: compared against %q, want exactly one comparison with %q", tc.name, got, tc.hash)
		}
	}
	if carolHash == dummy {
		t.Fatal("carol's hash equals the dummy hash")
	}
	wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin"}), http.StatusBadRequest)
	if got := verifier.take(); len(got) != 0 {
		t.Errorf("a rejected body ran %d comparisons", len(got))
	}
	for range 5 {
		env.do("POST", "/api/auth/login", map[string]any{"username": "alice", "password": "wrong"})
	}
	verifier.take()
	wantThrottled(t, env.do("POST", "/api/auth/login", map[string]any{"username": "alice", "password": "alice-pass-1"}))
	if got := verifier.take(); len(got) != 0 {
		t.Errorf("a throttled login ran %d comparisons", len(got))
	}
}

// TestUserAuth_UnknownUsernameComparesCost12 对应场景 “Unknown username”：使用生产默认的 dummy 哈希，未知用户的登录恰好做一次 cost 12 的比较。
func TestUserAuth_UnknownUsernameComparesCost12(t *testing.T) {
	t.Parallel()
	verifier := &countingVerifier{verify: auth.VerifyPassword}
	env := newEnv(t, envOptions{configure: func(d *Deps) {
		d.VerifyPassword = verifier.Verify
		d.DummyPasswordHash = ""
	}})
	wantBody(t, env.do("POST", "/api/auth/login", map[string]any{"username": "nobody", "password": "whatever"}), invalidCredentialsBody)
	got := verifier.take()
	if len(got) != 1 {
		t.Fatalf("unknown user ran %d comparisons, want 1", len(got))
	}
	if cost, err := auth.PasswordHashCost(got[0]); err != nil || cost != 12 {
		t.Fatalf("dummy comparison cost = %d, %v; want 12", cost, err)
	}
	if want, err := auth.DummyPasswordHash(); err != nil || got[0] != want {
		t.Fatalf("compared against %q, want the process dummy hash (%v)", got[0], err)
	}
}

// TestNewServerPasswordDefaults 确认未注入时使用生产实现：cost 12、auth 包的哈希与校验函数和 10,000 的限流容量。
func TestNewServerPasswordDefaults(t *testing.T) {
	s := newServer(Deps{})
	if s.passwordCost != 12 {
		t.Fatalf("default passwordCost = %d, want 12", s.passwordCost)
	}
	if reflect.ValueOf(s.hashPassword).Pointer() != reflect.ValueOf(auth.HashPassword).Pointer() {
		t.Fatal("default hashPassword is not auth.HashPassword")
	}
	if reflect.ValueOf(s.verifyPassword).Pointer() != reflect.ValueOf(auth.VerifyPassword).Pointer() {
		t.Fatal("default verifyPassword is not auth.VerifyPassword")
	}
	if s.dummyPasswordHash != "" || s.limiter.addresses.capacity != loginLimiterCapacity || s.limiter.usernames.capacity != loginLimiterCapacity {
		t.Fatal("unexpected limiter or dummy defaults")
	}
}

// TestUserAuth_FailedLoginsAreLogged 对应场景 “Wrong password”，并覆盖其余三种原因：每次失败或被限流的登录恰好一条结构化警告，日志中不出现提交的密码。
func TestUserAuth_FailedLoginsAreLogged(t *testing.T) {
	capture := newCaptureHandler()
	env := newEnv(t, envOptions{configure: func(d *Deps) {
		d.Logger = slog.New(capture)
		d.TrustedProxies = mustProxies(t, "172.16.0.0/12")
	}})
	env.useFastPasswordHashes()
	passwords := []string{"Wrong-Pass-1f2e", "Unknown-Pass-9a8b", "carol-pass-1", "Throttled-Pass-77c1", "admin123"}
	cases := []struct {
		username string
		password string
		reason   string
	}{
		{"admin", passwords[0], loginReasonWrongPassword},
		{"ghost", passwords[1], loginReasonUnknownUser},
		{"carol", passwords[2], loginReasonDisabled},
	}
	for _, tc := range cases {
		before := len(capture.loginFailures())
		wantStatus(t, env.loginFrom("172.18.0.2:5000", tc.username, tc.password, "X-Forwarded-For", "198.51.100.7"), http.StatusUnauthorized)
		records := capture.loginFailures()[before:]
		if len(records) != 1 {
			t.Fatalf("%s: %d login failure records, want 1", tc.reason, len(records))
		}
		r := records[0]
		want := map[string]string{"username": tc.username, "client_ip": "198.51.100.7", "reason": tc.reason}
		if r.level != slog.LevelWarn || !reflect.DeepEqual(r.attrs, want) {
			t.Errorf("%s: record = %v %v, want WARN %v", tc.reason, r.level, r.attrs, want)
		}
	}
	for range 5 {
		wantStatus(t, env.loginFrom("203.0.113.5:4000", "alice", passwords[0]), http.StatusUnauthorized)
	}
	before := len(capture.loginFailures())
	wantThrottled(t, env.loginFrom("203.0.113.5:4000", "alice", passwords[3]))
	records := capture.loginFailures()[before:]
	want := map[string]string{"username": "alice", "client_ip": "203.0.113.5", "reason": loginReasonThrottled}
	if len(records) != 1 || records[0].level != slog.LevelWarn || !reflect.DeepEqual(records[0].attrs, want) {
		t.Fatalf("throttled login records = %+v, want one WARN %v", records, want)
	}
	before = len(capture.loginFailures())
	wantStatus(t, env.loginFrom("203.0.113.9:4000", "admin", passwords[4]), http.StatusOK)
	if n := len(capture.loginFailures()) - before; n != 0 {
		t.Fatalf("a successful login wrote %d failure records", n)
	}
	out := capture.output()
	for _, p := range passwords {
		if strings.Contains(out, p) {
			t.Errorf("log output contains the submitted password %q", p)
		}
	}
	if !strings.Contains(out, `"reason":"wrong_password"`) || !strings.Contains(out, `"client_ip":"198.51.100.7"`) {
		t.Fatalf("JSON log output lacks the structured attributes: %s", out)
	}
}

// TestUserAuth_HashUpgradedOnLogin 对应场景 “Hash upgraded on login”：用生产实现在 legacy.db 中 cost 10 的哈希上登录后，存储哈希变为 cost 12 且仍校验同一密码。
func TestUserAuth_HashUpgradedOnLogin(t *testing.T) {
	t.Parallel()
	env := newEnv(t, envOptions{configure: func(d *Deps) {
		d.HashPassword = nil
		d.PasswordCost = 0
	}})
	legacy := env.passwordHash(adminID)
	if cost, err := auth.PasswordHashCost(legacy); err != nil || cost != 10 {
		t.Fatalf("legacy admin hash cost = %d, %v; want 10", cost, err)
	}
	version := env.tokenVersion(adminID)
	env.login("admin", "admin123")
	upgraded := env.passwordHash(adminID)
	if !strings.HasPrefix(upgraded, "$2b$12$") {
		t.Fatalf("stored hash after login = %q, want a $2b$12$ hash", upgraded)
	}
	if cost, err := auth.PasswordHashCost(upgraded); err != nil || cost != 12 {
		t.Fatalf("stored hash cost = %d, %v; want 12", cost, err)
	}
	if !auth.VerifyPassword(upgraded, "admin123") {
		t.Fatal("upgraded hash does not verify the same password")
	}
	if v := env.tokenVersion(adminID); v != version {
		t.Fatalf("rehash changed tokenVersion from %d to %d", version, v)
	}
}

// TestLoginKeepsHashAtCurrentCost 确认存储哈希的 cost 不低于要求时登录不改写密码哈希。
func TestLoginKeepsHashAtCurrentCost(t *testing.T) {
	env := newEnv(t, envOptions{configure: func(d *Deps) { d.PasswordCost = 10 }})
	before := env.passwordHash(adminID)
	env.login("admin", "admin123")
	if after := env.passwordHash(adminID); after != before {
		t.Fatalf("login rewrote a cost-10 hash at required cost 10: %q -> %q", before, after)
	}
}

// TestLoginRehashFailureDoesNotBlockLogin 确认重哈希失败只记日志，登录照常成功且存储哈希不变。
func TestLoginRehashFailureDoesNotBlockLogin(t *testing.T) {
	env := newEnv(t, envOptions{configure: func(d *Deps) {
		d.PasswordCost = 11
		d.HashPassword = func(string) (string, error) { return "", errors.New("hash backend unavailable") }
	}})
	env.useFastPasswordHashes()
	before := env.passwordHash(adminID)
	env.login("admin", "admin123")
	if after := env.passwordHash(adminID); after != before {
		t.Fatalf("failed rehash changed the stored hash: %q -> %q", before, after)
	}
	logs := env.logs.String()
	if !strings.Contains(logs, "password rehash failed") || !strings.Contains(logs, "hash backend unavailable") {
		t.Fatalf("rehash failure not logged: %s", logs)
	}
	if strings.Contains(logs, "admin123") {
		t.Fatalf("log contains the password: %s", logs)
	}
}

// TestLoginRehashDoesNotOverwriteConcurrentPasswordChange 确认登录读到旧哈希后若并发的改密先提交，迟到的重哈希不会把旧密码写回，登录也不签发令牌。
func TestLoginRehashDoesNotOverwriteConcurrentPasswordChange(t *testing.T) {
	var env *testEnv
	newHash, err := testHashPassword("changed-concurrently")
	if err != nil {
		t.Fatal(err)
	}
	env = newEnv(t, envOptions{configure: func(d *Deps) {
		d.PasswordCost = 11
		d.HashPassword = func(password string) (string, error) {
			changed, err := env.db.ChangePassword(context.Background(), aliceID, env.tokenVersion(aliceID), newHash, "refresh-after-change")
			if err != nil || !changed {
				return "", fmt.Errorf("concurrent password change: %v, %w", changed, err)
			}
			return testHashPassword(password)
		}
	}})
	env.useFastPasswordHashes()
	version := env.tokenVersion(aliceID)
	resp := env.do("POST", "/api/auth/login", map[string]any{"username": "alice", "password": "alice-pass-1"})
	wantBody(t, resp, invalidCredentialsBody)
	stored := env.passwordHash(aliceID)
	if stored != newHash {
		t.Fatalf("stored hash = %q, want the concurrently changed hash", stored)
	}
	if auth.VerifyPassword(stored, "alice-pass-1") || !auth.VerifyPassword(stored, "changed-concurrently") {
		t.Fatal("the old password was written back over the new one")
	}
	env.wantStoredRefreshToken(aliceID, "refresh-after-change")
	if v := env.tokenVersion(aliceID); v != version+1 {
		t.Fatalf("tokenVersion = %d, want %d", v, version+1)
	}
	if !strings.Contains(env.logs.String(), "password rehash skipped because the password changed concurrently") {
		t.Fatalf("skipped rehash not logged: %s", env.logs.String())
	}
}

// TestLoginDoesNotStoreRefreshTokenAfterConcurrentSessionEnd 确认密码比较期间并发的登出或改密提交后，登录不写入刷新令牌、返回无效凭据的 401 且不签发令牌，凭据有效的这次尝试也不留下失败计数。
func TestLoginDoesNotStoreRefreshTokenAfterConcurrentSessionEnd(t *testing.T) {
	var env *testEnv
	env = newEnv(t, envOptions{configure: func(d *Deps) {
		d.VerifyPassword = func(hash, password string) bool {
			if password == "admin123" {
				env.exec(`UPDATE "users" SET "tokenVersion" = "tokenVersion" + 1, "refreshToken" = NULL WHERE "id" = ?`, adminID)
			}
			return auth.VerifyPassword(hash, password)
		}
	}})
	env.useFastPasswordHashes()
	for range usernameFailureThreshold - 1 {
		wantBody(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}), invalidCredentialsBody)
	}
	version := env.tokenVersion(adminID)
	resp := env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"})
	wantBody(t, resp, invalidCredentialsBody)
	if stored := env.storedRefreshToken(adminID); stored != nil {
		t.Fatalf("stored refresh token = %q after a superseded login, want NULL", *stored)
	}
	if v := env.tokenVersion(adminID); v != version+1 {
		t.Fatalf("tokenVersion = %d, want %d", v, version+1)
	}
	env.server.limiter.mu.Lock()
	_, userKept := env.server.limiter.usernames.get(usernameKey("admin"))
	_, addrKept := env.server.limiter.addresses.get(defaultRemoteAddr)
	env.server.limiter.mu.Unlock()
	if userKept || addrKept {
		t.Fatalf("a superseded login with valid credentials left limiter records: username %v, address %v", userKept, addrKept)
	}
	for range usernameFailureThreshold - 1 {
		wantBody(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}), invalidCredentialsBody)
	}
}
