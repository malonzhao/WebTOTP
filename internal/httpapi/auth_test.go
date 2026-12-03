package httpapi

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/apps/api/internal/auth"
	"github.com/malonzhao/WebTOTP/apps/api/internal/config"
)

// invalidTokenBody 是英文的刷新令牌无效响应体。
const invalidTokenBody = `{"message":"Invalid token","error":"Unauthorized","statusCode":401}`

// TestUserAuth_ValidCredentials 对应场景 “Valid credentials”。
func TestUserAuth_ValidCredentials(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, refresh := env.login("admin", "admin123")
	if access == "" || refresh == "" {
		t.Fatalf("empty tokens")
	}
	if got := env.storedRefreshToken(adminID); got == nil || *got != refresh {
		t.Fatalf("stored refresh token = %v, want the issued one", got)
	}
	claims := tokenClaims(t, access)
	if claims["sub"] != adminID || claims["username"] != "admin" {
		t.Fatalf("claims = %v", claims)
	}
	if _, err := env.tokens.VerifyAccess(access); err != nil {
		t.Fatalf("access token does not verify: %v", err)
	}
	if _, err := env.tokens.VerifyRefresh(refresh); err != nil {
		t.Fatalf("refresh token does not verify: %v", err)
	}
}

// TestUserAuth_WrongPasswordOrUnknownUser 对应场景 “Wrong password or unknown user”。
func TestUserAuth_WrongPasswordOrUnknownUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshotAll()
	cases := []map[string]any{
		{"username": "admin", "password": "wrong-password"},
		{"username": "nobody", "password": "whatever-pass"},
		{"username": "", "password": ""},
		{"username": "ADMIN", "password": "admin123"},
	}
	for _, body := range cases {
		wantError(t, env.do("POST", "/api/auth/login", body), http.StatusUnauthorized, "Invalid username or password")
	}
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a failed login changed stored data")
	}
}

// TestUserAuth_LoginDisabledUser 对应 “Login with username and password” 下的场景 “Disabled user”。
func TestUserAuth_LoginDisabledUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.storedRefreshToken(carolID)
	wantError(t, env.do("POST", "/api/auth/login", map[string]any{"username": "carol", "password": "carol-pass-1"}),
		http.StatusUnauthorized, "Invalid username or password")
	after := env.storedRefreshToken(carolID)
	if before == nil || after == nil || *before != *after {
		t.Fatalf("stored refresh token changed: %v -> %v", before, after)
	}
}

// TestUserAuth_EarlierRefreshTokenSuperseded 对应场景 “Earlier refresh token is superseded”。
func TestUserAuth_EarlierRefreshTokenSuperseded(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, first := env.login("admin", "admin123")
	env.clock.Advance(1100 * time.Millisecond)
	_, second := env.login("admin", "admin123")
	if first == second {
		t.Fatalf("second login issued the same refresh token")
	}
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": first}), invalidTokenBody)
	wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": second}), http.StatusOK)
}

// TestUserAuth_LoginAgainstExistingHash 对应场景 “Login against an existing hash”：legacy.db 中早期版本写入的哈希。
func TestUserAuth_LoginAgainstExistingHash(t *testing.T) {
	env := newEnv(t, envOptions{})
	for _, u := range env.golden.LegacyUsers {
		resp := env.do("POST", "/api/auth/login", map[string]any{"username": u.Username, "password": u.Password})
		if u.IsActive {
			wantStatus(t, resp, http.StatusOK)
		} else {
			wantStatus(t, resp, http.StatusUnauthorized)
		}
	}
}

// TestUserAuth_DefaultAccessTokenLifetime 对应场景 “Default access token lifetime”。
func TestUserAuth_DefaultAccessTokenLifetime(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, refresh := env.login("admin", "admin123")
	a := tokenClaims(t, access)
	if a["exp"].(float64)-a["iat"].(float64) != 1800 {
		t.Fatalf("access lifetime = %v", a["exp"].(float64)-a["iat"].(float64))
	}
	r := tokenClaims(t, refresh)
	if r["exp"].(float64)-r["iat"].(float64) != 7*24*3600 {
		t.Fatalf("refresh lifetime = %v", r["exp"].(float64)-r["iat"].(float64))
	}
	env.clock.Advance(1799 * time.Second)
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
	env.clock.Advance(2 * time.Second)
	wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(access)...))
}

// TestUserAuth_ConfiguredAccessTokenLifetime 对应场景 “Configured access token lifetime”。
func TestUserAuth_ConfiguredAccessTokenLifetime(t *testing.T) {
	cases := map[string]float64{"1800s": 1800, "30m": 1800, "2h": 7200, "7d": 604800}
	for value, want := range cases {
		d, err := config.ParseDuration(value)
		if err != nil {
			t.Fatalf("parse %q: %v", value, err)
		}
		env := newEnv(t, envOptions{accessLifetime: config.TokenLifetimeSeconds(d)})
		access, _ := env.login("admin", "admin123")
		c := tokenClaims(t, access)
		if got := c["exp"].(float64) - c["iat"].(float64); got != want {
			t.Errorf("%s: lifetime = %v, want %v", value, got, want)
		}
	}
}

// TestHugeAccessTokenLifetimeSaturates 确认超出 time.Duration 范围的 JWT_EXPIRES_IN 饱和为约 292 年，签发的访问令牌 exp 为正且可用。
func TestHugeAccessTokenLifetimeSaturates(t *testing.T) {
	d, err := config.ParseDuration("1000y")
	if err != nil {
		t.Fatalf("parse 1000y: %v", err)
	}
	lifetime := config.TokenLifetimeSeconds(d)
	env := newEnv(t, envOptions{accessLifetime: lifetime})
	access, _ := env.login("admin", "admin123")
	c := tokenClaims(t, access)
	if exp := c["exp"].(float64); exp <= c["iat"].(float64) || exp-c["iat"].(float64) != float64(lifetime) {
		t.Fatalf("iat = %v, exp = %v, lifetime = %d", c["iat"], exp, lifetime)
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
}

// TestUserAuth_TokensIssuedByEarlierRelease 对应场景 “Tokens issued by an earlier release”：golden 中的远期令牌在 legacy.db 副本上被接受。
func TestUserAuth_TokensIssuedByEarlierRelease(t *testing.T) {
	env := newEnv(t, envOptions{})
	for _, label := range []string{"admin-access-far-future", "alice-access-far-future"} {
		wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(env.golden.token(t, label))...), http.StatusOK)
	}
	aliceRefresh := env.golden.token(t, "alice-refresh-far-future")
	if stored := env.storedRefreshToken(aliceID); stored == nil || *stored != aliceRefresh {
		t.Fatalf("legacy.db does not hold alice's golden refresh token")
	}
	resp := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": aliceRefresh})
	wantStatus(t, resp, http.StatusOK)
	for _, label := range []string{"admin-access-hs384", "admin-access-hs512", "admin-access-none", "admin-access-other-secret"} {
		wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(env.golden.token(t, label))...))
	}
}

// TestUserAuth_ValidRefresh 对应场景 “Valid refresh”。
func TestUserAuth_ValidRefresh(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	env.clock.Advance(1100 * time.Millisecond)
	resp := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh})
	wantStatus(t, resp, http.StatusOK)
	m := resp.object(t)
	newAccess, newRefresh := m["accessToken"].(string), m["refreshToken"].(string)
	if newRefresh == refresh {
		t.Fatalf("refresh token was not rotated")
	}
	if stored := env.storedRefreshToken(adminID); stored == nil || *stored != newRefresh {
		t.Fatalf("stored refresh token = %v", stored)
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(newAccess)...), http.StatusOK)
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), invalidTokenBody)
}

// TestUserAuth_InvalidRefreshToken 对应场景 “Invalid, expired, superseded, or missing refresh token”。
func TestUserAuth_InvalidRefreshToken(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, current := env.login("admin", "admin123")
	env.clock.Advance(1100 * time.Millisecond)
	_, superseded := env.login("admin", "admin123")
	env.clock.Advance(1100 * time.Millisecond)
	_, current = env.login("admin", "admin123")
	stored := env.snapshotAll()
	cases := map[string]any{
		"malformed":         map[string]any{"refreshToken": "not-a-jwt"},
		"expired":           map[string]any{"refreshToken": env.golden.token(t, "admin-refresh-expired")},
		"other secret":      map[string]any{"refreshToken": env.golden.token(t, "admin-refresh-other-secret")},
		"hs512":             map[string]any{"refreshToken": env.golden.token(t, "admin-refresh-hs512")},
		"superseded":        map[string]any{"refreshToken": superseded},
		"access token":      map[string]any{"refreshToken": access},
		"missing field":     map[string]any{},
		"numeric":           map[string]any{"refreshToken": 12345},
		"null":              map[string]any{"refreshToken": nil},
		"array body":        []any{current},
		"no body":           nil,
		"text/plain":        rawBody{"text/plain", `{"refreshToken":"` + current + `"}`},
		"empty json body":   rawBody{"application/json", ""},
		"deleted user":      map[string]any{"refreshToken": mustIssueRefresh(t, env.tokens, "cdeleted", "ghost")},
		"refresh of no one": map[string]any{"refreshToken": mustIssueRefresh(t, env.tokens, bobID, "bob")},
	}
	for name, body := range cases {
		resp := env.do("POST", "/api/auth/refresh", body)
		if resp.status != http.StatusUnauthorized || string(resp.body) != invalidTokenBody {
			t.Errorf("%s: %d %s", name, resp.status, resp.body)
		}
	}
	if after := env.snapshotAll(); after != stored {
		t.Fatalf("a rejected refresh changed stored data")
	}
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": "x"}, "Accept-Language", "zh-CN"),
		`{"message":"无效的令牌","error":"Unauthorized","statusCode":401}`)
	if _, ok := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": current}).object(t)["accessToken"]; !ok {
		t.Fatalf("current token no longer works")
	}
}

// mustIssueRefresh 直接签发刷新令牌。
func mustIssueRefresh(t *testing.T, tokens *auth.Tokens, userID, username string) string {
	t.Helper()
	tok, err := tokens.IssueRefresh(userID, username)
	if err != nil {
		t.Fatalf("issue refresh token: %v", err)
	}
	return tok
}

// TestUserAuth_RefreshDisabledUser 对应 “Refresh token rotation” 下的场景 “Disabled user”。
func TestUserAuth_RefreshDisabledUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	carolRefresh := env.golden.token(t, "carol-refresh-far-future")
	if stored := env.storedRefreshToken(carolID); stored == nil || *stored != carolRefresh {
		t.Fatalf("legacy.db does not hold carol's golden refresh token")
	}
	before := env.snapshotAll()
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": carolRefresh}), invalidTokenBody)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("refresh of a disabled user changed stored data")
	}
}

// TestRefreshConcurrentSameTokenRotatesOnce 确认并发提交同一个刷新令牌时只有一个请求成功，库中保存的是成功响应中的令牌。
func TestRefreshConcurrentSameTokenRotatesOnce(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	env.clock.Advance(1100 * time.Millisecond)
	const n = 20
	body := rawBody{"application/json", `{"refreshToken":"` + refresh + `"}`}
	results := make([]*response, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i] = serve(t, env.handler, "POST", "/api/auth/refresh", body)
		}()
	}
	close(start)
	wg.Wait()
	var winners []string
	for i, resp := range results {
		switch resp.status {
		case http.StatusOK:
			winners = append(winners, resp.object(t)["refreshToken"].(string))
		case http.StatusUnauthorized:
			if string(resp.body) != invalidTokenBody {
				t.Errorf("request %d: body = %s", i, resp.body)
			}
		default:
			t.Errorf("request %d: status %d, body %s", i, resp.status, resp.body)
		}
	}
	if len(winners) != 1 {
		t.Fatalf("successful refreshes = %d, want 1", len(winners))
	}
	if winners[0] == refresh {
		t.Fatalf("refresh token was not rotated")
	}
	if stored := env.storedRefreshToken(adminID); stored == nil || *stored != winners[0] {
		t.Fatalf("stored refresh token = %v, want the one from the successful response", stored)
	}
	wantBody(t, env.do("POST", "/api/auth/refresh", body), invalidTokenBody)
}

// TestRefreshWithinSameSecondReturnsSameToken 固定早期版本的行为：签发后同一秒内刷新得到逐字节相同的刷新令牌，且该令牌仍被接受。
func TestRefreshWithinSameSecondReturnsSameToken(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	env.clock.Advance(100 * time.Millisecond)
	for range 2 {
		resp := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh})
		wantStatus(t, resp, http.StatusOK)
		if got := resp.object(t)["refreshToken"]; got != refresh {
			t.Fatalf("refresh token = %v, want the submitted one", got)
		}
		if stored := env.storedRefreshToken(adminID); stored == nil || *stored != refresh {
			t.Fatalf("stored refresh token = %v", stored)
		}
	}
}

// TestUserAuth_LogoutValid 对应场景 “Logout with a valid refresh token”。
func TestUserAuth_LogoutValid(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	resp := env.do("POST", "/api/auth/logout", map[string]any{"refreshToken": refresh})
	wantStatus(t, resp, http.StatusOK)
	if len(resp.body) != 0 || resp.header.Get("Content-Type") != "" {
		t.Fatalf("logout response has a body: %q %v", resp.body, resp.header)
	}
	if stored := env.storedRefreshToken(adminID); stored != nil {
		t.Fatalf("stored refresh token = %q, want NULL", *stored)
	}
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), invalidTokenBody)
	before := env.snapshotAll()
	resp = env.do("POST", "/api/auth/logout", map[string]any{"refreshToken": mustIssueRefresh(t, env.tokens, "cdeleted", "ghost")})
	wantStatus(t, resp, http.StatusOK)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("logout of a deleted user changed stored data")
	}
}

// TestUserAuth_LogoutInvalidOrMissing 对应场景 “Logout with an invalid or missing token”。
func TestUserAuth_LogoutInvalidOrMissing(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshotAll()
	cases := map[string]any{
		"malformed":     map[string]any{"refreshToken": "not-a-jwt"},
		"expired":       map[string]any{"refreshToken": env.golden.token(t, "admin-refresh-expired")},
		"access token":  map[string]any{"refreshToken": env.golden.token(t, "admin-access-far-future")},
		"missing field": map[string]any{},
		"numeric":       map[string]any{"refreshToken": 12345},
		"no body":       nil,
		"array body":    []any{},
		"text/plain":    rawBody{"text/plain", `{"refreshToken":"` + env.golden.token(t, "admin-refresh-far-future") + `"}`},
	}
	for name, body := range cases {
		resp := env.do("POST", "/api/auth/logout", body)
		if resp.status != http.StatusOK || len(resp.body) != 0 {
			t.Errorf("%s: %d %q", name, resp.status, resp.body)
		}
	}
	if after := env.snapshotAll(); after != before {
		t.Fatalf("an invalid logout changed stored data")
	}
}

// TestUserAuth_BearerMissingMalformedExpired 对应场景 “Missing, malformed, or expired token”。
func TestUserAuth_BearerMissingMalformedExpired(t *testing.T) {
	env := newEnv(t, envOptions{})
	valid := env.access(adminID, "admin")
	refresh := mustIssueRefresh(t, env.tokens, adminID, "admin")
	cases := map[string][]string{
		"missing":           nil,
		"empty":             {"Authorization", ""},
		"malformed":         {"Authorization", "Bearer not-a-jwt"},
		"basic scheme":      {"Authorization", "Basic YWRtaW46YWRtaW4xMjM="},
		"token only":        {"Authorization", valid},
		"expired":           {"Authorization", "Bearer " + env.golden.token(t, "admin-access-expired")},
		"other secret":      {"Authorization", "Bearer " + env.golden.token(t, "admin-access-other-secret")},
		"refresh as bearer": {"Authorization", "Bearer " + refresh},
		"alg none":          {"Authorization", "Bearer " + env.golden.token(t, "admin-access-none")},
	}
	for name, headers := range cases {
		for _, target := range []string{"/api/users/profile", "/api/platforms", "/api/user-platforms"} {
			resp := env.do("GET", target, nil, headers...)
			if resp.status != http.StatusUnauthorized || string(resp.body) != `{"message":"Unauthorized","statusCode":401}` {
				t.Errorf("%s %s: %d %s", name, target, resp.status, resp.body)
			}
		}
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, "Authorization", "bearer "+valid), http.StatusOK)
	wantStatus(t, env.do("GET", "/api/users/profile", nil, "Authorization", "BEARER "+valid), http.StatusOK)
}

// TestUserAuth_BearerUserDisabledOrDeleted 对应场景 “User disabled or deleted after token issue”。
func TestUserAuth_BearerUserDisabledOrDeleted(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(env.golden.token(t, "carol-access-far-future"))...))
	aliceToken := env.access(aliceID, "alice")
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(aliceToken)...), http.StatusOK)
	env.exec(`UPDATE "users" SET "isActive" = 0 WHERE "id" = ?`, aliceID)
	wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(aliceToken)...))
	bobToken := env.access(bobID, "bob")
	env.exec(`DELETE FROM "user_platforms" WHERE "userId" = ?`, bobID)
	env.exec(`DELETE FROM "users" WHERE "id" = ?`, bobID)
	wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(bobToken)...))
	wantGuard401(t, env.do("GET", "/api/user-platforms", nil, bearer(env.access("cdeleted", "ghost"))...))
}

// TestUserAuth_BearerUsernameChanged 对应场景 “Username changed after token issue”。
func TestUserAuth_BearerUsernameChanged(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, _ := env.login("admin", "admin123")
	wantStatus(t, env.do("PATCH", "/api/users/username", map[string]any{"username": "root_admin"}, bearer(access)...), http.StatusOK)
	resp := env.do("GET", "/api/users/profile", nil, bearer(access)...)
	wantStatus(t, resp, http.StatusOK)
	if got := resp.object(t)["username"]; got != "root_admin" {
		t.Fatalf("profile username = %v, want the stored one", got)
	}
	if claims := tokenClaims(t, access); claims["username"] != "admin" {
		t.Fatalf("token claims changed: %v", claims)
	}
}

// TestBearerCheckedBeforeBody 确认受保护路由先鉴权，未鉴权请求不读取请求体。
func TestBearerCheckedBeforeBody(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantGuard401(t, env.do("POST", "/api/platforms", rawBody{"application/json", `{"name":`}))
	big := `{"name":"` + strings.Repeat("x", maxBodyBytes) + `"}`
	wantGuard401(t, env.do("POST", "/api/platforms", rawBody{"application/json", big}))
	wantGuard401(t, env.do("POST", "/api/user-platforms/otp/batch", map[string]any{"extra": true}))
}

// TestAPIConventions_LoginErrorLanguage 对应 “Language of login and refresh errors” 的三个场景及录制中的其他协商情形。
func TestAPIConventions_LoginErrorLanguage(t *testing.T) {
	env := newEnv(t, envOptions{})
	cases := []struct{ name, header, message string }{
		{"Simplified Chinese preferred", "zh-CN,zh;q=0.9,en;q=0.8", "用户名或密码错误"},
		{"Unsupported language", "fr-FR", "Invalid username or password"},
		{"Regional English variant", "en-US", "Invalid username or password"},
		{"traditional chinese", "zh-TW", "用戶名或密碼錯誤"},
		{"quality order", "en;q=0.5,zh-TW;q=0.9", "用戶名或密碼錯誤"},
		{"bare zh", "zh", "Invalid username or password"},
		{"no header", "", "Invalid username or password"},
	}
	for _, tc := range cases {
		var headers []string
		if tc.header != "" {
			headers = []string{"Accept-Language", tc.header}
		}
		resp := env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}, headers...)
		if resp.status != http.StatusUnauthorized {
			t.Fatalf("%s: status %d", tc.name, resp.status)
		}
		if got := resp.object(t)["message"]; got != tc.message {
			t.Errorf("%s: message = %v, want %q", tc.name, got, tc.message)
		}
	}
	tok := env.access(adminID, "admin")
	resp := env.do("POST", "/api/platforms", map[string]any{"name": "GitHub"}, append(bearer(tok), "Accept-Language", "zh-CN")...)
	wantError(t, resp, http.StatusConflict, "Platform already exists")
	resp = env.do("PATCH", "/api/users/password", map[string]any{"currentPassword": "x", "newPassword": "y", "confirmPassword": "y"},
		append(bearer(tok), "Accept-Language", "zh-CN")...)
	wantError(t, resp, http.StatusUnauthorized, "Invalid current password")
}
