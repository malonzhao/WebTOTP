package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
)

// 二级密码接口的路径。
const (
	secondaryPasswordPath = "/api/users/secondary-password"
	verifySecondaryPath   = secondaryPasswordPath + "/verify"
)

// alicePassword 是 legacy.db 中 alice 的登录密码。
const alicePassword = "alice-pass-1"

// storeSecondaryPassword 把 value 的低 cost 哈希直接写成某用户的二级密码并返回该哈希。
func (e *testEnv) storeSecondaryPassword(userID, value string) string {
	e.t.Helper()
	hash, err := testHashPassword(value)
	if err != nil {
		e.t.Fatalf("hash secondary password: %v", err)
	}
	e.exec(`UPDATE "users" SET "secondaryPassword" = ? WHERE "id" = ?`, hash, userID)
	return hash
}

// secondaryPasswordHash 读取库中某用户的二级密码哈希，为 NULL 时返回空串。
func (e *testEnv) secondaryPasswordHash(userID string) string {
	e.t.Helper()
	var v sql.NullString
	if err := e.raw.QueryRow(`SELECT "secondaryPassword" FROM "users" WHERE "id" = ?`, userID).Scan(&v); err != nil {
		e.t.Fatalf("read secondary password: %v", err)
	}
	return v.String
}

// doFrom 以给定对端地址直接调用处理器发送 JSON 请求，headers 为成对的头名与值。
func (e *testEnv) doFrom(remoteAddr, method, target string, body any, headers ...string) *response {
	e.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		e.t.Fatalf("marshal request body: %v", err)
	}
	req := httptest.NewRequest(method, target, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remoteAddr
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return &response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

// newSecondaryEnv 构造密码哈希已换成低 cost 的测试环境，并以 alice 登录返回其令牌对。
func newSecondaryEnv(t *testing.T, opts envOptions) (*testEnv, string, string) {
	t.Helper()
	env := newEnv(t, opts)
	env.useFastPasswordHashes()
	access, refresh := env.login("alice", alicePassword)
	return env, access, refresh
}

// setSecondaryBody 返回以 checkField 字段携带校验密码的设置请求体。
func setSecondaryBody(checkField, check, next, confirm string) map[string]any {
	return map[string]any{checkField: check, "newSecondaryPassword": next, "confirmSecondaryPassword": confirm}
}

// putSecondary 以 access 发送设置或修改二级密码的请求。
func (e *testEnv) putSecondary(access string, body any) *response {
	e.t.Helper()
	return e.do("PUT", secondaryPasswordPath, body, bearer(access)...)
}

// verifySecondary 以 access 发送校验二级密码的请求。
func (e *testEnv) verifySecondary(access, value string) *response {
	e.t.Helper()
	return e.do("POST", verifySecondaryPath, map[string]any{"secondaryPassword": value}, bearer(access)...)
}

// clearSecondary 以 access 发送清除二级密码的请求。
func (e *testEnv) clearSecondary(access, current string) *response {
	e.t.Helper()
	return e.do("DELETE", secondaryPasswordPath, map[string]any{"currentPassword": current}, bearer(access)...)
}

// wantNoContent 断言响应是没有响应体与 Content-Type 的 204。
func wantNoContent(t *testing.T, r *response) {
	t.Helper()
	wantStatus(t, r, http.StatusNoContent)
	if len(r.body) != 0 || r.header.Get("Content-Type") != "" {
		t.Fatalf("204 response carries a body %q or Content-Type %q", r.body, r.header.Get("Content-Type"))
	}
}

// wantRevealGrant 断言二级密码校验通过：200 且响应体只含 revealGrant 与 5 分钟后过期的 revealGrantExpiresAt，返回该 grant。
func wantRevealGrant(t *testing.T, env *testEnv, r *response) string {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	m := r.object(t)
	grant, ok := m["revealGrant"].(string)
	if !ok || grant == "" || len(m) != 2 {
		t.Fatalf("verification body = %s, want only a non-empty revealGrant and revealGrantExpiresAt", r.body)
	}
	claims, err := env.tokens.VerifyGrant(grant)
	if err != nil || claims.Type != auth.TypeReveal {
		t.Fatalf("revealGrant is not a valid reveal grant: %+v, %v", claims, err)
	}
	want := (env.clock.now.Unix() + auth.GrantLifetimeSeconds) * 1000
	if got, ok := m["revealGrantExpiresAt"].(float64); !ok || int64(got) != want || int64(got) != claims.ExpiresAt*1000 {
		t.Fatalf("revealGrantExpiresAt = %v, want %d", m["revealGrantExpiresAt"], want)
	}
	return grant
}

// wantSecondaryUpdated 断言设置或修改二级密码成功且响应体只含成功消息。
func wantSecondaryUpdated(t *testing.T, r *response) {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	if string(r.body) != `{"message":"Secondary password updated successfully"}` {
		t.Fatalf("body = %s", r.body)
	}
}

// wantForbidden 断言响应是 403。
func wantForbidden(t *testing.T, r *response) {
	t.Helper()
	wantError(t, r, http.StatusForbidden, "Forbidden")
}

// wantSecondaryThrottled 断言响应是带 Retry-After 的二级密码限流 429，返回 Retry-After 的值。
func wantSecondaryThrottled(t *testing.T, r *response) string {
	t.Helper()
	wantError(t, r, http.StatusTooManyRequests, secondaryTooManyAttemptsMessage)
	retry := r.header.Get("Retry-After")
	if retry == "" {
		t.Fatal("429 response has no Retry-After header")
	}
	return retry
}

// wantSessionKept 断言 alice 的会话版本与存储的刷新令牌未变、access 仍被接受、refresh 仍能兑换，返回兑换得到的新令牌对。
func wantSessionKept(t *testing.T, env *testEnv, version int64, access, refresh string) (string, string) {
	t.Helper()
	if v := env.tokenVersion(aliceID); v != version {
		t.Fatalf("token version %d -> %d", version, v)
	}
	env.wantStoredRefreshToken(aliceID, refresh)
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
	resp := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh})
	wantStatus(t, resp, http.StatusOK)
	m := resp.object(t)
	return m["accessToken"].(string), m["refreshToken"].(string)
}

// wantSecondaryUnchanged 断言请求以给定状态与消息失败、未改动任何存储数据，且不计入限流。
func wantSecondaryUnchanged(t *testing.T, env *testEnv, send func() *response, status int, message string) {
	t.Helper()
	before := env.snapshotAll()
	wantError(t, send(), status, message)
	if after := env.snapshotAll(); after != before {
		t.Fatal("a rejected request changed stored data")
	}
	if n := env.server.secondaryLimiter.users.len(); n != 0 {
		t.Fatalf("a rejected request was counted by the limiter: %d records", n)
	}
}

// secondaryFailures 返回捕获到的全部 secondary password check failed 记录。
func (h *captureHandler) secondaryFailures() []capturedRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []capturedRecord
	for _, r := range *h.records {
		if r.message == "secondary password check failed" {
			out = append(out, r)
		}
	}
	return out
}

// TestUserAccount_ProfileSecondaryPasswordFlag 对应场景 “Secondary password flag”。
func TestUserAccount_ProfileSecondaryPasswordFlag(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	flag := func() any {
		resp := env.do("GET", "/api/users/profile", nil, bearer(access)...)
		wantStatus(t, resp, http.StatusOK)
		return resp.object(t)["hasSecondaryPassword"]
	}
	if got := flag(); got != false {
		t.Fatalf("hasSecondaryPassword before setting = %v, want false", got)
	}
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "mask-pass-1", "mask-pass-1")))
	if got := flag(); got != true {
		t.Fatalf("hasSecondaryPassword after setting = %v, want true", got)
	}
}

// TestUserAccount_SecondaryFirstSetup 对应场景 “First setup with the sign-in password”。
func TestUserAccount_SecondaryFirstSetup(t *testing.T) {
	env, access, refresh := newSecondaryEnv(t, envOptions{})
	version := env.tokenVersion(aliceID)
	passwordHash := env.passwordHash(aliceID)
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "mask-pass-1", "mask-pass-1")))
	if env.passwordHash(aliceID) != passwordHash {
		t.Fatal("setting the secondary password changed the sign-in password")
	}
	access, _ = wantSessionKept(t, env, version, access, refresh)
	wantRevealGrant(t, env, env.verifySecondary(access, "mask-pass-1"))
}

// TestSecondaryPasswordHashedAtPasswordCost 确认未注入哈希函数时二级密码以 auth.PasswordCost 的 bcrypt 哈希存储，不存明文。
func TestSecondaryPasswordHashedAtPasswordCost(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{configure: func(d *Deps) { d.HashPassword = nil }})
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "mask-pass-1", "mask-pass-1")))
	hash := env.secondaryPasswordHash(aliceID)
	cost, err := auth.PasswordHashCost(hash)
	if err != nil || cost != auth.PasswordCost {
		t.Fatalf("secondary password hash cost = %d, %v; want %d", cost, err, auth.PasswordCost)
	}
	if strings.Contains(hash, "mask-pass-1") || !auth.VerifyPassword(hash, "mask-pass-1") {
		t.Fatalf("stored secondary password %q is not a hash of the new value", hash)
	}
}

// TestUserAccount_SecondaryChangeWithCurrent 对应场景 “Change with the current secondary password”。
func TestUserAccount_SecondaryChangeWithCurrent(t *testing.T) {
	env, access, refresh := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "old-secondary")
	version := env.tokenVersion(aliceID)
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", "old-secondary", "new-secondary", "new-secondary")))
	access, _ = wantSessionKept(t, env, version, access, refresh)
	wantRevealGrant(t, env, env.verifySecondary(access, "new-secondary"))
	wantForbidden(t, env.verifySecondary(access, "old-secondary"))
}

// TestUserAccount_SecondaryResetWithSignInPassword 对应场景 “Reset with the sign-in password”。
func TestUserAccount_SecondaryResetWithSignInPassword(t *testing.T) {
	env, access, refresh := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "forgotten-secondary")
	version := env.tokenVersion(aliceID)
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "reset-secondary", "reset-secondary")))
	access, _ = wantSessionKept(t, env, version, access, refresh)
	wantRevealGrant(t, env, env.verifySecondary(access, "reset-secondary"))
	wantForbidden(t, env.verifySecondary(access, "forgotten-secondary"))
}

// TestUserAccount_SecondaryCurrentWithoutOneSet 对应场景 “Current secondary password without one set”。
func TestUserAccount_SecondaryCurrentWithoutOneSet(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	wantSecondaryUnchanged(t, env, func() *response {
		return env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", "anything", "mask-pass-1", "mask-pass-1"))
	}, http.StatusBadRequest, secondaryNotSetMessage)
	if hash := env.secondaryPasswordHash(aliceID); hash != "" {
		t.Fatalf("a secondary password was stored: %q", hash)
	}
}

// TestUserAccount_SecondaryBothOrNeitherCheckField 对应场景 “Both or neither check fields”，覆盖已设置与未设置两种状态。
func TestUserAccount_SecondaryBothOrNeitherCheckField(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	both := map[string]any{"currentPassword": alicePassword, "currentSecondaryPassword": "old-secondary",
		"newSecondaryPassword": "mask-pass-1", "confirmSecondaryPassword": "mask-pass-1"}
	neither := map[string]any{"newSecondaryPassword": "mask-pass-1", "confirmSecondaryPassword": "mask-pass-1"}
	for _, set := range []bool{false, true} {
		if set {
			env.storeSecondaryPassword(aliceID, "old-secondary")
		}
		for _, body := range []map[string]any{both, neither} {
			wantSecondaryUnchanged(t, env, func() *response { return env.putSecondary(access, body) },
				http.StatusBadRequest, secondaryCheckFieldsMessage)
		}
	}
}

// TestUserAccount_SecondaryValueTooShort 对应场景 “Too short”，并确认长度按字符而非字节计算。
func TestUserAccount_SecondaryValueTooShort(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	for _, value := range []string{"abc12", "", "密码密码密"} {
		wantSecondaryUnchanged(t, env, func() *response {
			return env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, value, value))
		}, http.StatusBadRequest, secondaryTooShortMessage)
	}
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "密码密码密码", "密码密码密码")))
	wantRevealGrant(t, env, env.verifySecondary(access, "密码密码密码"))
}

// TestUserAccount_SecondaryValueTooLong 对应场景 “Too long”，并确认上限按 UTF-8 字节计算、恰好 72 字节可以设置。
func TestUserAccount_SecondaryValueTooLong(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	for _, value := range []string{strings.Repeat("a", 73), strings.Repeat("密", 25)} {
		wantSecondaryUnchanged(t, env, func() *response {
			return env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, value, value))
		}, http.StatusBadRequest, secondaryTooLongMessage)
	}
	longest := strings.Repeat("b", 72)
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, longest, longest)))
	wantRevealGrant(t, env, env.verifySecondary(access, longest))
}

// TestUserAccount_SecondarySameAsSignInPassword 对应场景 “Same as the sign-in password”，覆盖未设置与已设置二级密码两种状态。
func TestUserAccount_SecondarySameAsSignInPassword(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	wantSecondaryUnchanged(t, env, func() *response {
		return env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, alicePassword, alicePassword))
	}, http.StatusBadRequest, secondarySameAsSignInMessage)
	if hash := env.secondaryPasswordHash(aliceID); hash != "" {
		t.Fatalf("a secondary password was stored: %q", hash)
	}
	env.storeSecondaryPassword(aliceID, "old-secondary")
	wantSecondaryUnchanged(t, env, func() *response {
		return env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, alicePassword, alicePassword))
	}, http.StatusBadRequest, secondarySameAsSignInMessage)
	wantRevealGrant(t, env, env.verifySecondary(access, "old-secondary"))
}

// TestUserAccount_SecondaryNoSignInComparisonWithSecondary 对应场景 “No sign-in comparison when checking with the secondary password”：反复以当前二级密码把新值改成登录密码都返回与其他新值相同的 200，且只比较二级密码哈希。
func TestUserAccount_SecondaryNoSignInComparisonWithSecondary(t *testing.T) {
	verifier := &countingVerifier{verify: auth.VerifyPassword}
	env, access, refresh := newSecondaryEnv(t, envOptions{configure: func(d *Deps) { d.VerifyPassword = verifier.Verify }})
	env.storeSecondaryPassword(aliceID, "old-secondary")
	version := env.tokenVersion(aliceID)
	passwordHash := env.passwordHash(aliceID)
	verifier.take()
	change := func(current, next string) *response {
		t.Helper()
		stored := env.secondaryPasswordHash(aliceID)
		resp := env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", current, next, next))
		hashes := verifier.take()
		if len(hashes) != 1 || hashes[0] != stored {
			t.Fatalf("change to %q compared %d hashes, want only the stored secondary password hash", next, len(hashes))
		}
		return resp
	}
	current := "old-secondary"
	for i := range secondaryFailureThreshold + 2 {
		guessed := change(current, alicePassword)
		wantSecondaryUpdated(t, guessed)
		other := change(alicePassword, "other-value")
		wantSecondaryUpdated(t, other)
		if !bytes.Equal(guessed.body, other.body) || !reflect.DeepEqual(guessed.header, other.header) {
			t.Fatalf("round %d: responses differ: %s %v / %s %v", i+1, guessed.body, guessed.header, other.body, other.header)
		}
		current = "other-value"
	}
	wantSecondaryUpdated(t, change(current, alicePassword))
	if env.passwordHash(aliceID) != passwordHash {
		t.Fatal("changing the secondary password changed the sign-in password")
	}
	access, _ = wantSessionKept(t, env, version, access, refresh)
	wantRevealGrant(t, env, env.verifySecondary(access, alicePassword))
	wantForbidden(t, env.verifySecondary(access, "other-value"))
}

// TestUserAccount_SecondaryWrongCheckWithGuessedSignInPassword 对应场景 “Wrong check password and a guessed sign-in password”：错误的校验密码配上等于登录密码的新值与配上其他新值得到同样的 403。
func TestUserAccount_SecondaryWrongCheckWithGuessedSignInPassword(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "old-secondary")
	before := env.snapshotAll()
	cases := []struct{ field, check string }{
		{"currentSecondaryPassword", "wrong-secondary"},
		{"currentPassword", "wrong-sign-in"},
	}
	for _, tc := range cases {
		guessed := env.putSecondary(access, setSecondaryBody(tc.field, tc.check, alicePassword, alicePassword))
		other := env.putSecondary(access, setSecondaryBody(tc.field, tc.check, "other-value", "other-value"))
		wantForbidden(t, guessed)
		wantForbidden(t, other)
		if !bytes.Equal(guessed.body, other.body) || !reflect.DeepEqual(guessed.header, other.header) {
			t.Fatalf("%s: responses differ: %s %v / %s %v", tc.field, guessed.body, guessed.header, other.body, other.header)
		}
	}
	if after := env.snapshotAll(); after != before {
		t.Fatal("a wrong check password changed stored data")
	}
}

// TestUserAccount_SecondaryConfirmationDiffers 对应场景 “Confirmation differs”。
func TestUserAccount_SecondaryConfirmationDiffers(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	wantSecondaryUnchanged(t, env, func() *response {
		return env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "mask-pass-1", "mask-pass-2"))
	}, http.StatusBadRequest, secondaryMismatchMessage)
}

// TestSecondaryPasswordFieldTypes 确认设置与清除接口的字段缺失、为 null 或不是字符串时返回列出全部问题字段的 400，不改库也不计入限流。
func TestSecondaryPasswordFieldTypes(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	cases := []struct {
		method   string
		body     any
		messages []string
	}{
		{"PUT", map[string]any{}, []string{newSecondaryTypeMessage, confirmSecondaryTypeMessage}},
		{"PUT", nil, []string{newSecondaryTypeMessage, confirmSecondaryTypeMessage}},
		{"PUT", map[string]any{"currentPassword": 12345, "newSecondaryPassword": "mask-pass-1", "confirmSecondaryPassword": "mask-pass-1"},
			[]string{currentPasswordTypeMessage}},
		{"PUT", map[string]any{"currentSecondaryPassword": nil, "newSecondaryPassword": 123456, "confirmSecondaryPassword": true},
			[]string{newSecondaryTypeMessage, confirmSecondaryTypeMessage, currentSecondaryTypeMessage}},
		{"PUT", map[string]any{"currentPassword": alicePassword, "currentSecondaryPassword": 1, "newSecondaryPassword": "mask-pass-1", "confirmSecondaryPassword": "mask-pass-1"},
			[]string{currentSecondaryTypeMessage}},
		{"DELETE", map[string]any{}, []string{currentPasswordTypeMessage}},
		{"DELETE", nil, []string{currentPasswordTypeMessage}},
		{"DELETE", map[string]any{"currentPassword": nil}, []string{currentPasswordTypeMessage}},
	}
	before := env.snapshotAll()
	for _, tc := range cases {
		wantValidation(t, env.do(tc.method, secondaryPasswordPath, tc.body, bearer(access)...), tc.messages...)
	}
	if after := env.snapshotAll(); after != before {
		t.Fatal("a rejected request changed stored data")
	}
	if n := env.server.secondaryLimiter.users.len(); n != 0 {
		t.Fatalf("validation failures were counted: %d records", n)
	}
}

// TestUserAccount_SecondaryClearWithSignInPassword 对应场景 “Clear with the sign-in password”。
func TestUserAccount_SecondaryClearWithSignInPassword(t *testing.T) {
	env, access, refresh := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "old-secondary")
	version := env.tokenVersion(aliceID)
	wantNoContent(t, env.clearSecondary(access, alicePassword))
	if hash := env.secondaryPasswordHash(aliceID); hash != "" {
		t.Fatalf("secondary password kept: %q", hash)
	}
	access, _ = wantSessionKept(t, env, version, access, refresh)
	resp := env.do("GET", "/api/users/profile", nil, bearer(access)...)
	wantStatus(t, resp, http.StatusOK)
	if got := resp.object(t)["hasSecondaryPassword"]; got != false {
		t.Fatalf("hasSecondaryPassword after clearing = %v, want false", got)
	}
	wantError(t, env.verifySecondary(access, "old-secondary"), http.StatusConflict, secondaryNotSetMessage)
}

// TestUserAccount_SecondaryNothingToClear 对应场景 “Nothing to clear”。
func TestUserAccount_SecondaryNothingToClear(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	wantNoContent(t, env.clearSecondary(access, alicePassword))
	if hash := env.secondaryPasswordHash(aliceID); hash != "" {
		t.Fatalf("secondary password = %q, want none", hash)
	}
}

// TestUserAccount_SecondaryVerifyCorrect 对应场景 “Correct value”：校验通过返回 200 与 5 分钟后过期的 reveal grant，且不改动存储数据。
func TestUserAccount_SecondaryVerifyCorrect(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	hash := env.storeSecondaryPassword(aliceID, "mask-pass-1")
	before := env.snapshotAll()
	grant := wantRevealGrant(t, env, env.verifySecondary(access, "mask-pass-1"))
	if after := env.snapshotAll(); after != before {
		t.Fatal("verification changed stored data")
	}
	claims, err := env.tokens.VerifyGrant(grant)
	if err != nil {
		t.Fatalf("verify grant: %v", err)
	}
	now := env.clock.now.Unix()
	want := auth.Grant{
		Type: auth.TypeReveal, Subject: aliceID, Version: env.tokenVersion(aliceID),
		SecondaryPassword: auth.SecondaryPasswordDigest(hash), IssuedAt: now, ExpiresAt: now + 300,
	}
	if claims != want {
		t.Fatalf("reveal grant claims = %+v, want %+v", claims, want)
	}
	env.clock.Advance(time.Minute)
	if later := wantRevealGrant(t, env, env.verifySecondary(access, "mask-pass-1")); later == grant {
		t.Fatal("a later verification returned the same grant")
	}
}

// TestUserAccount_SecondaryVerifyNotSet 对应场景 “No secondary password”。
func TestUserAccount_SecondaryVerifyNotSet(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	for _, value := range []string{"anything", ""} {
		wantSecondaryUnchanged(t, env, func() *response { return env.verifySecondary(access, value) },
			http.StatusConflict, secondaryNotSetMessage)
	}
}

// TestUserAccount_SecondaryVerifyMissingField 对应场景 “Missing field”：字段检查先于是否已设置。
func TestUserAccount_SecondaryVerifyMissingField(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	bodies := []any{map[string]any{}, nil, map[string]any{"secondaryPassword": 123456}, map[string]any{"secondaryPassword": nil}}
	for _, set := range []bool{false, true} {
		if set {
			env.storeSecondaryPassword(aliceID, "mask-pass-1")
		}
		before := env.snapshotAll()
		for _, body := range bodies {
			wantValidation(t, env.do("POST", verifySecondaryPath, body, bearer(access)...), secondaryPasswordTypeMessage)
		}
		if after := env.snapshotAll(); after != before {
			t.Fatal("a rejected verification changed stored data")
		}
	}
	if n := env.server.secondaryLimiter.users.len(); n != 0 {
		t.Fatalf("validation failures were counted: %d records", n)
	}
}

// TestUserAccount_SecondaryWrongAtVerification 对应场景 “Wrong secondary password at verification”。
func TestUserAccount_SecondaryWrongAtVerification(t *testing.T) {
	env, access, refresh := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "mask-pass-1")
	version := env.tokenVersion(aliceID)
	before := env.snapshotAll()
	resp := env.verifySecondary(access, "wrong-secondary")
	wantForbidden(t, resp)
	if resp.header.Get("Retry-After") != "" {
		t.Fatal("403 response carries Retry-After")
	}
	if after := env.snapshotAll(); after != before {
		t.Fatal("a wrong verification changed stored data")
	}
	wantSessionKept(t, env, version, access, refresh)
}

// TestUserAccount_SecondaryWrongSignInPasswordWhenClearing 对应场景 “Wrong sign-in password when clearing”。
func TestUserAccount_SecondaryWrongSignInPasswordWhenClearing(t *testing.T) {
	env, access, refresh := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "mask-pass-1")
	version := env.tokenVersion(aliceID)
	wantForbidden(t, env.clearSecondary(access, "wrong-sign-in"))
	wantForbidden(t, env.clearSecondary(access, "mask-pass-1"))
	wantRevealGrant(t, env, env.verifySecondary(access, "mask-pass-1"))
	wantSessionKept(t, env, version, access, refresh)
}

// TestSecondaryPasswordKeepsSessions 确认设置、修改、清除与各种错误尝试之后，同一对访问令牌与刷新令牌始终有效、会话版本不变。
func TestSecondaryPasswordKeepsSessions(t *testing.T) {
	env, access, refresh := newSecondaryEnv(t, envOptions{})
	version := env.tokenVersion(aliceID)
	steps := []struct {
		send   func() *response
		status int
	}{
		{func() *response {
			return env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "mask-pass-1", "mask-pass-1"))
		}, http.StatusOK},
		{func() *response { return env.verifySecondary(access, "wrong-secondary") }, http.StatusForbidden},
		{func() *response {
			return env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", "wrong-secondary", "mask-pass-2", "mask-pass-2"))
		}, http.StatusForbidden},
		{func() *response {
			return env.putSecondary(access, setSecondaryBody("currentPassword", "wrong-sign-in", "mask-pass-2", "mask-pass-2"))
		}, http.StatusForbidden},
		{func() *response { return env.clearSecondary(access, "wrong-sign-in") }, http.StatusForbidden},
		{func() *response {
			return env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", "mask-pass-1", "mask-pass-2", "mask-pass-2"))
		}, http.StatusOK},
		{func() *response { return env.clearSecondary(access, alicePassword) }, http.StatusNoContent},
	}
	for i, step := range steps {
		wantStatus(t, step.send(), step.status)
		if v := env.tokenVersion(aliceID); v != version {
			t.Fatalf("step %d: token version %d -> %d", i, version, v)
		}
		env.wantStoredRefreshToken(aliceID, refresh)
		wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
	}
	wantSessionKept(t, env, version, access, refresh)
}

// TestUserAccount_SecondaryRepeatedWrongPasswords 对应场景 “Repeated wrong secondary passwords”：锁定期间三条接口都不比较密码，直接返回 429，其他用户不受影响。
func TestUserAccount_SecondaryRepeatedWrongPasswords(t *testing.T) {
	verifier := &countingVerifier{verify: auth.VerifyPassword}
	env, access, _ := newSecondaryEnv(t, envOptions{configure: func(d *Deps) { d.VerifyPassword = verifier.Verify }})
	env.storeSecondaryPassword(aliceID, "mask-pass-1")
	verifier.take()
	for i := range secondaryFailureThreshold {
		wantForbidden(t, env.verifySecondary(access, "wrong-secondary"))
		if n := len(verifier.take()); n != 1 {
			t.Fatalf("attempt %d compared %d times, want 1", i+1, n)
		}
	}
	if retry := wantSecondaryThrottled(t, env.verifySecondary(access, "mask-pass-1")); retry != "30" {
		t.Fatalf("Retry-After = %q, want 30", retry)
	}
	env.clock.Advance(10 * time.Second)
	if retry := wantSecondaryThrottled(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, "new-secondary", "new-secondary"))); retry != "20" {
		t.Fatalf("Retry-After = %q, want 20", retry)
	}
	wantSecondaryThrottled(t, env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", "mask-pass-1", "new-secondary", "new-secondary")))
	wantSecondaryThrottled(t, env.clearSecondary(access, alicePassword))
	if hashes := verifier.take(); len(hashes) != 0 {
		t.Fatalf("throttled requests compared %d passwords", len(hashes))
	}
	if hash := env.secondaryPasswordHash(aliceID); !auth.VerifyPassword(hash, "mask-pass-1") {
		t.Fatal("a throttled request changed the secondary password")
	}
	env.storeSecondaryPassword(adminID, "admin-secondary")
	wantRevealGrant(t, env, env.verifySecondary(env.access(adminID, "admin"), "admin-secondary"))
}

// TestUserAccount_SecondaryBackoffEnds 对应场景 “Backoff ends”：退避结束后校验通过返回 200 与 reveal grant，失败计数清零。
func TestUserAccount_SecondaryBackoffEnds(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "mask-pass-1")
	for range secondaryFailureThreshold {
		wantForbidden(t, env.verifySecondary(access, "wrong-secondary"))
	}
	wantSecondaryThrottled(t, env.verifySecondary(access, "mask-pass-1"))
	env.clock.Advance(baseLoginBackoff)
	wantRevealGrant(t, env, env.verifySecondary(access, "mask-pass-1"))
	if n := env.server.secondaryLimiter.users.len(); n != 0 {
		t.Fatalf("success kept %d limiter records", n)
	}
	for range secondaryFailureThreshold - 1 {
		wantForbidden(t, env.verifySecondary(access, "wrong-secondary"))
	}
	wantRevealGrant(t, env, env.verifySecondary(access, "mask-pass-1"))
}

// TestUserAccount_SecondaryThrottleLeavesLoginWorking 对应场景 “Login is unaffected”。
func TestUserAccount_SecondaryThrottleLeavesLoginWorking(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, "mask-pass-1")
	for range secondaryFailureThreshold {
		wantForbidden(t, env.clearSecondary(access, "wrong-sign-in"))
	}
	wantSecondaryThrottled(t, env.verifySecondary(access, "mask-pass-1"))
	newAccess, _ := env.login("alice", alicePassword)
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(newAccess)...), http.StatusOK)
	wantSecondaryThrottled(t, env.verifySecondary(newAccess, "mask-pass-1"))
	if n := env.server.limiter.usernames.len() + env.server.limiter.addresses.len(); n != 0 {
		t.Fatalf("secondary failures reached the login limiter: %d records", n)
	}
}

// TestSecondaryPasswordBadRequestsAreNotCounted 确认 400 与 409 不计入限流，且锁定期间请求体不合法时仍先返回 400。
func TestSecondaryPasswordBadRequestsAreNotCounted(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	invalid := []func() *response{
		func() *response { return env.putSecondary(access, map[string]any{}) },
		func() *response {
			return env.putSecondary(access, setSecondaryBody("currentPassword", "wrong-sign-in", "mask-pass-1", "mask-pass-2"))
		},
		func() *response {
			return env.putSecondary(access, setSecondaryBody("currentPassword", "wrong-sign-in", "abc12", "abc12"))
		},
		func() *response {
			return env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", "wrong-secondary", "mask-pass-1", "mask-pass-1"))
		},
		func() *response { return env.do("DELETE", secondaryPasswordPath, map[string]any{}, bearer(access)...) },
		func() *response { return env.do("POST", verifySecondaryPath, map[string]any{}, bearer(access)...) },
	}
	for range 3 {
		for _, send := range invalid {
			wantStatus(t, send(), http.StatusBadRequest)
		}
		wantStatus(t, env.verifySecondary(access, "wrong-secondary"), http.StatusConflict)
	}
	if n := env.server.secondaryLimiter.users.len(); n != 0 {
		t.Fatalf("400 and 409 responses were counted: %d records", n)
	}
	env.storeSecondaryPassword(aliceID, "mask-pass-1")
	for range secondaryFailureThreshold - 1 {
		wantForbidden(t, env.verifySecondary(access, "wrong-secondary"))
	}
	for _, send := range invalid[:3] {
		wantStatus(t, send(), http.StatusBadRequest)
	}
	wantForbidden(t, env.verifySecondary(access, "wrong-secondary"))
	wantSecondaryThrottled(t, env.verifySecondary(access, "mask-pass-1"))
	for _, send := range invalid[:3] {
		wantStatus(t, send(), http.StatusBadRequest)
	}
}

// TestSecondaryPasswordRoutesRequireBearer 确认三条接口都要求 bearer 鉴权，失败时不比较也不计数。
func TestSecondaryPasswordRoutesRequireBearer(t *testing.T) {
	env, _, _ := newSecondaryEnv(t, envOptions{})
	cases := []struct {
		method, target string
		body           any
	}{
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentPassword", alicePassword, "mask-pass-1", "mask-pass-1")},
		{"DELETE", secondaryPasswordPath, map[string]any{"currentPassword": alicePassword}},
		{"POST", verifySecondaryPath, map[string]any{"secondaryPassword": "mask-pass-1"}},
	}
	before := env.snapshotAll()
	for _, tc := range cases {
		wantGuard401(t, env.do(tc.method, tc.target, tc.body))
		wantGuard401(t, env.do(tc.method, tc.target, tc.body, bearer(env.refresh(aliceID, "alice"))...))
	}
	if after := env.snapshotAll(); after != before {
		t.Fatal("an unauthenticated request changed stored data")
	}
	if n := env.server.secondaryLimiter.users.len(); n != 0 {
		t.Fatalf("unauthenticated requests were counted: %d records", n)
	}
}

// TestUserAccount_SecondaryFailedChecksAreLogged 对应场景 “Wrong secondary password”（日志），并覆盖 wrong_password 与 throttled：每次失败或被限流恰好一条结构化警告，成功与 400 不写，日志不含任何提交的值。
func TestUserAccount_SecondaryFailedChecksAreLogged(t *testing.T) {
	capture := newCaptureHandler()
	env, access, _ := newSecondaryEnv(t, envOptions{configure: func(d *Deps) {
		d.Logger = slog.New(capture)
		d.TrustedProxies = mustProxies(t, "172.16.0.0/12")
	}})
	env.storeSecondaryPassword(aliceID, "Stored-Secret-4d2c")
	headers := append([]string{"X-Forwarded-For", "198.51.100.7"}, bearer(access)...)
	submitted := []string{"Wrong-Secondary-9e1f", "Wrong-SignIn-3b7a", "New-Value-5c8d", "Throttled-Value-1a2b", "Stored-Secret-4d2c", "Sh0rt", "Mismatch-7f6e", alicePassword}
	cases := []struct {
		method, target string
		body           any
		status         int
		reason         string
	}{
		{"POST", verifySecondaryPath, map[string]any{"secondaryPassword": submitted[0]}, http.StatusForbidden, secondaryReasonWrongSecondaryPassword},
		{"DELETE", secondaryPasswordPath, map[string]any{"currentPassword": submitted[1]}, http.StatusForbidden, secondaryReasonWrongPassword},
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentPassword", submitted[1], submitted[2], submitted[2]), http.StatusForbidden, secondaryReasonWrongPassword},
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentSecondaryPassword", submitted[0], submitted[2], submitted[2]), http.StatusForbidden, secondaryReasonWrongSecondaryPassword},
		{"POST", verifySecondaryPath, map[string]any{"secondaryPassword": submitted[0]}, http.StatusForbidden, secondaryReasonWrongSecondaryPassword},
		{"POST", verifySecondaryPath, map[string]any{"secondaryPassword": submitted[3]}, http.StatusTooManyRequests, secondaryReasonThrottled},
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentSecondaryPassword", submitted[4], submitted[2], submitted[2]), http.StatusTooManyRequests, secondaryReasonThrottled},
	}
	for _, tc := range cases {
		before := len(capture.secondaryFailures())
		wantStatus(t, env.doFrom("172.18.0.2:5000", tc.method, tc.target, tc.body, headers...), tc.status)
		records := capture.secondaryFailures()[before:]
		want := map[string]string{"user_id": aliceID, "client_ip": "198.51.100.7", "reason": tc.reason}
		if len(records) != 1 || records[0].level != slog.LevelWarn || !reflect.DeepEqual(records[0].attrs, want) {
			t.Fatalf("%s %s: records = %+v, want one WARN %v", tc.method, tc.target, records, want)
		}
	}
	env.clock.Advance(baseLoginBackoff)
	quiet := []struct {
		method, target string
		body           any
		status         int
	}{
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentPassword", alicePassword, submitted[5], submitted[5]), http.StatusBadRequest},
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentPassword", alicePassword, submitted[6], submitted[2]), http.StatusBadRequest},
		{"POST", verifySecondaryPath, map[string]any{"secondaryPassword": submitted[4]}, http.StatusOK},
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentSecondaryPassword", submitted[4], submitted[2], submitted[2]), http.StatusOK},
		{"PUT", secondaryPasswordPath, setSecondaryBody("currentPassword", alicePassword, alicePassword, alicePassword), http.StatusBadRequest},
		{"DELETE", secondaryPasswordPath, map[string]any{"currentPassword": alicePassword}, http.StatusNoContent},
	}
	for _, tc := range quiet {
		before := len(capture.secondaryFailures())
		wantStatus(t, env.doFrom("172.18.0.2:5000", tc.method, tc.target, tc.body, headers...), tc.status)
		if n := len(capture.secondaryFailures()) - before; n != 0 {
			t.Fatalf("%s %s answering %d wrote %d failure records", tc.method, tc.target, tc.status, n)
		}
	}
	out := capture.output()
	for _, value := range submitted {
		if strings.Contains(out, value) {
			t.Errorf("log output contains the submitted value %q", value)
		}
	}
	if !strings.Contains(out, `"reason":"wrong_secondary_password"`) || !strings.Contains(out, `"user_id":"`+aliceID+`"`) {
		t.Fatalf("JSON log output lacks the structured attributes: %s", out)
	}
}
