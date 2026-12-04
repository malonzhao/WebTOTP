package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// goldenNow 是校验 golden 令牌时使用的时刻，晚于其签发时刻、早于远期令牌的过期时刻。
const goldenNow = 1796223855 + 60

// fixedClock 返回始终给出同一 Unix 秒的时钟。
func fixedClock(unix int64) func() time.Time {
	return func() time.Time { return time.Unix(unix, 0) }
}

// goldenTokens 用 golden 配置和指定时钟构造 Tokens。
func goldenTokens(g golden, lifetime int64, now func() time.Time) *Tokens {
	return NewTokens(TokenConfig{
		AccessSecret:          g.Config.JWTSecret,
		RefreshSecret:         g.Config.JWTRefreshSecret,
		AccessLifetimeSeconds: lifetime,
		Now:                   now,
	})
}

// secretFor 返回某一类令牌在 golden 配置中的签名密钥。
func secretFor(g golden, kind string) string {
	if kind == TypeRefresh {
		return g.Config.JWTRefreshSecret
	}
	return g.Config.JWTSecret
}

// verifyKind 按令牌类型调用对应的校验方法。
func verifyKind(tk *Tokens, kind, token string) (Claims, error) {
	if kind == TypeRefresh {
		return tk.VerifyRefresh(token)
	}
	return tk.VerifyAccess(token)
}

// issueKind 按令牌类型调用对应的签发方法。
func issueKind(tk *Tokens, kind, userID, username string, version int64) (string, error) {
	if kind == TypeRefresh {
		return tk.IssueRefresh(userID, username, version)
	}
	return tk.IssueAccess(userID, username, version)
}

// signRaw 以 HS256 和 secret 对任意 payload 文本签名。
func signRaw(t *testing.T, secret, payload string) string {
	t.Helper()
	signingString := encodedHeader + "." + base64.RawURLEncoding.EncodeToString([]byte(payload))
	sig, err := jwt.SigningMethodHS256.Sign(signingString, []byte(secret))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signingString + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// payloadOf 解出令牌 payload 段的原始 JSON。
func payloadOf(t *testing.T, token string) []byte {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	if parts[0] != "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9" {
		t.Fatalf("unexpected header %s", parts[0])
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return raw
}

// decodePayload 解出令牌 payload 段的声明。
func decodePayload(t *testing.T, token string) Claims {
	t.Helper()
	var c Claims
	if err := json.Unmarshal(payloadOf(t, token), &c); err != nil {
		t.Fatalf("parse payload: %v", err)
	}
	return c
}

// TestGoldenTokensFromEarlierReleaseRejected 确认 golden.json 中 v1.2.0 及更早格式的令牌全部被拒绝，而同一 payload 补上 typ、jti、sv 后按同一密钥签名即可通过。
func TestGoldenTokensFromEarlierReleaseRejected(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(goldenNow))
	controls := 0
	for _, e := range g.Tokens {
		t.Run(e.Label, func(t *testing.T) {
			for _, kind := range []string{TypeAccess, TypeRefresh} {
				if _, err := verifyKind(tk, kind, e.Token); !errors.Is(err, ErrInvalidToken) {
					t.Errorf("verify as %s: got err %v, want ErrInvalidToken", kind, err)
				}
			}
			if e.Algorithm != "HS256" || e.Secret != secretFor(g, e.Kind) || e.Payload.ExpiresAt <= goldenNow {
				return
			}
			var payload map[string]any
			if err := json.Unmarshal(payloadOf(t, e.Token), &payload); err != nil {
				t.Fatalf("parse payload: %v", err)
			}
			if len(payload) != 4 {
				t.Fatalf("golden payload %v is not in the v1.2.0 format", payload)
			}
			payload["typ"], payload["jti"], payload["sv"] = e.Kind, "control", 0
			upgraded, err := json.Marshal(payload)
			if err != nil {
				t.Fatalf("encode payload: %v", err)
			}
			if _, err := verifyKind(tk, e.Kind, signRaw(t, e.Secret, string(upgraded))); err != nil {
				t.Errorf("control token with the current claims rejected: %v", err)
			}
			controls++
		})
	}
	if controls == 0 {
		t.Fatal("no golden token signed with the configured secrets was checked against a control")
	}
}

// TestIssuedPayloadClaims 确认签发的 payload 依次只含 sub、username、typ、jti、sv、iat、exp，jti 是 16 字节的无填充 base64url。
func TestIssuedPayloadClaims(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	for _, kind := range []string{TypeAccess, TypeRefresh} {
		token, err := issueKind(tk, kind, "user-1", `a"b\c<&>`, 7)
		if err != nil {
			t.Fatalf("%s: issue: %v", kind, err)
		}
		raw := string(payloadOf(t, token))
		keys := []string{`{"sub":`, `,"username":`, `,"typ":`, `,"jti":`, `,"sv":`, `,"iat":`, `,"exp":`}
		at := 0
		for _, k := range keys {
			i := strings.Index(raw[at:], k)
			if i < 0 {
				t.Fatalf("%s: payload %s lacks %s in order", kind, raw, k)
			}
			at += i + len(k)
		}
		var generic map[string]any
		if err := json.Unmarshal([]byte(raw), &generic); err != nil || len(generic) != len(keys) {
			t.Fatalf("%s: payload %s has keys %v, %v", kind, raw, generic, err)
		}
		c := decodePayload(t, token)
		if c.Subject != "user-1" || c.Username != `a"b\c<&>` || c.Type != kind || c.Version != 7 || c.IssuedAt != 1800000000 {
			t.Errorf("%s: claims = %+v", kind, c)
		}
		id, err := base64.RawURLEncoding.DecodeString(c.ID)
		if err != nil || len(id) != 16 || strings.ContainsAny(c.ID, "=+/") {
			t.Errorf("%s: jti %q is not 16 bytes of unpadded base64url: %v", kind, c.ID, err)
		}
		verified, err := verifyKind(tk, kind, token)
		if err != nil {
			t.Fatalf("%s: verify: %v", kind, err)
		}
		if verified != c {
			t.Errorf("%s: verified claims = %+v, want %+v", kind, verified, c)
		}
	}
}

// TestTokensIssuedInSameSecondDiffer 确认同一秒内对同一用户签发的令牌互不相同。
func TestTokensIssuedInSameSecondDiffer(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	for _, kind := range []string{TypeAccess, TypeRefresh} {
		seen := map[string]bool{}
		ids := map[string]bool{}
		for range 50 {
			token, err := issueKind(tk, kind, "user-1", "alice", 0)
			if err != nil {
				t.Fatalf("%s: issue: %v", kind, err)
			}
			if seen[token] {
				t.Fatalf("%s: the same token was issued twice in one second", kind)
			}
			seen[token] = true
			ids[decodePayload(t, token).ID] = true
		}
		if len(ids) != 50 {
			t.Fatalf("%s: %d distinct jti values in 50 tokens", kind, len(ids))
		}
	}
}

// TestIssuedTokensCrossKindRejected 确认访问令牌与刷新令牌只能用于各自的用途，两个密钥相同时也是如此。
func TestIssuedTokensCrossKindRejected(t *testing.T) {
	g := loadGolden(t)
	setups := map[string]*Tokens{
		"distinct secrets": goldenTokens(g, 1800, fixedClock(1800000000)),
		"equal secrets": NewTokens(TokenConfig{
			AccessSecret: g.Config.JWTSecret, RefreshSecret: g.Config.JWTSecret, AccessLifetimeSeconds: 1800, Now: fixedClock(1800000000),
		}),
	}
	for name, tk := range setups {
		access, err := tk.IssueAccess("user-1", "alice", 3)
		if err != nil {
			t.Fatalf("%s: IssueAccess: %v", name, err)
		}
		refresh, err := tk.IssueRefresh("user-1", "alice", 3)
		if err != nil {
			t.Fatalf("%s: IssueRefresh: %v", name, err)
		}
		if c, err := tk.VerifyAccess(access); err != nil || c.Type != TypeAccess || c.Version != 3 {
			t.Errorf("%s: VerifyAccess(access) = %+v, %v", name, c, err)
		}
		if c, err := tk.VerifyRefresh(refresh); err != nil || c.Type != TypeRefresh || c.Version != 3 {
			t.Errorf("%s: VerifyRefresh(refresh) = %+v, %v", name, c, err)
		}
		if _, err := tk.VerifyRefresh(access); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: access token accepted as refresh token: %v", name, err)
		}
		if _, err := tk.VerifyAccess(refresh); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: refresh token accepted as access token: %v", name, err)
		}
	}
}

// TestExpiryBoundary 确认令牌在 exp 之前有效、到达 exp 即失效。
func TestExpiryBoundary(t *testing.T) {
	g := loadGolden(t)
	const iat = 1800000000
	for _, kind := range []string{TypeAccess, TypeRefresh} {
		issuer := goldenTokens(g, 1800, fixedClock(iat))
		token, err := issueKind(issuer, kind, "user-1", "alice", 0)
		if err != nil {
			t.Fatalf("%s: issue: %v", kind, err)
		}
		claims, err := verifyKind(issuer, kind, token)
		if err != nil {
			t.Fatalf("%s: verify at iat: %v", kind, err)
		}
		exp := claims.ExpiresAt
		if _, err := verifyKind(goldenTokens(g, 1800, fixedClock(exp-1)), kind, token); err != nil {
			t.Errorf("%s: rejected at exp-1: %v", kind, err)
		}
		if _, err := verifyKind(goldenTokens(g, 1800, func() time.Time { return time.Unix(exp-1, 999999999) }), kind, token); err != nil {
			t.Errorf("%s: rejected just before exp: %v", kind, err)
		}
		if _, err := verifyKind(goldenTokens(g, 1800, fixedClock(exp)), kind, token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: at exp got err %v, want ErrInvalidToken", kind, err)
		}
		if _, err := verifyKind(goldenTokens(g, 1800, fixedClock(exp+1)), kind, token); err == nil {
			t.Errorf("%s: accepted after exp", kind)
		}
	}
}

// TestLifetimes 确认访问令牌使用配置的有效期、刷新令牌固定 7 天，非正有效期签出的令牌立即失效。
func TestLifetimes(t *testing.T) {
	g := loadGolden(t)
	const iat = 1800000000
	for _, lifetime := range []int64{1800, 0, -60} {
		tk := goldenTokens(g, lifetime, fixedClock(iat))
		token, err := tk.IssueAccess("user-1", "alice", 0)
		if err != nil {
			t.Fatalf("lifetime %d: IssueAccess: %v", lifetime, err)
		}
		claims := decodePayload(t, token)
		if claims.IssuedAt != iat || claims.ExpiresAt-claims.IssuedAt != lifetime {
			t.Errorf("lifetime %d: iat=%d exp=%d", lifetime, claims.IssuedAt, claims.ExpiresAt)
		}
		_, err = tk.VerifyAccess(token)
		if lifetime > 0 && err != nil {
			t.Errorf("lifetime %d: verify at iat: %v", lifetime, err)
		}
		if lifetime <= 0 && err == nil {
			t.Errorf("lifetime %d: verify at iat accepted an already expired token", lifetime)
		}
	}
	refresh, err := goldenTokens(g, 1800, fixedClock(iat)).IssueRefresh("user-1", "alice", 0)
	if err != nil {
		t.Fatalf("IssueRefresh: %v", err)
	}
	claims := decodePayload(t, refresh)
	if claims.ExpiresAt-claims.IssuedAt != 604800 {
		t.Errorf("refresh lifetime = %d, want 604800", claims.ExpiresAt-claims.IssuedAt)
	}
}

// TestHugeLifetimesSaturate 确认极大的有效期在 exp 上饱和而不是溢出。
func TestHugeLifetimesSaturate(t *testing.T) {
	g := loadGolden(t)
	const iat = 1800000000
	const saturatedConfig = math.MaxInt64 / int64(time.Second)
	tk := goldenTokens(g, saturatedConfig, fixedClock(iat))
	token, err := tk.IssueAccess("user-1", "alice", 0)
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	if claims := decodePayload(t, token); claims.ExpiresAt != iat+saturatedConfig {
		t.Fatalf("exp = %d, want %d", claims.ExpiresAt, iat+saturatedConfig)
	}
	if _, err := tk.VerifyAccess(token); err != nil {
		t.Fatalf("VerifyAccess: %v", err)
	}
	token, err = goldenTokens(g, math.MaxInt64, fixedClock(iat)).IssueAccess("user-1", "alice", 0)
	if err != nil {
		t.Fatalf("lifetime max: IssueAccess: %v", err)
	}
	if claims := decodePayload(t, token); claims.ExpiresAt != math.MaxInt64 {
		t.Errorf("lifetime max: exp = %d, want %d", claims.ExpiresAt, int64(math.MaxInt64))
	}
	cases := []struct{ a, b, want int64 }{
		{1, 2, 3},
		{iat, math.MaxInt64, math.MaxInt64},
		{math.MaxInt64, 1, math.MaxInt64},
		{-iat, math.MinInt64, math.MinInt64},
		{math.MinInt64, -1, math.MinInt64},
		{iat, math.MinInt64, iat + math.MinInt64},
		{math.MaxInt64, math.MinInt64, -1},
	}
	for _, tc := range cases {
		if got := saturatingAdd(tc.a, tc.b); got != tc.want {
			t.Errorf("saturatingAdd(%d, %d) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

// TestRejectsMalformedAndTampered 确认格式错误或被篡改的令牌被拒绝。
func TestRejectsMalformedAndTampered(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	token, err := tk.IssueAccess("user-1", "alice", 0)
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	parts := strings.Split(token, ".")
	forged := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"user-2","username":"alice","typ":"access","jti":"x","sv":0,"iat":1800000000,"exp":1800001800}`))
	extended := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"user-1","username":"alice","typ":"access","jti":"x","sv":0,"iat":1800000000,"exp":4000000000}`))
	cases := map[string]string{
		"empty":            "",
		"garbage":          "not-a-token",
		"two parts":        parts[0] + "." + parts[1],
		"four parts":       token + ".x",
		"forged subject":   parts[0] + "." + forged + "." + parts[2],
		"extended expiry":  parts[0] + "." + extended + "." + parts[2],
		"no signature":     parts[0] + "." + parts[1] + ".",
		"bad signature":    parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2])),
		"garbage payload":  parts[0] + ".!!!." + parts[2],
		"garbage header":   "!!!." + parts[1] + "." + parts[2],
		"trailing newline": token + "\n",
	}
	for name, bad := range cases {
		if _, err := tk.VerifyAccess(bad); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: got err %v, want ErrInvalidToken", name, err)
		}
	}
}

// TestRejectsMissingOrInvalidClaims 确认 sub、typ、jti、sv 与时间声明缺失或类型不对时令牌被拒绝。
func TestRejectsMissingOrInvalidClaims(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	const times = `"iat":1800000000,"exp":1800001800`
	const valid = `"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":0`
	cases := map[string]string{
		"empty subject":   `{"sub":"","username":"alice","typ":"access","jti":"abc","sv":0,` + times + `}`,
		"missing subject": `{"username":"alice","typ":"access","jti":"abc","sv":0,` + times + `}`,
		"numeric subject": `{"sub":42,"username":"alice","typ":"access","jti":"abc","sv":0,` + times + `}`,
		"missing expiry":  `{` + valid + `,"iat":1800000000}`,
		"string expiry":   `{` + valid + `,"iat":1800000000,"exp":"1800001800"}`,
		"not yet valid":   `{` + valid + `,"iat":1800000000,"nbf":1900000000,"exp":1900001800}`,
		"not an object":   `"user-1"`,
		"missing typ":     `{"sub":"user-1","username":"alice","jti":"abc","sv":0,` + times + `}`,
		"refresh typ":     `{"sub":"user-1","username":"alice","typ":"refresh","jti":"abc","sv":0,` + times + `}`,
		"JWT typ":         `{"sub":"user-1","username":"alice","typ":"JWT","jti":"abc","sv":0,` + times + `}`,
		"uppercase typ":   `{"sub":"user-1","username":"alice","typ":"ACCESS","jti":"abc","sv":0,` + times + `}`,
		"empty typ":       `{"sub":"user-1","username":"alice","typ":"","jti":"abc","sv":0,` + times + `}`,
		"null typ":        `{"sub":"user-1","username":"alice","typ":null,"jti":"abc","sv":0,` + times + `}`,
		"numeric typ":     `{"sub":"user-1","username":"alice","typ":1,"jti":"abc","sv":0,` + times + `}`,
		"array typ":       `{"sub":"user-1","username":"alice","typ":["access"],"jti":"abc","sv":0,` + times + `}`,
		"missing jti":     `{"sub":"user-1","username":"alice","typ":"access","sv":0,` + times + `}`,
		"empty jti":       `{"sub":"user-1","username":"alice","typ":"access","jti":"","sv":0,` + times + `}`,
		"null jti":        `{"sub":"user-1","username":"alice","typ":"access","jti":null,"sv":0,` + times + `}`,
		"numeric jti":     `{"sub":"user-1","username":"alice","typ":"access","jti":123,"sv":0,` + times + `}`,
		"object jti":      `{"sub":"user-1","username":"alice","typ":"access","jti":{},"sv":0,` + times + `}`,
		"missing sv":      `{"sub":"user-1","username":"alice","typ":"access","jti":"abc",` + times + `}`,
		"string sv":       `{"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":"0",` + times + `}`,
		"fractional sv":   `{"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":1.5,` + times + `}`,
		"decimal sv":      `{"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":1.0,` + times + `}`,
		"exponent sv":     `{"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":1e0,` + times + `}`,
		"null sv":         `{"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":null,` + times + `}`,
		"boolean sv":      `{"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":true,` + times + `}`,
		"huge sv":         `{"sub":"user-1","username":"alice","typ":"access","jti":"abc","sv":99999999999999999999,` + times + `}`,
	}
	for name, payload := range cases {
		if _, err := tk.VerifyAccess(signRaw(t, g.Config.JWTSecret, payload)); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: got err %v, want ErrInvalidToken", name, err)
		}
	}
	controls := map[string]Claims{
		`{` + valid + `,` + times + `}`:                                   {Subject: "user-1", Username: "alice", Type: TypeAccess, ID: "abc", Version: 0, IssuedAt: 1800000000, ExpiresAt: 1800001800},
		`{"sub":"user-1","typ":"access","jti":"j","sv":42,` + times + `}`: {Subject: "user-1", Type: TypeAccess, ID: "j", Version: 42, IssuedAt: 1800000000, ExpiresAt: 1800001800},
	}
	for payload, want := range controls {
		got, err := tk.VerifyAccess(signRaw(t, g.Config.JWTSecret, payload))
		if err != nil {
			t.Errorf("control token %s rejected: %v", payload, err)
		} else if got != want {
			t.Errorf("control token %s: claims = %+v, want %+v", payload, got, want)
		}
	}
}

// TestErrorsDoNotLeakSecrets 确认校验错误的文本不含密钥或令牌内容。
func TestErrorsDoNotLeakSecrets(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	for _, e := range g.Tokens {
		_, err := verifyKind(tk, e.Kind, e.Token)
		if err == nil {
			continue
		}
		msg := err.Error()
		for _, s := range []string{g.Config.JWTSecret, g.Config.JWTRefreshSecret, e.Token, strings.Split(e.Token, ".")[2]} {
			if s != "" && strings.Contains(msg, s) {
				t.Errorf("%s: error %q leaks sensitive data", e.Label, msg)
			}
		}
	}
}
