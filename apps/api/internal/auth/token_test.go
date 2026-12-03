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
	if kind == "refresh" {
		return g.Config.JWTRefreshSecret
	}
	return g.Config.JWTSecret
}

// verifyKind 按令牌类型调用对应的校验方法。
func verifyKind(tk *Tokens, kind, token string) (Claims, error) {
	if kind == "refresh" {
		return tk.VerifyRefresh(token)
	}
	return tk.VerifyAccess(token)
}

func TestGoldenTokensReissueByteIdentical(t *testing.T) {
	g := loadGolden(t)
	checked := 0
	for _, e := range g.Tokens {
		if e.Algorithm != "HS256" || e.Secret != secretFor(g, e.Kind) {
			continue
		}
		t.Run(e.Label, func(t *testing.T) {
			p := e.Payload
			lifetime := p.ExpiresAt - p.IssuedAt
			var got string
			var err error
			if e.Kind == "access" {
				got, err = goldenTokens(g, lifetime, fixedClock(p.IssuedAt)).IssueAccess(p.Subject, p.Username)
			} else {
				got, err = sign([]byte(e.Secret), newClaims(p.Subject, p.Username, p.IssuedAt, lifetime))
			}
			if err != nil {
				t.Fatalf("issue: %v", err)
			}
			if got != e.Token {
				t.Errorf("reissued token differs\n got %s\nwant %s", got, e.Token)
			}
		})
		checked++
	}
	if checked == 0 {
		t.Fatal("no HS256 golden tokens signed with the configured secrets")
	}
}

func TestGoldenTokensVerification(t *testing.T) {
	g := loadGolden(t)
	const now = 1796223855 + 60
	tk := goldenTokens(g, 1800, fixedClock(now))
	intentionalDifferences := map[string]string{
		"admin-access-hs384":      "HS384 is rejected by design although Node's default algorithm list accepted it",
		"admin-refresh-hs384":     "HS384 is rejected by design although Node's default algorithm list accepted it",
		"admin-access-hs512":      "HS512 is rejected by design although Node's default algorithm list accepted it",
		"admin-refresh-hs512":     "HS512 is rejected by design although Node's default algorithm list accepted it",
		"carol-access-far-future": "Node rejected this token because carol is inactive; the token itself is valid",
	}
	for _, e := range g.Tokens {
		t.Run(e.Label, func(t *testing.T) {
			want := e.Algorithm == "HS256" && e.Secret == secretFor(g, e.Kind) && e.Payload.ExpiresAt > now
			if reason, ok := intentionalDifferences[e.Label]; ok {
				if want == e.AcceptedByNode {
					t.Fatalf("expected a documented difference from Node (%s)", reason)
				}
			} else if want != e.AcceptedByNode {
				t.Fatalf("expected verdict %v disagrees with Node verdict %v", want, e.AcceptedByNode)
			}
			claims, err := verifyKind(tk, e.Kind, e.Token)
			if want {
				if err != nil {
					t.Fatalf("verify: %v", err)
				}
				if claims != e.Payload {
					t.Errorf("claims = %+v, want %+v", claims, e.Payload)
				}
			} else if !errors.Is(err, ErrInvalidToken) {
				t.Errorf("verify: got err %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestGoldenTokensRejectedUnderOtherKind(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1796223855+60))
	for _, e := range g.Tokens {
		if e.Algorithm != "HS256" || e.Secret != secretFor(g, e.Kind) {
			continue
		}
		other := "access"
		if e.Kind == "access" {
			other = "refresh"
		}
		if _, err := verifyKind(tk, other, e.Token); err == nil {
			t.Errorf("%s: %s token accepted as %s token", e.Label, e.Kind, other)
		}
	}
}

func TestIssuedTokensCrossKindRejected(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	access, err := tk.IssueAccess("user-1", "alice")
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	refresh, err := tk.IssueRefresh("user-1", "alice")
	if err != nil {
		t.Fatalf("IssueRefresh: %v", err)
	}
	if _, err := tk.VerifyAccess(access); err != nil {
		t.Errorf("VerifyAccess(access): %v", err)
	}
	if _, err := tk.VerifyRefresh(refresh); err != nil {
		t.Errorf("VerifyRefresh(refresh): %v", err)
	}
	if _, err := tk.VerifyRefresh(access); err == nil {
		t.Error("access token accepted as refresh token")
	}
	if _, err := tk.VerifyAccess(refresh); err == nil {
		t.Error("refresh token accepted as access token")
	}
}

func TestExpiryBoundary(t *testing.T) {
	g := loadGolden(t)
	const iat = 1800000000
	for _, kind := range []string{"access", "refresh"} {
		issuer := goldenTokens(g, 1800, fixedClock(iat))
		var token string
		var err error
		if kind == "access" {
			token, err = issuer.IssueAccess("user-1", "alice")
		} else {
			token, err = issuer.IssueRefresh("user-1", "alice")
		}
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

func TestLifetimes(t *testing.T) {
	g := loadGolden(t)
	const iat = 1800000000
	for _, lifetime := range []int64{1800, 0, -60} {
		tk := goldenTokens(g, lifetime, fixedClock(iat))
		token, err := tk.IssueAccess("user-1", "alice")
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
	refresh, err := goldenTokens(g, 1800, fixedClock(iat)).IssueRefresh("user-1", "alice")
	if err != nil {
		t.Fatalf("IssueRefresh: %v", err)
	}
	claims := decodePayload(t, refresh)
	if claims.ExpiresAt-claims.IssuedAt != 604800 {
		t.Errorf("refresh lifetime = %d, want 604800", claims.ExpiresAt-claims.IssuedAt)
	}
}

func TestHugeLifetimesSaturate(t *testing.T) {
	g := loadGolden(t)
	const iat = 1800000000
	const saturatedConfig = math.MaxInt64 / int64(time.Second)
	tk := goldenTokens(g, saturatedConfig, fixedClock(iat))
	token, err := tk.IssueAccess("user-1", "alice")
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	if claims := decodePayload(t, token); claims.ExpiresAt != iat+saturatedConfig {
		t.Fatalf("exp = %d, want %d", claims.ExpiresAt, iat+saturatedConfig)
	}
	if _, err := tk.VerifyAccess(token); err != nil {
		t.Fatalf("VerifyAccess: %v", err)
	}
	token, err = goldenTokens(g, math.MaxInt64, fixedClock(iat)).IssueAccess("user-1", "alice")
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

// decodePayload 解出令牌 payload 段并检查其键顺序。
func decodePayload(t *testing.T, token string) Claims {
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
	if !strings.HasPrefix(string(raw), `{"sub":`) {
		t.Fatalf("payload %s does not start with sub", raw)
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("parse payload: %v", err)
	}
	return c
}

func TestPayloadKeyOrderAndEscaping(t *testing.T) {
	cases := []struct {
		username string
		want     string
	}{
		{"alice", `{"sub":"u1","username":"alice","iat":10,"exp":20}`},
		{`a"b\c`, `{"sub":"u1","username":"a\"b\\c","iat":10,"exp":20}`},
		{"<tag>&amp;", `{"sub":"u1","username":"<tag>&amp;","iat":10,"exp":20}`},
		{"line\nbreak\ttab\rcr\bbs\fff", `{"sub":"u1","username":"line\nbreak\ttab\rcr\bbs\fff","iat":10,"exp":20}`},
		{"\x00\x1f\x7f", `{"sub":"u1","username":"\u0000\u001f` + "\x7f" + `","iat":10,"exp":20}`},
		{"用户\u2028\u2029🔑", `{"sub":"u1","username":"用户` + "\u2028\u2029" + `🔑","iat":10,"exp":20}`},
	}
	for _, c := range cases {
		got := string(newClaims("u1", c.username, 10, 10).marshalPayload())
		if got != c.want {
			t.Errorf("payload for %q\n got %s\nwant %s", c.username, got, c.want)
		}
	}
}

func TestRejectsMalformedAndTampered(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	token, err := tk.IssueAccess("user-1", "alice")
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	parts := strings.Split(token, ".")
	forged := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"user-2","username":"alice","iat":1800000000,"exp":1800001800}`))
	extended := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"user-1","username":"alice","iat":1800000000,"exp":4000000000}`))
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

func TestRejectsMissingOrInvalidClaims(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(1800000000))
	secret := []byte(g.Config.JWTSecret)
	signRaw := func(payload string) string {
		signingString := encodedHeader + "." + base64.RawURLEncoding.EncodeToString([]byte(payload))
		sig, err := jwt.SigningMethodHS256.Sign(signingString, secret)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return signingString + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	cases := map[string]string{
		"empty subject":   `{"sub":"","username":"alice","iat":1800000000,"exp":1800001800}`,
		"missing subject": `{"username":"alice","iat":1800000000,"exp":1800001800}`,
		"numeric subject": `{"sub":42,"username":"alice","iat":1800000000,"exp":1800001800}`,
		"missing expiry":  `{"sub":"user-1","username":"alice","iat":1800000000}`,
		"string expiry":   `{"sub":"user-1","username":"alice","iat":1800000000,"exp":"1800001800"}`,
		"not yet valid":   `{"sub":"user-1","username":"alice","iat":1800000000,"nbf":1900000000,"exp":1900001800}`,
		"not an object":   `"user-1"`,
	}
	for name, payload := range cases {
		if _, err := tk.VerifyAccess(signRaw(payload)); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: got err %v, want ErrInvalidToken", name, err)
		}
	}
	if _, err := tk.VerifyAccess(signRaw(`{"sub":"user-1","username":"alice","iat":1800000000,"exp":1800001800}`)); err != nil {
		t.Errorf("control token rejected: %v", err)
	}
}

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
