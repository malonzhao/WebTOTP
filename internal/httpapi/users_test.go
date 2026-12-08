package httpapi

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// TestUserAccount_ProfileOfSignedInUser 对应场景 “Profile of the signed-in user”。
func TestUserAccount_ProfileOfSignedInUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	resp := env.do("GET", "/api/users/profile", nil, bearer(env.access(aliceID, "alice"))...)
	wantStatus(t, resp, http.StatusOK)
	wantBody(t, resp, `{"id":"`+aliceID+`","username":"alice","isActive":true,"hasSecondaryPassword":false,"createdAt":"2026-12-02T15:04:13.548Z","updatedAt":"2026-12-02T15:04:15.501Z"}`)
}

// TestUserAccount_ProfileHidesSecrets 对应场景 “Secrets are not exposed”：设置了二级密码的用户的资料中不含任何哈希或刷新令牌。
func TestUserAccount_ProfileHidesSecrets(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, _ := env.login("admin", "admin123")
	hash := env.storeSecondaryPassword(adminID, "admin-secondary")
	resp := env.do("GET", "/api/users/profile", nil, bearer(access)...)
	m := resp.object(t)
	for _, k := range []string{"password", "secondaryPassword", "refreshToken"} {
		if _, ok := m[k]; ok {
			t.Fatalf("profile exposes %s", k)
		}
	}
	if len(m) != 6 || m["hasSecondaryPassword"] != true {
		t.Fatalf("profile keys = %v", m)
	}
	if strings.Contains(string(resp.body), hash) || strings.Contains(string(resp.body), env.passwordHash(adminID)) {
		t.Fatalf("profile body contains a password hash: %s", resp.body)
	}
}

// changePasswordBody 返回修改密码的请求体。
func changePasswordBody(current, next, confirm string) map[string]any {
	return map[string]any{"currentPassword": current, "newPassword": next, "confirmPassword": confirm}
}

// passwordChangeResponsePattern 匹配依次只含 message、accessToken、refreshToken 的修改密码成功响应体。
var passwordChangeResponsePattern = regexp.MustCompile(`^\{"message":"Password updated successfully","accessToken":"([^"]+)","refreshToken":"([^"]+)"\}$`)

// wantPasswordChanged 断言修改密码成功并返回新的令牌对。
func wantPasswordChanged(t *testing.T, resp *response) (string, string) {
	t.Helper()
	wantStatus(t, resp, http.StatusOK)
	m := passwordChangeResponsePattern.FindStringSubmatch(string(resp.body))
	if m == nil {
		t.Fatalf("body = %s, want message, accessToken, and refreshToken in that order", resp.body)
	}
	if ct := resp.header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	return m[1], m[2]
}

// sessionState 是一位用户的密码哈希、会话版本与存储的刷新令牌。
type sessionState struct {
	passwordHash string
	version      int64
	refreshToken string
}

// sessionStateOf 读取某用户当前的 sessionState。
func (e *testEnv) sessionStateOf(userID string) sessionState {
	e.t.Helper()
	s := sessionState{passwordHash: e.passwordHash(userID), version: e.tokenVersion(userID)}
	if stored := e.storedRefreshToken(userID); stored != nil {
		s.refreshToken = *stored
	}
	return s
}

// TestUserAccount_PasswordSuccessfulChange 对应 “Change password” 下的场景 “Successful change”。
func TestUserAccount_PasswordSuccessfulChange(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, _ := env.login("alice", "alice-pass-1")
	before := env.sessionStateOf(aliceID)
	newAccess, newRefresh := wantPasswordChanged(t, env.do("PATCH", "/api/users/password",
		changePasswordBody("alice-pass-1", "new-secret", "new-secret"), bearer(access)...))
	after := env.sessionStateOf(aliceID)
	if after.passwordHash == before.passwordHash || after.version != before.version+1 {
		t.Fatalf("stored state %+v -> %+v, want a new hash and the next version", before, after)
	}
	env.wantStoredRefreshToken(aliceID, newRefresh)
	for _, tok := range []string{newAccess, newRefresh} {
		c := tokenClaims(t, tok)
		if c["sub"] != aliceID || c["sv"] != float64(after.version) {
			t.Fatalf("claims = %v, want sub %s and sv %d", c, aliceID, after.version)
		}
	}
	env.login("alice", "new-secret")
	wantError(t, env.do("POST", "/api/auth/login", map[string]any{"username": "alice", "password": "alice-pass-1"}),
		http.StatusUnauthorized, "Invalid username or password")
}

// TestUserAccount_PasswordOtherSessionsEnd 对应场景 “Other sessions end”：改密前签发的访问令牌与刷新令牌都返回 401，包括发起改密的那一对。
func TestUserAccount_PasswordOtherSessionsEnd(t *testing.T) {
	env := newEnv(t, envOptions{})
	otherAccess, otherRefresh := env.login("alice", "alice-pass-1")
	ownAccess, ownRefresh := env.login("alice", "alice-pass-1")
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(otherAccess)...), http.StatusOK)
	wantPasswordChanged(t, env.do("PATCH", "/api/users/password",
		changePasswordBody("alice-pass-1", "new-secret", "new-secret"), bearer(ownAccess)...))
	for _, tok := range []string{otherAccess, ownAccess} {
		for _, target := range []string{"/api/users/profile", "/api/platforms", "/api/user-platforms"} {
			wantGuard401(t, env.do("GET", target, nil, bearer(tok)...))
		}
	}
	for _, tok := range []string{otherRefresh, ownRefresh} {
		env.wantRefreshRejected(tok)
	}
}

// TestUserAccount_PasswordReturnedTokensUsable 对应场景 “Returned tokens are usable”。
func TestUserAccount_PasswordReturnedTokensUsable(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, _ := env.login("alice", "alice-pass-1")
	newAccess, newRefresh := wantPasswordChanged(t, env.do("PATCH", "/api/users/password",
		changePasswordBody("alice-pass-1", "new-secret", "new-secret"), bearer(access)...))
	for _, target := range []string{"/api/users/profile", "/api/platforms", "/api/user-platforms"} {
		wantStatus(t, env.do("GET", target, nil, bearer(newAccess)...), http.StatusOK)
	}
	resp := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": newRefresh})
	wantStatus(t, resp, http.StatusOK)
	rotated := resp.object(t)
	env.wantStoredRefreshToken(aliceID, rotated["refreshToken"].(string))
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(rotated["accessToken"].(string))...), http.StatusOK)
}

// wantPasswordRejectedWithoutChange 断言修改密码以给定状态与消息失败，且密码、会话版本、存储的刷新令牌与现有会话都不变。
func wantPasswordRejectedWithoutChange(t *testing.T, env *testEnv, body map[string]any, status int, message string) {
	t.Helper()
	access, refresh := env.login("alice", "alice-pass-1")
	before := env.sessionStateOf(aliceID)
	snapshot := env.snapshotAll()
	wantError(t, env.do("PATCH", "/api/users/password", body, bearer(access)...), status, message)
	if after := env.sessionStateOf(aliceID); after != before {
		t.Fatalf("stored state %+v -> %+v", before, after)
	}
	if after := env.snapshotAll(); after != snapshot {
		t.Fatalf("stored data changed")
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
	wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), http.StatusOK)
}

// TestUserAccount_PasswordConfirmationMismatch 对应场景 “Confirmation does not match”。
func TestUserAccount_PasswordConfirmationMismatch(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantPasswordRejectedWithoutChange(t, env, changePasswordBody("alice-pass-1", "weakpassword", "weakpassword2"),
		http.StatusBadRequest, "Password is too weak")
	wantPasswordRejectedWithoutChange(t, env, changePasswordBody("wrong", "a", "b"),
		http.StatusBadRequest, "Password is too weak")
}

// TestUserAccount_PasswordWrongCurrent 对应场景 “Wrong current password”。
func TestUserAccount_PasswordWrongCurrent(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantPasswordRejectedWithoutChange(t, env, changePasswordBody("wrong-pass", "weakpassword", "weakpassword"),
		http.StatusUnauthorized, "Invalid current password")
	wantPasswordRejectedWithoutChange(t, env, changePasswordBody("", "", ""),
		http.StatusUnauthorized, "Invalid current password")
}

// TestUserAccount_PasswordSameAsCurrent 对应场景 “New password equals current password”。
func TestUserAccount_PasswordSameAsCurrent(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantPasswordRejectedWithoutChange(t, env, changePasswordBody("alice-pass-1", "alice-pass-1", "alice-pass-1"),
		http.StatusBadRequest, "Password is too weak")
}

// TestPasswordChangeLosingSessionRace 确认改密的条件写未命中（会话已被并发的改密或登出结束）时返回无效令牌的 401 且不改库。
func TestPasswordChangeLosingSessionRace(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, refresh := env.login("alice", "alice-pass-1")
	env.exec(`CREATE TRIGGER "skip_password_change" BEFORE UPDATE OF "password" ON "users" BEGIN SELECT RAISE(IGNORE); END`)
	before := env.snapshotAll()
	resp := env.do("PATCH", "/api/users/password", changePasswordBody("alice-pass-1", "new-secret", "new-secret"), bearer(access)...)
	wantBody(t, resp, invalidTokenBody)
	wantStatus(t, resp, http.StatusUnauthorized)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a password change that lost the race changed stored data")
	}
	env.wantStoredRefreshToken(aliceID, refresh)
	resp = env.do("PATCH", "/api/users/password", changePasswordBody("alice-pass-1", "new-secret", "new-secret"),
		append(bearer(access), "Accept-Language", "zh-CN")...)
	wantBody(t, resp, `{"message":"无效的令牌","error":"Unauthorized","statusCode":401}`)
}

// TestPasswordChangeConcurrentOnlyOneWins 确认用同一会话并发改密时只有一个请求成功，其余返回 401，库中是成功者的密码与刷新令牌。
func TestPasswordChangeConcurrentOnlyOneWins(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, _ := env.login("alice", "alice-pass-1")
	const n = 6
	results := make([]*response, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			body := changePasswordBody("alice-pass-1", fmt.Sprintf("new-secret-%d", i), fmt.Sprintf("new-secret-%d", i))
			results[i] = serve(t, env.handler, "PATCH", "/api/users/password", body, bearer(access)...)
		}()
	}
	close(start)
	wg.Wait()
	winner := -1
	var winnerRefresh string
	for i, resp := range results {
		switch resp.status {
		case http.StatusOK:
			if winner >= 0 {
				t.Fatalf("requests %d and %d both changed the password", winner, i)
			}
			winner = i
			_, winnerRefresh = wantPasswordChanged(t, resp)
		case http.StatusUnauthorized:
			if b := string(resp.body); b != invalidTokenBody && b != `{"message":"Unauthorized","statusCode":401}` {
				t.Errorf("request %d: body = %s", i, b)
			}
		default:
			t.Errorf("request %d: status %d, body %s", i, resp.status, resp.body)
		}
	}
	if winner < 0 {
		t.Fatalf("no password change succeeded")
	}
	if v := env.tokenVersion(aliceID); v != 1 {
		t.Fatalf("tokenVersion = %d, want 1", v)
	}
	env.wantStoredRefreshToken(aliceID, winnerRefresh)
	env.login("alice", fmt.Sprintf("new-secret-%d", winner))
}

// TestAPIConventions_WeakPasswordAccepted 对应场景 “Password that does not meet a strength rule”。
func TestAPIConventions_WeakPasswordAccepted(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(aliceID, "alice")
	for i, next := range []string{"weakpassword", "a", ""} {
		current := []string{"alice-pass-1", "weakpassword", "a"}[i]
		tok, _ = wantPasswordChanged(t, env.do("PATCH", "/api/users/password", changePasswordBody(current, next, next), bearer(tok)...))
	}
	env.login("alice", "")
}

// TestAPIConventions_LoginWithShortPassword 对应场景 “Login with a short password”。
func TestAPIConventions_LoginWithShortPassword(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.login("bob", "short1")
}

// TestUserAccount_PasswordValidation 确认密码接口的必填字段缺失或类型不对时返回 400 且不改库。
func TestUserAccount_PasswordValidation(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(aliceID, "alice")
	before := env.snapshot("users")
	wantValidation(t, env.do("PATCH", "/api/users/password", map[string]any{}, bearer(tok)...),
		"Current password must be a string", "New password must be a string", "Confirm password must be a string")
	wantValidation(t, env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": 12345, "newPassword": "anotherpass", "confirmPassword": "anotherpass"}, bearer(tok)...),
		"Current password must be a string")
	wantValidation(t, env.do("PATCH", "/api/users/password",
		map[string]any{"currentPassword": "alice-pass-1", "newPassword": nil, "confirmPassword": true}, bearer(tok)...),
		"New password must be a string", "Confirm password must be a string")
	wantValidation(t, env.do("PATCH", "/api/users/password", nil, bearer(tok)...),
		"Current password must be a string", "New password must be a string", "Confirm password must be a string")
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}

// TestUserAccount_UsernameSuccessfulChange 对应 “Change username” 下的场景 “Successful change”。
func TestUserAccount_UsernameSuccessfulChange(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	wantBody(t, env.do("PATCH", "/api/users/username", map[string]any{"username": "root admin!"}, bearer(tok)...),
		`{"message":"Username updated successfully"}`)
	if got := env.do("GET", "/api/users/profile", nil, bearer(tok)...).object(t)["username"]; got != "root admin!" {
		t.Fatalf("profile username = %v", got)
	}
	env.login("root admin!", "admin123")
	wantStatus(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"}), http.StatusUnauthorized)
	wantStatus(t, env.do("PATCH", "/api/users/username", map[string]any{"username": ""}, bearer(tok)...), http.StatusOK)
	if got := env.do("GET", "/api/users/profile", nil, bearer(tok)...).object(t)["username"]; got != "" {
		t.Fatalf("profile username = %v", got)
	}
}

// TestUserAccount_UsernameHeldByAnotherUser 对应场景 “Username held by another user”。
func TestUserAccount_UsernameHeldByAnotherUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshot("users")
	tok := env.access(adminID, "admin")
	for _, name := range []string{"alice", "carol"} {
		wantError(t, env.do("PATCH", "/api/users/username", map[string]any{"username": name}, bearer(tok)...),
			http.StatusConflict, "Username already exists")
	}
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}

// TestUserAccount_UsernameResubmitCurrent 对应场景 “Resubmitting the current username”。
func TestUserAccount_UsernameResubmitCurrent(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantBody(t, env.do("PATCH", "/api/users/username", map[string]any{"username": "admin"}, bearer(env.access(adminID, "admin"))...),
		`{"message":"Username updated successfully"}`)
}

// TestUserAccount_UsernameValidation 确认用户名接口的字段缺失或类型不对时返回 400 且不改库。
func TestUserAccount_UsernameValidation(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshot("users")
	for _, body := range []any{map[string]any{}, map[string]any{"username": 123}, map[string]any{"username": nil}, nil, []any{"x"}} {
		wantValidation(t, env.do("PATCH", "/api/users/username", body, bearer(tok)...), "Username must be a string")
	}
	if after := env.snapshot("users"); after != before {
		t.Fatalf("stored users changed")
	}
}
