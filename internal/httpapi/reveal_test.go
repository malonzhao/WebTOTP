package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/totp"
)

// aliceOctocatID 是 legacy.db 中 alice 的另一条可解密绑定。
const aliceOctocatID = "cmx69b0kg000ky3ecbgsjtx3y"

// revealSecondaryValue 是 reveal 测试为用户设置的二级密码。
const revealSecondaryValue = "reveal-pass-1"

// revealPath 返回绑定 id 的 reveal 路径。
func revealPath(id string) string {
	return "/api/user-platforms/" + id + "/reveal"
}

// revealBody 返回携带 grant 与 purpose 的 reveal 请求体。
func revealBody(grant, purpose string) map[string]any {
	return map[string]any{"grant": grant, "purpose": purpose}
}

// reveal 以 access 对绑定 id 发送 reveal 请求。
func (e *testEnv) reveal(access, id, grant, purpose string) *response {
	e.t.Helper()
	return e.do("POST", revealPath(id), revealBody(grant, purpose), bearer(access)...)
}

// newRevealEnv 构造以 alice 登录且 alice 已设置二级密码的测试环境，返回环境与 alice 的令牌对。
func newRevealEnv(t *testing.T, opts envOptions) (*testEnv, string, string) {
	t.Helper()
	env, access, refresh := newSecondaryEnv(t, opts)
	env.storeSecondaryPassword(aliceID, revealSecondaryValue)
	return env, access, refresh
}

// verifiedGrant 以 access 校验 revealSecondaryValue 并返回得到的 reveal grant。
func (e *testEnv) verifiedGrant(access string) string {
	e.t.Helper()
	return wantRevealGrant(e.t, e, e.verifySecondary(access, revealSecondaryValue))
}

// revealAt 把假时钟设为 at，以直接签发的 reveal grant 对用户 userID 的绑定 id 做一次 copy reveal，确认 200 并返回响应体；该用户未设置二级密码时先写入一个。
func (e *testEnv) revealAt(access, userID, id string, at time.Time) map[string]any {
	e.t.Helper()
	e.clock.Set(at)
	hash := e.secondaryPasswordHash(userID)
	if hash == "" {
		hash = e.storeSecondaryPassword(userID, revealSecondaryValue)
	}
	grant, _, err := e.tokens.IssueReveal(userID, e.tokenVersion(userID), hash)
	if err != nil {
		e.t.Fatalf("issue reveal grant: %v", err)
	}
	resp := e.reveal(access, id, grant, revealPurposeCopy)
	wantStatus(e.t, resp, http.StatusOK)
	return resp.object(e.t)
}

// goldenSecret 返回 golden.json 中绑定 id 的明文 secret。
func (e *testEnv) goldenSecret(id string) string {
	e.t.Helper()
	for _, b := range e.golden.LegacyBindings {
		if b.ID == id {
			return b.Secret
		}
	}
	e.t.Fatalf("golden binding %s not found", id)
	return ""
}

// wantRevealed 断言 reveal 成功：账号名与 serverTime 时刻的 6 位验证码正确、expiresAt 是该时间步结束，card 为真时另有绑定 id、5 分钟后过期的 cardGrant，返回响应体。
func wantRevealed(t *testing.T, env *testEnv, r *response, id, account, secret string, card bool) map[string]any {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	m := r.object(t)
	keys := []string{"accountName", "token", "serverTime", "expiresAt"}
	if card {
		keys = append(keys, "cardGrant", "cardGrantExpiresAt")
	}
	if len(m) != len(keys) {
		t.Fatalf("reveal body = %s, want exactly the keys %v", r.body, keys)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Fatalf("reveal body = %s, lacks %s", r.body, k)
		}
	}
	serverTime := int64(m["serverTime"].(float64))
	code := totp.Code(secret, time.UnixMilli(serverTime))
	if m["accountName"] != account || m["token"] != code || len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		t.Fatalf("reveal body = %s, want account %q and code %s", r.body, account, code)
	}
	if int64(m["expiresAt"].(float64)) != (floorDiv(serverTime, 30000)+1)*30000 {
		t.Fatalf("expiresAt = %v for serverTime %d", m["expiresAt"], serverTime)
	}
	if !card {
		return m
	}
	cardGrant, ok := m["cardGrant"].(string)
	if !ok {
		t.Fatalf("cardGrant = %v", m["cardGrant"])
	}
	claims, err := env.tokens.VerifyGrant(cardGrant)
	if err != nil || claims.Type != auth.TypeCard || claims.BindingID != id || claims.Subject == "" {
		t.Fatalf("cardGrant claims = %+v, %v", claims, err)
	}
	want := (env.clock.now.Unix() + auth.GrantLifetimeSeconds) * 1000
	if got := int64(m["cardGrantExpiresAt"].(float64)); got != want || got != claims.ExpiresAt*1000 {
		t.Fatalf("cardGrantExpiresAt = %d, want %d", got, want)
	}
	return m
}

// wantGrantRejected 断言响应是 grant 无效的 403。
func wantGrantRejected(t *testing.T, r *response) {
	t.Helper()
	wantError(t, r, http.StatusForbidden, revealGrantInvalidMessage)
}

// revealedRecords 返回捕获到的全部 binding revealed 记录。
func (h *captureHandler) revealedRecords() []capturedRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []capturedRecord
	for _, r := range *h.records {
		if r.message == "binding revealed" {
			out = append(out, r)
		}
	}
	return out
}

// TestReveal_WithRevealGrant 对应场景 “Reveal with a reveal grant”，含时间步边界，copy 不返回 card grant。
func TestReveal_WithRevealGrant(t *testing.T) {
	env, access, _ := newRevealEnv(t, envOptions{})
	secret := env.goldenSecret(aliceSlackBindingID)
	env.clock.Set(time.UnixMilli(1796223840000))
	grant := env.verifiedGrant(access)
	for _, at := range []int64{1796223861991, 1796223870000, 1796223869999, 1796223840001, 1796223869000, 1796223868999} {
		env.clock.Set(time.UnixMilli(at))
		m := wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), aliceSlackBindingID, "alice", secret, false)
		if m["serverTime"] != float64(at) {
			t.Fatalf("serverTime = %v, want %d", m["serverTime"], at)
		}
	}
	tok := env.access(adminID, "admin")
	env.storeSecondaryPassword(adminID, revealSecondaryValue)
	env.clock.Set(referenceTime)
	id := env.createBinding(tok, githubPlatformID, "reference", "JBSWY3DPEHPK3PXP")["id"].(string)
	adminGrant := env.verifiedGrant(tok)
	resp := env.reveal(tok, id, adminGrant, revealPurposeCopy)
	wantBody(t, resp, `{"accountName":"reference","token":"324550","serverTime":1700000000000,"expiresAt":1700000010000}`)
}

// TestReveal_NoSecondaryPassword 对应场景 “No secondary password”：任何 grant 都得到 409，不返回账号名或验证码，也不计入限流。
func TestReveal_NoSecondaryPassword(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	forged, _, err := env.tokens.IssueReveal(aliceID, env.tokenVersion(aliceID), "")
	if err != nil {
		t.Fatalf("IssueReveal: %v", err)
	}
	for _, grant := range []string{forged, "not-a-grant", ""} {
		for _, purpose := range []string{revealPurposeShow, revealPurposeCopy} {
			wantSecondaryUnchanged(t, env, func() *response { return env.reveal(access, aliceSlackBindingID, grant, purpose) },
				http.StatusConflict, secondaryNotSetMessage)
		}
	}
	env.storeSecondaryPassword(aliceID, revealSecondaryValue)
	grant := env.verifiedGrant(access)
	wantStatus(t, env.clearSecondary(access, alicePassword), http.StatusNoContent)
	wantError(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeShow), http.StatusConflict, secondaryNotSetMessage)
	if logs := env.logs.String(); strings.Contains(logs, "binding revealed") {
		t.Fatalf("a rejected reveal was logged: %s", logs)
	}
}

// TestReveal_UnknownOrForeignBinding 对应场景 “Unknown or foreign binding”：两者同为 404，不签发 card grant。
func TestReveal_UnknownOrForeignBinding(t *testing.T) {
	env, access, _ := newRevealEnv(t, envOptions{})
	grant := env.verifiedGrant(access)
	for _, id := range []string{unknownID, adminOctocatID, bobUndecryptableID} {
		for _, purpose := range []string{revealPurposeShow, revealPurposeCopy} {
			wantError(t, env.reveal(access, id, grant, purpose), http.StatusNotFound, "User platform not found")
		}
	}
	wantStatus(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), http.StatusOK)
}

// TestReveal_InvalidBody 对应场景 “Invalid body”：请求体检查先于是否已设置二级密码与 grant 校验。
func TestReveal_InvalidBody(t *testing.T) {
	env, access, _ := newSecondaryEnv(t, envOptions{})
	env.storeSecondaryPassword(aliceID, revealSecondaryValue)
	grant := env.verifiedGrant(access)
	quoted := string(mustJSON(t, grant))
	cases := []struct {
		body any
		want []string
	}{
		{nil, []string{revealGrantTypeMessage, revealPurposeMessage}},
		{rawBody{"application/json", `{}`}, []string{revealGrantTypeMessage, revealPurposeMessage}},
		{rawBody{"application/json", `[]`}, []string{revealGrantTypeMessage, revealPurposeMessage}},
		{rawBody{"application/json", `{"purpose":"copy"}`}, []string{revealGrantTypeMessage}},
		{rawBody{"application/json", `{"grant":5,"purpose":"copy"}`}, []string{revealGrantTypeMessage}},
		{rawBody{"application/json", `{"grant":null,"purpose":"show"}`}, []string{revealGrantTypeMessage}},
		{rawBody{"application/json", `{"grant":[` + quoted + `],"purpose":"show"}`}, []string{revealGrantTypeMessage}},
		{rawBody{"application/json", `{"grant":` + quoted + `}`}, []string{revealPurposeMessage}},
		{rawBody{"application/json", `{"grant":` + quoted + `,"purpose":"SHOW"}`}, []string{revealPurposeMessage}},
		{rawBody{"application/json", `{"grant":` + quoted + `,"purpose":"edit"}`}, []string{revealPurposeMessage}},
		{rawBody{"application/json", `{"grant":` + quoted + `,"purpose":1}`}, []string{revealPurposeMessage}},
		{rawBody{"application/json", `{"grant":` + quoted + `,"purpose":null}`}, []string{revealPurposeMessage}},
		{rawBody{"application/json", `{"grant":` + quoted + `,"purpose":"copy","bindingId":"x"}`}, []string{"property bindingId should not exist"}},
		{rawBody{"application/json", `{"z":1,"grant":` + quoted + `,"purpose":"copy","1":2}`}, []string{"property 1 should not exist", "property z should not exist"}},
		{rawBody{"application/json", `{"grant":7,"purpose":"peek","extra":true}`}, []string{"property extra should not exist", revealGrantTypeMessage, revealPurposeMessage}},
	}
	for _, set := range []bool{true, false} {
		if !set {
			env.exec(`UPDATE "users" SET "secondaryPassword" = NULL WHERE "id" = ?`, aliceID)
		}
		for _, tc := range cases {
			wantValidation(t, env.do("POST", revealPath(aliceSlackBindingID), tc.body, bearer(access)...), tc.want...)
		}
		wantError(t, env.do("POST", revealPath(aliceSlackBindingID), rawBody{"text/plain", `{"grant":` + quoted + `,"purpose":"copy"}`}, bearer(access)...),
			http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	}
	if logs := env.logs.String(); strings.Contains(logs, "binding revealed") {
		t.Fatalf("a rejected reveal was logged: %s", logs)
	}
}

// TestReveal_RequiresBearer 确认 reveal 要求 bearer 访问令牌，鉴权失败时不返回任何明文。
func TestReveal_RequiresBearer(t *testing.T) {
	env, access, refresh := newRevealEnv(t, envOptions{})
	grant := env.verifiedGrant(access)
	body := revealBody(grant, revealPurposeCopy)
	wantGuard401(t, env.do("POST", revealPath(aliceSlackBindingID), body))
	wantGuard401(t, env.do("POST", revealPath(aliceSlackBindingID), body, bearer(refresh)...))
	wantGuard401(t, env.do("POST", revealPath(aliceSlackBindingID), body, bearer(grant)...))
}

// TestReveal_CardGrantOutlivesWindow 对应场景 “Card grant outlives the window”。
func TestReveal_CardGrantOutlivesWindow(t *testing.T) {
	env, access, _ := newRevealEnv(t, envOptions{})
	secret := env.goldenSecret(aliceSlackBindingID)
	grant := env.verifiedGrant(access)
	env.clock.Advance(4 * time.Minute)
	shown := wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, grant, revealPurposeShow), aliceSlackBindingID, "alice", secret, true)
	card := shown["cardGrant"].(string)
	env.clock.Advance(3 * time.Minute)
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeShow))
	m := wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, card, revealPurposeShow), aliceSlackBindingID, "alice", secret, false)
	if m["serverTime"] != float64(env.clock.now.UnixMilli()) {
		t.Fatalf("serverTime = %v, want the current time", m["serverTime"])
	}
	wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, card, revealPurposeCopy), aliceSlackBindingID, "alice", secret, false)
}

// TestReveal_CardGrantForAnotherBinding 对应场景 “Card grant for another binding”：自己的其他绑定、他人的绑定与不存在的 id 都是 403。
func TestReveal_CardGrantForAnotherBinding(t *testing.T) {
	env, access, _ := newRevealEnv(t, envOptions{})
	grant := env.verifiedGrant(access)
	card := wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, grant, revealPurposeShow), aliceSlackBindingID, "alice",
		env.goldenSecret(aliceSlackBindingID), true)["cardGrant"].(string)
	for _, id := range []string{aliceOctocatID, adminOctocatID, unknownID} {
		for _, purpose := range []string{revealPurposeShow, revealPurposeCopy} {
			wantGrantRejected(t, env.reveal(access, id, card, purpose))
		}
	}
	wantRevealed(t, env, env.reveal(access, aliceOctocatID, grant, revealPurposeCopy), aliceOctocatID, "octocat", env.goldenSecret(aliceOctocatID), false)
}

// TestReveal_CardGrantNoExtension 对应场景 “No extension”：card grant 不换出新的 card grant，签发 5 分钟后失效。
func TestReveal_CardGrantNoExtension(t *testing.T) {
	env, access, _ := newRevealEnv(t, envOptions{})
	secret := env.goldenSecret(aliceSlackBindingID)
	grant := env.verifiedGrant(access)
	env.clock.Advance(time.Minute)
	card := wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, grant, revealPurposeShow), aliceSlackBindingID, "alice", secret, true)["cardGrant"].(string)
	issued := env.clock.now
	wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), aliceSlackBindingID, "alice", secret, false)
	for _, offset := range []time.Duration{0, 2 * time.Minute, 4*time.Minute + 59*time.Second} {
		env.clock.Set(issued.Add(offset))
		wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, card, revealPurposeShow), aliceSlackBindingID, "alice", secret, false)
	}
	env.clock.Set(issued.Truncate(time.Second).Add(5 * time.Minute))
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, card, revealPurposeShow))
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, card, revealPurposeCopy))
}

// TestReveal_ExpiredGrant 对应场景 “Expired grant”。
func TestReveal_ExpiredGrant(t *testing.T) {
	env, access, _ := newRevealEnv(t, envOptions{start: time.Date(2026, 12, 2, 15, 4, 22, 0, time.UTC)})
	verified := env.clock.now
	grant := env.verifiedGrant(access)
	env.clock.Set(verified.Add(4*time.Minute + 59*time.Second))
	wantStatus(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), http.StatusOK)
	for _, after := range []time.Duration{5 * time.Minute, 5*time.Minute + time.Second, 20 * time.Minute} {
		env.clock.Set(verified.Add(after))
		for _, purpose := range []string{revealPurposeShow, revealPurposeCopy} {
			wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, grant, purpose))
		}
	}
}

// TestReveal_SecondaryPasswordChanged 对应场景 “Secondary password changed”，含以同一值重设、清除后重设。
func TestReveal_SecondaryPasswordChanged(t *testing.T) {
	env, access, _ := newRevealEnv(t, envOptions{})
	grant := env.verifiedGrant(access)
	card := wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, grant, revealPurposeShow), aliceSlackBindingID, "alice",
		env.goldenSecret(aliceSlackBindingID), true)["cardGrant"].(string)
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", revealSecondaryValue, "changed-pass-1", "changed-pass-1")))
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy))
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, card, revealPurposeShow))

	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentSecondaryPassword", "changed-pass-1", revealSecondaryValue, revealSecondaryValue)))
	grant = env.verifiedGrant(access)
	wantStatus(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), http.StatusOK)
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, revealSecondaryValue, revealSecondaryValue)))
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy))

	grant = env.verifiedGrant(access)
	wantStatus(t, env.clearSecondary(access, alicePassword), http.StatusNoContent)
	wantSecondaryUpdated(t, env.putSecondary(access, setSecondaryBody("currentPassword", alicePassword, revealSecondaryValue, revealSecondaryValue)))
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy))
	wantStatus(t, env.reveal(access, aliceSlackBindingID, env.verifiedGrant(access), revealPurposeCopy), http.StatusOK)
}

// TestReveal_SignedOut 对应场景 “Signed out”，并确认修改登录密码同样撤销 grant、刷新令牌不撤销 grant。
func TestReveal_SignedOut(t *testing.T) {
	env, access, refresh := newRevealEnv(t, envOptions{})
	grant := env.verifiedGrant(access)
	card := wantRevealed(t, env, env.reveal(access, aliceSlackBindingID, grant, revealPurposeShow), aliceSlackBindingID, "alice",
		env.goldenSecret(aliceSlackBindingID), true)["cardGrant"].(string)

	resp := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh})
	wantStatus(t, resp, http.StatusOK)
	access, refresh = resp.object(t)["accessToken"].(string), resp.object(t)["refreshToken"].(string)
	wantStatus(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), http.StatusOK)
	wantStatus(t, env.reveal(access, aliceSlackBindingID, card, revealPurposeShow), http.StatusOK)

	wantStatus(t, env.do("POST", "/api/auth/logout", map[string]any{"refreshToken": refresh}), http.StatusOK)
	access, _ = env.login("alice", alicePassword)
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy))
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, card, revealPurposeShow))

	grant = env.verifiedGrant(access)
	wantStatus(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), http.StatusOK)
	resp = env.do("PATCH", "/api/users/password", map[string]any{
		"currentPassword": alicePassword, "newPassword": "alice-pass-2", "confirmPassword": "alice-pass-2",
	}, bearer(access)...)
	wantStatus(t, resp, http.StatusOK)
	access = resp.object(t)["accessToken"].(string)
	wantGrantRejected(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy))
	wantStatus(t, env.reveal(access, aliceSlackBindingID, env.verifiedGrant(access), revealPurposeCopy), http.StatusOK)
}

// TestReveal_ForgedOrForeignGrant 对应场景 “Forged or foreign grant”：每种无效 grant 都是 403，重复超过 5 次也不影响二级密码校验的限流。
func TestReveal_ForgedOrForeignGrant(t *testing.T) {
	env, access, refresh := newRevealEnv(t, envOptions{})
	hash := env.secondaryPasswordHash(aliceID)
	version := env.tokenVersion(aliceID)
	grant := env.verifiedGrant(access)
	adminAccess := env.access(adminID, "admin")
	env.storeSecondaryPassword(adminID, revealSecondaryValue)
	adminGrant := env.verifiedGrant(adminAccess)
	adminCard := wantRevealed(t, env, env.reveal(adminAccess, adminOctocatID, adminGrant, revealPurposeShow), adminOctocatID, "octocat",
		env.goldenSecret(adminOctocatID), true)["cardGrant"].(string)
	issue := func(f func() (string, auth.Grant, error)) string {
		t.Helper()
		token, _, err := f()
		if err != nil {
			t.Fatalf("issue: %v", err)
		}
		return token
	}
	parts := strings.Split(grant, ".")
	var payload map[string]any
	if err := json.Unmarshal(mustDecode(t, parts[1]), &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	payload["exp"] = payload["exp"].(float64) + 3600
	extended := base64.RawURLEncoding.EncodeToString(mustJSON(t, payload))
	forged := map[string]string{
		"extended expiry":    parts[0] + "." + extended + "." + parts[2],
		"bad signature":      parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2])),
		"truncated":          grant[:len(grant)-2],
		"garbage":            "not-a-grant",
		"empty":              "",
		"access token":       access,
		"refresh token":      refresh,
		"other user's grant": adminGrant,
		"other user's card":  adminCard,
		"stale session":      issue(func() (string, auth.Grant, error) { return env.tokens.IssueReveal(aliceID, version-1, hash) }),
		"other password":     issue(func() (string, auth.Grant, error) { return env.tokens.IssueReveal(aliceID, version, hash+"x") }),
		"other user as sub":  issue(func() (string, auth.Grant, error) { return env.tokens.IssueReveal(adminID, version, hash) }),
		"card of foreign bid": issue(func() (string, auth.Grant, error) {
			return env.tokens.IssueCard(aliceID, version, hash, adminOctocatID)
		}),
		"card of unknown bid": issue(func() (string, auth.Grant, error) { return env.tokens.IssueCard(aliceID, version, hash, unknownID) }),
		"refresh-signed grant": issue(func() (string, auth.Grant, error) {
			refreshSigner := auth.NewTokens(auth.TokenConfig{AccessSecret: env.golden.Config.JWTRefreshSecret, Now: env.clock.Now})
			return refreshSigner.IssueReveal(aliceID, version, hash)
		}),
	}
	for round := range 2 {
		for name, bad := range forged {
			for _, purpose := range []string{revealPurposeShow, revealPurposeCopy} {
				resp := env.reveal(access, aliceSlackBindingID, bad, purpose)
				if resp.status != http.StatusForbidden || !strings.Contains(string(resp.body), revealGrantInvalidMessage) {
					t.Fatalf("round %d, %s: %d %s", round, name, resp.status, resp.body)
				}
			}
		}
	}
	wantGrantRejected(t, env.reveal(access, adminOctocatID, adminCard, revealPurposeCopy))
	if n := env.server.secondaryLimiter.users.len(); n != 0 {
		t.Fatalf("rejected grants were counted by the secondary limiter: %d records", n)
	}
	wantForbidden(t, env.verifySecondary(access, "wrong-secondary"))
	env.verifiedGrant(access)
	wantStatus(t, env.reveal(access, aliceSlackBindingID, grant, revealPurposeCopy), http.StatusOK)
}

// mustDecode 解码无填充 base64url 文本。
func mustDecode(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode %q: %v", s, err)
	}
	return b
}

// TestReveal_Logged 对应场景 “Copy is logged”：每次成功 reveal 恰好一条 info 记录，失败不写，日志不含账号名、验证码或 grant。
func TestReveal_Logged(t *testing.T) {
	capture := newCaptureHandler()
	env, access, _ := newRevealEnv(t, envOptions{configure: func(d *Deps) {
		d.Logger = slog.New(capture)
		d.TrustedProxies = mustProxies(t, "172.16.0.0/12")
	}})
	const account = "Reveal-Account-7c3e@example.com"
	enc, err := env.box.Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES ('crevealed', ?, ?, ?, ?, 0, 0)`,
		aliceID, githubPlatformID, account, enc)
	env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES ('cgarbage', ?, ?, 'Garbage-Account-3f1d', 'not-a-ciphertext', 0, 0)`,
		aliceID, githubPlatformID)
	headers := append([]string{"X-Forwarded-For", "198.51.100.7"}, bearer(access)...)
	send := func(id string, body any) *response {
		t.Helper()
		return env.doFrom("172.18.0.2:5000", "POST", revealPath(id), body, headers...)
	}
	grant := wantRevealGrant(t, env, env.doFrom("172.18.0.2:5000", "POST", verifySecondaryPath, map[string]any{"secondaryPassword": revealSecondaryValue}, headers...))
	secrets := []string{grant}
	var codes []string
	succeed := func(body map[string]any, purpose string, card bool) map[string]any {
		t.Helper()
		before := len(capture.revealedRecords())
		m := wantRevealed(t, env, send("crevealed", body), "crevealed", account, "JBSWY3DPEHPK3PXP", card)
		codes = append(codes, m["token"].(string))
		records := capture.revealedRecords()[before:]
		want := map[string]string{"user_id": aliceID, "binding_id": "crevealed", "purpose": purpose, "client_ip": "198.51.100.7"}
		if len(records) != 1 || records[0].level != slog.LevelInfo || !reflect.DeepEqual(records[0].attrs, want) {
			t.Fatalf("records = %+v, want one INFO %v", records, want)
		}
		return m
	}
	succeed(revealBody(grant, revealPurposeCopy), revealPurposeCopy, false)
	card := succeed(revealBody(grant, revealPurposeShow), revealPurposeShow, true)["cardGrant"].(string)
	secrets = append(secrets, card)
	env.clock.Advance(30 * time.Second)
	succeed(revealBody(card, revealPurposeShow), revealPurposeShow, false)

	failures := []struct {
		id     string
		body   any
		status int
	}{
		{"crevealed", revealBody("not-a-grant", revealPurposeCopy), http.StatusForbidden},
		{aliceSlackBindingID, revealBody(card, revealPurposeCopy), http.StatusForbidden},
		{unknownID, revealBody(grant, revealPurposeCopy), http.StatusNotFound},
		{"crevealed", map[string]any{"grant": grant}, http.StatusBadRequest},
		{"cgarbage", revealBody(grant, revealPurposeCopy), http.StatusInternalServerError},
	}
	for _, tc := range failures {
		before := len(capture.revealedRecords())
		wantStatus(t, send(tc.id, tc.body), tc.status)
		if n := len(capture.revealedRecords()) - before; n != 0 {
			t.Fatalf("%s answering %d wrote %d reveal records", tc.id, tc.status, n)
		}
	}
	capture.mu.Lock()
	records := append([]capturedRecord(nil), *capture.records...)
	capture.mu.Unlock()
	var decryptWarnings int
	for _, r := range records {
		if r.message == "binding secret cannot be decrypted" && r.level == slog.LevelWarn && r.attrs["binding_id"] == "cgarbage" {
			decryptWarnings++
		}
		for _, v := range append([]string{r.message}, valuesOf(r.attrs)...) {
			for _, code := range codes {
				if strings.Contains(v, code) {
					t.Errorf("record %+v contains a revealed code", r)
				}
			}
		}
	}
	if decryptWarnings != 1 {
		t.Fatalf("%d decryption warnings for cgarbage, want 1", decryptWarnings)
	}
	out := capture.output()
	for _, s := range append(secrets, account, "Garbage-Account-3f1d", "JBSWY3DPEHPK3PXP", revealSecondaryValue) {
		if strings.Contains(out, s) {
			t.Errorf("log output contains %q", s)
		}
	}
	withoutTimes := regexp.MustCompile(`"time":"[^"]*"`).ReplaceAllString(out, "")
	for _, code := range codes {
		if strings.Contains(withoutTimes, code) {
			t.Errorf("log output contains the revealed code %s", code)
		}
	}
	if !strings.Contains(out, `"msg":"binding revealed"`) || !strings.Contains(out, `"purpose":"copy"`) || !strings.Contains(out, `"client_ip":"198.51.100.7"`) {
		t.Fatalf("JSON log output lacks the structured reveal entries: %s", out)
	}
}

// valuesOf 返回属性表中的全部值。
func valuesOf(attrs map[string]string) []string {
	out := make([]string, 0, len(attrs))
	for _, v := range attrs {
		out = append(out, v)
	}
	return out
}

// TestReveal_SecretCannotBeDecrypted 确认 reveal 遇到无法解密的 secret 时返回不含细节的 500，并像批量验证码一样记一条警告。
func TestReveal_SecretCannotBeDecrypted(t *testing.T) {
	env := newEnv(t, envOptions{})
	bob := env.access(bobID, "bob")
	env.storeSecondaryPassword(bobID, revealSecondaryValue)
	env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES ('cgarbage', ?, ?, 'garbage', 'not-a-ciphertext', 0, 0)`, bobID, githubPlatformID)
	grant := env.verifiedGrant(bob)
	for _, id := range []string{bobUndecryptableID, "cgarbage"} {
		for _, purpose := range []string{revealPurposeShow, revealPurposeCopy} {
			resp := env.reveal(bob, id, grant, purpose)
			wantStatus(t, resp, http.StatusInternalServerError)
			if string(resp.body) != `{"statusCode":500,"message":"Internal server error"}` {
				t.Fatalf("%s: body = %s", id, resp.body)
			}
		}
	}
	logs := env.logs.String()
	for _, id := range []string{"cgarbage", bobUndecryptableID} {
		if !regexp.MustCompile(`level=WARN msg="binding secret cannot be decrypted" binding_id=` + id + ` `).MatchString(logs) {
			t.Errorf("no warning for %s in logs: %s", id, logs)
		}
	}
	if strings.Contains(logs, "binding revealed") || strings.Contains(logs, "level=ERROR") || strings.Contains(logs, env.golden.Config.EncryptionKey) {
		t.Fatalf("logs = %s", logs)
	}
}
