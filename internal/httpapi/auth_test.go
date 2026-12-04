package httpapi

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/config"
)

// invalidTokenBody 是英文的刷新令牌无效响应体。
const invalidTokenBody = `{"message":"Invalid token","error":"Unauthorized","statusCode":401}`

// TestUserAuth_ValidCredentials 对应场景 “Valid credentials”。
func TestUserAuth_ValidCredentials(t *testing.T) {
	env := newEnv(t, envOptions{})
	versionBefore := env.tokenVersion(adminID)
	access, refresh := env.login("admin", "admin123")
	if access == "" || refresh == "" {
		t.Fatalf("empty tokens")
	}
	env.wantStoredRefreshToken(adminID, refresh)
	if v := env.tokenVersion(adminID); v != versionBefore {
		t.Fatalf("login changed tokenVersion from %d to %d", versionBefore, v)
	}
	claims := tokenClaims(t, access)
	if claims["sub"] != adminID || claims["username"] != "admin" || claims["typ"] != "access" || claims["sv"] != float64(versionBefore) {
		t.Fatalf("claims = %v", claims)
	}
	if c, err := env.tokens.VerifyAccess(access); err != nil || c.Version != versionBefore {
		t.Fatalf("access token does not verify: %+v, %v", c, err)
	}
	if c, err := env.tokens.VerifyRefresh(refresh); err != nil || c.Version != versionBefore {
		t.Fatalf("refresh token does not verify: %+v, %v", c, err)
	}
}

// TestLoginIssuesCurrentSessionVersion 确认登录按库中当前的 tokenVersion 签发令牌且不改变它。
func TestLoginIssuesCurrentSessionVersion(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.exec(`UPDATE "users" SET "tokenVersion" = 5 WHERE "id" = ?`, adminID)
	access, refresh := env.login("admin", "admin123")
	for _, tok := range []string{access, refresh} {
		if sv := tokenClaims(t, tok)["sv"]; sv != float64(5) {
			t.Fatalf("sv = %v, want 5", sv)
		}
	}
	if v := env.tokenVersion(adminID); v != 5 {
		t.Fatalf("tokenVersion = %d after login, want 5", v)
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
	wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), http.StatusOK)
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
	env.storeRefreshToken(carolID, env.refresh(carolID, "carol"))
	before := env.snapshotAll()
	wantError(t, env.do("POST", "/api/auth/login", map[string]any{"username": "carol", "password": "carol-pass-1"}),
		http.StatusUnauthorized, "Invalid username or password")
	if after := env.snapshotAll(); after != before {
		t.Fatalf("login of a disabled user changed stored data")
	}
}

// TestUserAuth_EarlierRefreshTokenSuperseded 对应场景 “Earlier refresh token is superseded”，包括两次登录在同一秒内的情形。
func TestUserAuth_EarlierRefreshTokenSuperseded(t *testing.T) {
	for name, gap := range map[string]time.Duration{"same second": 0, "later second": 1100 * time.Millisecond} {
		t.Run(name, func(t *testing.T) {
			env := newEnv(t, envOptions{})
			_, first := env.login("admin", "admin123")
			env.clock.Advance(gap)
			_, second := env.login("admin", "admin123")
			if first == second {
				t.Fatalf("second login issued the same refresh token")
			}
			wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": first}), invalidTokenBody)
			env.wantStoredRefreshToken(adminID, second)
			wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": second}), http.StatusOK)
		})
	}
}

// TestUserAuth_TwoLoginsInSameSecond 对应场景 “Two logins in the same second”。
func TestUserAuth_TwoLoginsInSameSecond(t *testing.T) {
	env := newEnv(t, envOptions{})
	access1, refresh1 := env.login("admin", "admin123")
	access2, refresh2 := env.login("admin", "admin123")
	if tokenClaims(t, access1)["iat"] != tokenClaims(t, access2)["iat"] {
		t.Fatalf("the two logins were not in the same second")
	}
	if access1 == access2 || refresh1 == refresh2 {
		t.Fatalf("logins in the same second issued identical tokens")
	}
	if tokenClaims(t, refresh1)["jti"] == tokenClaims(t, refresh2)["jti"] {
		t.Fatalf("refresh tokens share a jti")
	}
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

// TestUserAuth_TokensIssuedByEarlierRelease 对应场景 “Tokens issued by an earlier release”：golden 中 v1.2.0 格式的远期令牌即使存储值匹配也返回 401，用户可以凭密码重新登录。
func TestUserAuth_TokensIssuedByEarlierRelease(t *testing.T) {
	env := newEnv(t, envOptions{})
	for _, label := range []string{"admin-access-far-future", "alice-access-far-future"} {
		wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(env.golden.token(t, label))...))
	}
	for _, c := range []struct{ userID, label string }{{adminID, "admin-refresh-far-future"}, {aliceID, "alice-refresh-far-future"}} {
		token := env.golden.token(t, c.label)
		env.storeRefreshToken(c.userID, token)
		before := env.snapshotAll()
		wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": token}), invalidTokenBody)
		if after := env.snapshotAll(); after != before {
			t.Fatalf("%s: a rejected refresh changed stored data", c.label)
		}
	}
	for _, label := range []string{"admin-access-hs384", "admin-access-hs512", "admin-access-none", "admin-access-other-secret"} {
		wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(env.golden.token(t, label))...))
	}
	for _, u := range []struct{ username, password string }{{"admin", "admin123"}, {"alice", "alice-pass-1"}} {
		access, refresh := env.login(u.username, u.password)
		wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
		wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), http.StatusOK)
	}
}

// TestUserAuth_RefreshTokenUsedAsBearer 对应场景 “Refresh token used as a bearer token”：两个密钥相同时令牌也只能用于 typ 所指的用途。
func TestUserAuth_RefreshTokenUsedAsBearer(t *testing.T) {
	for name, equal := range map[string]bool{"distinct secrets": false, "equal secrets": true} {
		t.Run(name, func(t *testing.T) {
			env := newEnv(t, envOptions{equalSecrets: equal})
			access, refresh := env.login("admin", "admin123")
			for _, target := range []string{"/api/users/profile", "/api/platforms", "/api/user-platforms"} {
				wantGuard401(t, env.do("GET", target, nil, bearer(refresh)...))
			}
			before := env.snapshotAll()
			wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": access}), invalidTokenBody)
			wantStatus(t, env.do("POST", "/api/auth/logout", map[string]any{"refreshToken": access}), http.StatusOK)
			if after := env.snapshotAll(); after != before {
				t.Fatalf("an access token posted as a refresh token changed stored data")
			}
			wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
		})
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
	env.wantStoredRefreshToken(adminID, newRefresh)
	if v := env.tokenVersion(adminID); v != 0 {
		t.Fatalf("refresh changed tokenVersion to %d", v)
	}
	for _, tok := range []string{newAccess, newRefresh} {
		if sv := tokenClaims(t, tok)["sv"]; sv != float64(0) {
			t.Fatalf("sv = %v, want the current version 0", sv)
		}
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(newAccess)...), http.StatusOK)
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), invalidTokenBody)
}

// TestUserAuth_RefreshInSecondOfIssuance 对应场景 “Refresh in the second of issuance”。
func TestUserAuth_RefreshInSecondOfIssuance(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	resp := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh})
	wantStatus(t, resp, http.StatusOK)
	m := resp.object(t)
	next := m["refreshToken"].(string)
	if tokenClaims(t, next)["iat"] != tokenClaims(t, refresh)["iat"] {
		t.Fatalf("the refresh was not in the second of issuance")
	}
	if next == refresh {
		t.Fatalf("refresh token was not rotated")
	}
	env.wantStoredRefreshToken(adminID, next)
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), invalidTokenBody)
	wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": next}), http.StatusOK)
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
		"earlier release":   map[string]any{"refreshToken": env.golden.token(t, "admin-refresh-far-future")},
		"superseded":        map[string]any{"refreshToken": superseded},
		"access token":      map[string]any{"refreshToken": access},
		"missing field":     map[string]any{},
		"numeric":           map[string]any{"refreshToken": 12345},
		"null":              map[string]any{"refreshToken": nil},
		"array body":        []any{current},
		"no body":           nil,
		"empty text/plain":  rawBody{"text/plain", ""},
		"empty json body":   rawBody{"application/json", ""},
		"deleted user":      map[string]any{"refreshToken": env.refresh("cdeleted", "ghost")},
		"refresh of no one": map[string]any{"refreshToken": env.refresh(bobID, "bob")},
	}
	for name, body := range cases {
		resp := env.do("POST", "/api/auth/refresh", body)
		if resp.status != http.StatusUnauthorized || string(resp.body) != invalidTokenBody {
			t.Errorf("%s: %d %s", name, resp.status, resp.body)
		}
	}
	wantError(t, env.do("POST", "/api/auth/refresh", rawBody{"text/plain", `{"refreshToken":"` + current + `"}`}),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	if after := env.snapshotAll(); after != stored {
		t.Fatalf("a rejected refresh changed stored data")
	}
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": "x"}, "Accept-Language", "zh-CN"),
		`{"message":"无效的令牌","error":"Unauthorized","statusCode":401}`)
	if _, ok := env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": current}).object(t)["accessToken"]; !ok {
		t.Fatalf("current token no longer works")
	}
}

// TestRefreshRejectsStaleSessionVersion 确认存储哈希匹配但 sv 不等于当前 tokenVersion 的刷新令牌返回 401 且不改库。
func TestRefreshRejectsStaleSessionVersion(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	env.exec(`UPDATE "users" SET "tokenVersion" = "tokenVersion" + 1 WHERE "id" = ?`, adminID)
	before := env.snapshotAll()
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), invalidTokenBody)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a refresh with a stale session version changed stored data")
	}
	ahead, err := env.tokens.IssueRefresh(adminID, "admin", env.tokenVersion(adminID)+1)
	if err != nil {
		t.Fatalf("issue refresh token: %v", err)
	}
	env.storeRefreshToken(adminID, ahead)
	before = env.snapshotAll()
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": ahead}), invalidTokenBody)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a refresh with a future session version changed stored data")
	}
}

// TestUserAuth_RefreshDisabledUser 对应 “Refresh token rotation” 下的场景 “Disabled user”。
func TestUserAuth_RefreshDisabledUser(t *testing.T) {
	env := newEnv(t, envOptions{})
	carolRefresh := env.refresh(carolID, "carol")
	env.storeRefreshToken(carolID, carolRefresh)
	before := env.snapshotAll()
	wantBody(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": carolRefresh}), invalidTokenBody)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("refresh of a disabled user changed stored data")
	}
}

// TestRefreshConcurrentSameTokenRotatesOnce 对应场景 “Concurrent use of one refresh token”：并发提交同一个刷新令牌时只有一个请求成功，库中保存的是成功响应中的令牌。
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
	env.wantStoredRefreshToken(adminID, winners[0])
	wantBody(t, env.do("POST", "/api/auth/refresh", body), invalidTokenBody)
}

// TestUserAuth_LogoutValid 对应场景 “Logout with a valid refresh token”。
func TestUserAuth_LogoutValid(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, refresh := env.login("admin", "admin123")
	otherAccess := env.access(adminID, "admin")
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
	resp := env.do("POST", "/api/auth/logout", map[string]any{"refreshToken": refresh})
	wantStatus(t, resp, http.StatusOK)
	if len(resp.body) != 0 || resp.header.Get("Content-Type") != "" {
		t.Fatalf("logout response has a body: %q %v", resp.body, resp.header)
	}
	if stored := env.storedRefreshToken(adminID); stored != nil {
		t.Fatalf("stored refresh token = %q, want NULL", *stored)
	}
	if v := env.tokenVersion(adminID); v != 1 {
		t.Fatalf("tokenVersion = %d after logout, want 1", v)
	}
	for _, tok := range []string{access, otherAccess} {
		for _, target := range []string{"/api/users/profile", "/api/platforms", "/api/user-platforms"} {
			wantGuard401(t, env.do("GET", target, nil, bearer(tok)...))
		}
	}
	env.wantRefreshRejected(refresh)
	newAccess, _ := env.login("admin", "admin123")
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(newAccess)...), http.StatusOK)
	before := env.snapshotAll()
	resp = env.do("POST", "/api/auth/logout", map[string]any{"refreshToken": env.refresh("cdeleted", "ghost")})
	wantStatus(t, resp, http.StatusOK)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("logout of a deleted user changed stored data")
	}
}

// TestUserAuth_LogoutSuperseded 对应场景 “Logout with a superseded refresh token”。
func TestUserAuth_LogoutSuperseded(t *testing.T) {
	env := newEnv(t, envOptions{})
	firstAccess, first := env.login("admin", "admin123")
	secondAccess, second := env.login("admin", "admin123")
	before := env.snapshotAll()
	resp := env.do("POST", "/api/auth/logout", map[string]any{"refreshToken": first})
	wantStatus(t, resp, http.StatusOK)
	if len(resp.body) != 0 {
		t.Fatalf("logout response has a body: %q", resp.body)
	}
	if after := env.snapshotAll(); after != before {
		t.Fatalf("logout with a superseded token changed stored data")
	}
	env.wantStoredRefreshToken(adminID, second)
	for _, tok := range []string{firstAccess, secondAccess} {
		wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(tok)...), http.StatusOK)
	}
	wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": second}), http.StatusOK)
}

// TestUserAuth_LogoutInvalidOrMissing 对应场景 “Logout with an invalid or missing token”。
func TestUserAuth_LogoutInvalidOrMissing(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, refresh := env.login("admin", "admin123")
	earlier := env.golden.token(t, "alice-refresh-far-future")
	env.storeRefreshToken(aliceID, earlier)
	before := env.snapshotAll()
	cases := map[string]any{
		"malformed":        map[string]any{"refreshToken": "not-a-jwt"},
		"expired":          map[string]any{"refreshToken": env.golden.token(t, "admin-refresh-expired")},
		"other secret":     map[string]any{"refreshToken": env.golden.token(t, "admin-refresh-other-secret")},
		"earlier release":  map[string]any{"refreshToken": earlier},
		"access token":     map[string]any{"refreshToken": access},
		"golden access":    map[string]any{"refreshToken": env.golden.token(t, "admin-access-far-future")},
		"missing field":    map[string]any{},
		"numeric":          map[string]any{"refreshToken": 12345},
		"null":             map[string]any{"refreshToken": nil},
		"no body":          nil,
		"array body":       []any{},
		"empty text/plain": rawBody{"text/plain", ""},
	}
	for name, body := range cases {
		resp := env.do("POST", "/api/auth/logout", body)
		if resp.status != http.StatusOK || len(resp.body) != 0 {
			t.Errorf("%s: %d %q", name, resp.status, resp.body)
		}
	}
	wantError(t, env.do("POST", "/api/auth/logout", rawBody{"text/plain", `{"refreshToken":"` + refresh + `"}`}),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("an invalid logout changed stored data")
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
}

// TestUserAuth_BearerMissingMalformedExpired 对应场景 “Missing, malformed, or expired token”。
func TestUserAuth_BearerMissingMalformedExpired(t *testing.T) {
	env := newEnv(t, envOptions{})
	valid := env.access(adminID, "admin")
	refresh := env.refresh(adminID, "admin")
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
	wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(env.access(carolID, "carol"))...))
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

// TestUserAuth_SessionEndedAfterTokenIssue 对应场景 “Session ended after token issue”：tokenVersion 递增之前签发的访问令牌返回 401，按新版本签发的令牌可用。
func TestUserAuth_SessionEndedAfterTokenIssue(t *testing.T) {
	env := newEnv(t, envOptions{})
	access, _ := env.login("admin", "admin123")
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(access)...), http.StatusOK)
	env.exec(`UPDATE "users" SET "tokenVersion" = "tokenVersion" + 1 WHERE "id" = ?`, adminID)
	for _, target := range []string{"/api/users/profile", "/api/platforms", "/api/user-platforms"} {
		wantGuard401(t, env.do("GET", target, nil, bearer(access)...))
	}
	wantStatus(t, env.do("GET", "/api/users/profile", nil, bearer(env.access(adminID, "admin"))...), http.StatusOK)
	ahead, err := env.tokens.IssueAccess(adminID, "admin", env.tokenVersion(adminID)+1)
	if err != nil {
		t.Fatalf("issue access token: %v", err)
	}
	wantGuard401(t, env.do("GET", "/api/users/profile", nil, bearer(ahead)...))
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
		env.server.limiter.reset()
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
