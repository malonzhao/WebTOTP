package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// grantIssuedAt 是 grant 测试中签发时刻的 Unix 秒。
const grantIssuedAt = 1800000000

// testSecondaryHash 是 grant 测试中当作存储的二级密码哈希的文本。
const testSecondaryHash = "$2b$04$abcdefghijklmnopqrstuuJ8m0bW4nOq3zZb8QeYcFq9zv1YQ5d6S"

// issueGrantKind 按 grant 类型调用对应的签发方法，card 绑定到 binding-1。
func issueGrantKind(t *testing.T, tk *Tokens, kind string) (string, Grant) {
	t.Helper()
	var (
		token string
		g     Grant
		err   error
	)
	if kind == TypeCard {
		token, g, err = tk.IssueCard("user-1", 4, testSecondaryHash, "binding-1")
	} else {
		token, g, err = tk.IssueReveal("user-1", 4, testSecondaryHash)
	}
	if err != nil {
		t.Fatalf("issue %s grant: %v", kind, err)
	}
	return token, g
}

// TestGrantIssueAndVerify 确认两种 grant 的 payload 依次只含 typ、sub、sv、sp、（card 的）bid、iat、exp，校验后得到相同的声明。
func TestGrantIssueAndVerify(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(grantIssuedAt))
	digest := SecondaryPasswordDigest(testSecondaryHash)
	for _, kind := range []string{TypeReveal, TypeCard} {
		token, issued := issueGrantKind(t, tk, kind)
		raw := string(payloadOf(t, token))
		keys := []string{`{"typ":`, `,"sub":`, `,"sv":`, `,"sp":`}
		if kind == TypeCard {
			keys = append(keys, `,"bid":`)
		}
		keys = append(keys, `,"iat":`, `,"exp":`)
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
		want := Grant{
			Type: kind, Subject: "user-1", Version: 4, SecondaryPassword: digest,
			IssuedAt: grantIssuedAt, ExpiresAt: grantIssuedAt + 300,
		}
		if kind == TypeCard {
			want.BindingID = "binding-1"
		}
		if issued != want {
			t.Errorf("%s: issued claims = %+v, want %+v", kind, issued, want)
		}
		verified, err := tk.VerifyGrant(token)
		if err != nil {
			t.Fatalf("%s: verify: %v", kind, err)
		}
		if verified != want {
			t.Errorf("%s: verified claims = %+v, want %+v", kind, verified, want)
		}
		if strings.Contains(token, testSecondaryHash) || strings.Contains(raw, testSecondaryHash) {
			t.Errorf("%s: grant carries the secondary password hash itself", kind)
		}
	}
	if _, _, err := tk.IssueCard("user-1", 4, testSecondaryHash, ""); err == nil {
		t.Error("a card grant without a binding id was issued")
	}
}

// TestGrantSignedWithAccessSecret 确认 grant 以访问令牌密钥签名，换用刷新令牌密钥签名的同一 payload 被拒绝。
func TestGrantSignedWithAccessSecret(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(grantIssuedAt))
	token, _ := issueGrantKind(t, tk, TypeReveal)
	payload := string(payloadOf(t, token))
	if signRaw(t, g.Config.JWTSecret, payload) != token {
		t.Fatal("reveal grant is not the HS256 signature of its payload under the access secret")
	}
	if _, err := tk.VerifyGrant(signRaw(t, g.Config.JWTRefreshSecret, payload)); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("grant signed with the refresh secret: got err %v, want ErrInvalidToken", err)
	}
}

// TestGrantExpiryBoundary 确认两种 grant 在签发后 5 分钟之前有效、到达 5 分钟即失效。
func TestGrantExpiryBoundary(t *testing.T) {
	g := loadGolden(t)
	at := func(unix int64, nanos int64) *Tokens {
		return goldenTokens(g, 1800, func() time.Time { return time.Unix(unix, nanos) })
	}
	for _, kind := range []string{TypeReveal, TypeCard} {
		token, issued := issueGrantKind(t, at(grantIssuedAt, 0), kind)
		if issued.ExpiresAt != grantIssuedAt+GrantLifetimeSeconds || GrantLifetimeSeconds != 300 {
			t.Fatalf("%s: exp = %d, want iat + 300", kind, issued.ExpiresAt)
		}
		if _, err := at(grantIssuedAt+299, 0).VerifyGrant(token); err != nil {
			t.Errorf("%s: rejected at 4:59: %v", kind, err)
		}
		if _, err := at(grantIssuedAt+299, 999999999).VerifyGrant(token); err != nil {
			t.Errorf("%s: rejected just before 5:00: %v", kind, err)
		}
		if _, err := at(grantIssuedAt+300, 0).VerifyGrant(token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: at 5:00 got err %v, want ErrInvalidToken", kind, err)
		}
		if _, err := at(grantIssuedAt+301, 0).VerifyGrant(token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: at 5:01 got err %v, want ErrInvalidToken", kind, err)
		}
	}
	token, issued := issueGrantKind(t, at(grantIssuedAt, 700_000_000), TypeReveal)
	if issued.IssuedAt != grantIssuedAt || issued.ExpiresAt != grantIssuedAt+300 {
		t.Fatalf("sub-second issue time: iat=%d exp=%d", issued.IssuedAt, issued.ExpiresAt)
	}
	if _, err := at(grantIssuedAt+300, 0).VerifyGrant(token); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("grant issued at a sub-second instant outlived its exp: %v", err)
	}
}

// TestGrantCrossKindRejected 确认访问令牌、刷新令牌不能当 grant 用，grant 也不能当访问令牌或刷新令牌用，两个密钥相同时也是如此。
func TestGrantCrossKindRejected(t *testing.T) {
	g := loadGolden(t)
	setups := map[string]*Tokens{
		"distinct secrets": goldenTokens(g, 1800, fixedClock(grantIssuedAt)),
		"equal secrets": NewTokens(TokenConfig{
			AccessSecret: g.Config.JWTSecret, RefreshSecret: g.Config.JWTSecret, AccessLifetimeSeconds: 1800, Now: fixedClock(grantIssuedAt),
		}),
	}
	for name, tk := range setups {
		for _, kind := range []string{TypeAccess, TypeRefresh} {
			token, err := issueKind(tk, kind, "user-1", "alice", 4)
			if err != nil {
				t.Fatalf("%s: issue %s: %v", name, kind, err)
			}
			if _, err := tk.VerifyGrant(token); !errors.Is(err, ErrInvalidToken) {
				t.Errorf("%s: %s token accepted as a grant: %v", name, kind, err)
			}
		}
		for _, kind := range []string{TypeReveal, TypeCard} {
			token, _ := issueGrantKind(t, tk, kind)
			if _, err := tk.VerifyAccess(token); !errors.Is(err, ErrInvalidToken) {
				t.Errorf("%s: %s grant accepted as an access token: %v", name, kind, err)
			}
			if _, err := tk.VerifyRefresh(token); !errors.Is(err, ErrInvalidToken) {
				t.Errorf("%s: %s grant accepted as a refresh token: %v", name, kind, err)
			}
		}
	}
}

// TestGrantTamperedOrMalformedRejected 确认被篡改、格式错误或声明不合法的 grant 被拒绝。
func TestGrantTamperedOrMalformedRejected(t *testing.T) {
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(grantIssuedAt))
	token, _ := issueGrantKind(t, tk, TypeReveal)
	card, _ := issueGrantKind(t, tk, TypeCard)
	parts := strings.Split(token, ".")
	cardParts := strings.Split(card, ".")
	digest := SecondaryPasswordDigest(testSecondaryHash)
	reencode := func(payload string) string {
		return base64.RawURLEncoding.EncodeToString([]byte(payload))
	}
	const times = `"iat":1800000000,"exp":1800000300`
	tampered := map[string]string{
		"empty":             "",
		"garbage":           "not-a-grant",
		"two parts":         parts[0] + "." + parts[1],
		"no signature":      parts[0] + "." + parts[1] + ".",
		"bad signature":     parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2])),
		"forged subject":    parts[0] + "." + reencode(`{"typ":"reveal","sub":"user-2","sv":4,"sp":"`+digest+`",`+times+`}`) + "." + parts[2],
		"extended expiry":   parts[0] + "." + reencode(`{"typ":"reveal","sub":"user-1","sv":4,"sp":"`+digest+`","iat":1800000000,"exp":4000000000}`) + "." + parts[2],
		"card rebound":      cardParts[0] + "." + reencode(`{"typ":"card","sub":"user-1","sv":4,"sp":"`+digest+`","bid":"binding-2",`+times+`}`) + "." + cardParts[2],
		"reveal from card":  cardParts[0] + "." + reencode(`{"typ":"reveal","sub":"user-1","sv":4,"sp":"`+digest+`",`+times+`}`) + "." + cardParts[2],
		"trailing newline":  token + "\n",
		"card with garbage": card + "x",
	}
	for name, bad := range tampered {
		if _, err := tk.VerifyGrant(bad); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: got err %v, want ErrInvalidToken", name, err)
		}
	}
	sp := `"sp":"` + digest + `"`
	invalid := map[string]string{
		"missing typ":      `{"sub":"user-1","sv":4,` + sp + `,` + times + `}`,
		"access typ":       `{"typ":"access","sub":"user-1","sv":4,` + sp + `,` + times + `}`,
		"uppercase typ":    `{"typ":"REVEAL","sub":"user-1","sv":4,` + sp + `,` + times + `}`,
		"array typ":        `{"typ":["reveal"],"sub":"user-1","sv":4,` + sp + `,` + times + `}`,
		"missing subject":  `{"typ":"reveal","sv":4,` + sp + `,` + times + `}`,
		"empty subject":    `{"typ":"reveal","sub":"","sv":4,` + sp + `,` + times + `}`,
		"missing sv":       `{"typ":"reveal","sub":"user-1",` + sp + `,` + times + `}`,
		"string sv":        `{"typ":"reveal","sub":"user-1","sv":"4",` + sp + `,` + times + `}`,
		"fractional sv":    `{"typ":"reveal","sub":"user-1","sv":4.5,` + sp + `,` + times + `}`,
		"missing sp":       `{"typ":"reveal","sub":"user-1","sv":4,` + times + `}`,
		"empty sp":         `{"typ":"reveal","sub":"user-1","sv":4,"sp":"",` + times + `}`,
		"numeric sp":       `{"typ":"reveal","sub":"user-1","sv":4,"sp":1,` + times + `}`,
		"card without bid": `{"typ":"card","sub":"user-1","sv":4,` + sp + `,` + times + `}`,
		"card empty bid":   `{"typ":"card","sub":"user-1","sv":4,` + sp + `,"bid":"",` + times + `}`,
		"card numeric bid": `{"typ":"card","sub":"user-1","sv":4,` + sp + `,"bid":7,` + times + `}`,
		"reveal with bid":  `{"typ":"reveal","sub":"user-1","sv":4,` + sp + `,"bid":"binding-1",` + times + `}`,
		"reveal null bid":  `{"typ":"reveal","sub":"user-1","sv":4,` + sp + `,"bid":null,` + times + `}`,
		"missing expiry":   `{"typ":"reveal","sub":"user-1","sv":4,` + sp + `,"iat":1800000000}`,
		"string expiry":    `{"typ":"reveal","sub":"user-1","sv":4,` + sp + `,"iat":1800000000,"exp":"1800000300"}`,
		"not yet valid":    `{"typ":"reveal","sub":"user-1","sv":4,` + sp + `,"nbf":1800000100,` + times + `}`,
	}
	for name, payload := range invalid {
		if _, err := tk.VerifyGrant(signRaw(t, g.Config.JWTSecret, payload)); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: got err %v, want ErrInvalidToken", name, err)
		}
	}
	controls := map[string]Grant{
		`{"typ":"reveal","sub":"user-1","sv":4,` + sp + `,` + times + `}`: {
			Type: TypeReveal, Subject: "user-1", Version: 4, SecondaryPassword: digest, IssuedAt: 1800000000, ExpiresAt: 1800000300,
		},
		`{"typ":"card","sub":"user-1","sv":0,` + sp + `,"bid":"b",` + times + `}`: {
			Type: TypeCard, Subject: "user-1", SecondaryPassword: digest, BindingID: "b", IssuedAt: 1800000000, ExpiresAt: 1800000300,
		},
	}
	for payload, want := range controls {
		got, err := tk.VerifyGrant(signRaw(t, g.Config.JWTSecret, payload))
		if err != nil {
			t.Errorf("control grant %s rejected: %v", payload, err)
		} else if got != want {
			t.Errorf("control grant %s: claims = %+v, want %+v", payload, got, want)
		}
	}
}

// TestSecondaryPasswordDigest 确认 sp 是哈希的 SHA-256 的无填充 base64url，哈希变化时随之变化，同一明文重新哈希后也不同。
func TestSecondaryPasswordDigest(t *testing.T) {
	sum := sha256.Sum256([]byte(testSecondaryHash))
	want := base64.RawURLEncoding.EncodeToString(sum[:])
	got := SecondaryPasswordDigest(testSecondaryHash)
	if got != want || len(got) != 43 || strings.ContainsAny(got, "=+/") {
		t.Fatalf("digest = %q, want %q", got, want)
	}
	if SecondaryPasswordDigest(testSecondaryHash) != got {
		t.Fatal("digest is not deterministic")
	}
	first, second := fastHash(t, "mask-pass-1"), fastHash(t, "mask-pass-1")
	digests := map[string]string{
		"stored":         got,
		"rehashed first": SecondaryPasswordDigest(first),
		"rehashed again": SecondaryPasswordDigest(second),
		"other value":    SecondaryPasswordDigest(fastHash(t, "mask-pass-2")),
		"cleared":        SecondaryPasswordDigest(""),
	}
	seen := map[string]string{}
	for name, d := range digests {
		if other, ok := seen[d]; ok {
			t.Errorf("%s and %s share the digest %q", name, other, d)
		}
		seen[d] = name
	}
	g := loadGolden(t)
	tk := goldenTokens(g, 1800, fixedClock(grantIssuedAt))
	before, _, err := tk.IssueReveal("user-1", 4, first)
	if err != nil {
		t.Fatalf("IssueReveal: %v", err)
	}
	after, _, err := tk.IssueReveal("user-1", 4, second)
	if err != nil {
		t.Fatalf("IssueReveal: %v", err)
	}
	b, err := tk.VerifyGrant(before)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	a, err := tk.VerifyGrant(after)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if b.SecondaryPassword != SecondaryPasswordDigest(first) || a.SecondaryPassword != SecondaryPasswordDigest(second) || a.SecondaryPassword == b.SecondaryPassword {
		t.Errorf("sp did not follow the stored hash: before %q, after %q", b.SecondaryPassword, a.SecondaryPassword)
	}
}

// TestGrantErrorsDoNotLeakSecrets 确认 grant 校验错误的文本不含密钥或 grant 内容。
func TestGrantErrorsDoNotLeakSecrets(t *testing.T) {
	g := loadGolden(t)
	token, _ := issueGrantKind(t, goldenTokens(g, 1800, fixedClock(grantIssuedAt)), TypeCard)
	_, err := goldenTokens(g, 1800, fixedClock(grantIssuedAt+600)).VerifyGrant(token)
	if err == nil {
		t.Fatal("expired grant accepted")
	}
	msg := err.Error()
	for _, s := range []string{g.Config.JWTSecret, token, strings.Split(token, ".")[2], SecondaryPasswordDigest(testSecondaryHash)} {
		if strings.Contains(msg, s) {
			t.Errorf("error %q leaks sensitive data", msg)
		}
	}
}
