package auth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
)

// RefreshLifetimeSeconds 是刷新令牌的固定有效秒数（7 天）。
const RefreshLifetimeSeconds int64 = 7 * 24 * 60 * 60

// encodedHeader 是 `{"alg":"HS256","typ":"JWT"}` 的 base64url 编码。
var encodedHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

// ErrInvalidToken 表示令牌格式、算法、签名、有效期或声明不合法。
var ErrInvalidToken = errors.New("auth: invalid token")

// Claims 是令牌携带的声明，字段顺序即签发时 payload 的键顺序。
type Claims struct {
	Subject   string `json:"sub"`
	Username  string `json:"username"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

// TokenConfig 是签发与校验令牌所需的密钥、有效期与时钟。
type TokenConfig struct {
	AccessSecret          string
	RefreshSecret         string
	AccessLifetimeSeconds int64
	Now                   func() time.Time
}

// Tokens 负责访问令牌与刷新令牌的签发和校验，可并发使用。
type Tokens struct {
	accessSecret          []byte
	refreshSecret         []byte
	accessLifetimeSeconds int64
	now                   func() time.Time
}

// NewTokens 按配置构造 Tokens，Now 为空时使用系统时钟。
func NewTokens(cfg TokenConfig) *Tokens {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Tokens{
		accessSecret:          []byte(cfg.AccessSecret),
		refreshSecret:         []byte(cfg.RefreshSecret),
		accessLifetimeSeconds: cfg.AccessLifetimeSeconds,
		now:                   now,
	}
}

// IssueAccess 用 JWT_SECRET 签发配置有效期的访问令牌。
func (t *Tokens) IssueAccess(userID, username string) (string, error) {
	token, err := sign(t.accessSecret, newClaims(userID, username, t.now().Unix(), t.accessLifetimeSeconds))
	if err != nil {
		return "", fmt.Errorf("auth: issue access token: %w", err)
	}
	return token, nil
}

// IssueRefresh 用 JWT_REFRESH_SECRET 签发 7 天有效的刷新令牌。
func (t *Tokens) IssueRefresh(userID, username string) (string, error) {
	token, err := sign(t.refreshSecret, newClaims(userID, username, t.now().Unix(), RefreshLifetimeSeconds))
	if err != nil {
		return "", fmt.Errorf("auth: issue refresh token: %w", err)
	}
	return token, nil
}

// VerifyAccess 校验访问令牌并返回其声明。
func (t *Tokens) VerifyAccess(token string) (Claims, error) {
	claims, err := t.verify(token, t.accessSecret)
	if err != nil {
		return Claims{}, fmt.Errorf("auth: verify access token: %w", err)
	}
	return claims, nil
}

// VerifyRefresh 校验刷新令牌并返回其声明。
func (t *Tokens) VerifyRefresh(token string) (Claims, error) {
	claims, err := t.verify(token, t.refreshSecret)
	if err != nil {
		return Claims{}, fmt.Errorf("auth: verify refresh token: %w", err)
	}
	return claims, nil
}

// newClaims 组装 exp 为 iat 加有效秒数的声明。
func newClaims(userID, username string, issuedAt, lifetimeSeconds int64) Claims {
	return Claims{Subject: userID, Username: username, IssuedAt: issuedAt, ExpiresAt: saturatingAdd(issuedAt, lifetimeSeconds)}
}

// saturatingAdd 返回 a 与 b 之和，溢出时取 int64 的上限或下限。
func saturatingAdd(a, b int64) int64 {
	switch {
	case b > 0 && a > math.MaxInt64-b:
		return math.MaxInt64
	case b < 0 && a < math.MinInt64-b:
		return math.MinInt64
	}
	return a + b
}

// sign 以 HS256 把声明序列化并签名为紧凑格式的 JWT。
func sign(secret []byte, c Claims) (string, error) {
	signingString := encodedHeader + "." + base64.RawURLEncoding.EncodeToString(c.marshalPayload())
	sig, err := jwt.SigningMethodHS256.Sign(signingString, secret)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return signingString + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// marshalPayload 按 sub、username、iat、exp 的顺序输出与 JSON.stringify 一致的 payload。
func (c Claims) marshalPayload() []byte {
	b := make([]byte, 0, 64+len(c.Subject)+len(c.Username))
	b = append(b, `{"sub":`...)
	b = appendJSString(b, c.Subject)
	b = append(b, `,"username":`...)
	b = appendJSString(b, c.Username)
	b = append(b, `,"iat":`...)
	b = strconv.AppendInt(b, c.IssuedAt, 10)
	b = append(b, `,"exp":`...)
	b = strconv.AppendInt(b, c.ExpiresAt, 10)
	return append(b, '}')
}

// appendJSString 按 JSON.stringify 的转义规则追加一个 JSON 字符串字面量。
func appendJSString(b []byte, s string) []byte {
	const hexDigits = "0123456789abcdef"
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			b = append(b, '\\', '"')
		case '\\':
			b = append(b, '\\', '\\')
		case '\b':
			b = append(b, '\\', 'b')
		case '\f':
			b = append(b, '\\', 'f')
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\t':
			b = append(b, '\\', 't')
		default:
			if c < 0x20 {
				b = append(b, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0x0f])
			} else {
				b = append(b, c)
			}
		}
	}
	return append(b, '"')
}

// numericDate 是只接受 JSON 数字的时间声明。
type numericDate struct {
	jwt.NumericDate
}

// UnmarshalJSON 拒绝以字符串表示的时间声明，其余交给 jwt.NumericDate 解析。
func (d *numericDate) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return errors.New("numeric date must be a JSON number")
	}
	return d.NumericDate.UnmarshalJSON(b)
}

// date 返回时间声明对应的 jwt.NumericDate，未出现时返回 nil。
func (d *numericDate) date() *jwt.NumericDate {
	if d == nil {
		return nil
	}
	return &d.NumericDate
}

// unix 返回时间声明的 Unix 秒，未出现时返回 0。
func (d *numericDate) unix() int64 {
	if d == nil {
		return 0
	}
	return d.Unix()
}

// tokenClaims 是解析令牌时使用的声明结构。
type tokenClaims struct {
	Subject   string       `json:"sub"`
	Username  string       `json:"username"`
	IssuedAt  *numericDate `json:"iat"`
	ExpiresAt *numericDate `json:"exp"`
	NotBefore *numericDate `json:"nbf"`
}

// GetExpirationTime 实现 jwt.Claims。
func (c *tokenClaims) GetExpirationTime() (*jwt.NumericDate, error) { return c.ExpiresAt.date(), nil }

// GetIssuedAt 实现 jwt.Claims。
func (c *tokenClaims) GetIssuedAt() (*jwt.NumericDate, error) { return c.IssuedAt.date(), nil }

// GetNotBefore 实现 jwt.Claims。
func (c *tokenClaims) GetNotBefore() (*jwt.NumericDate, error) { return c.NotBefore.date(), nil }

// GetIssuer 实现 jwt.Claims。
func (c *tokenClaims) GetIssuer() (string, error) { return "", nil }

// GetSubject 实现 jwt.Claims。
func (c *tokenClaims) GetSubject() (string, error) { return c.Subject, nil }

// GetAudience 实现 jwt.Claims。
func (c *tokenClaims) GetAudience() (jwt.ClaimStrings, error) { return nil, nil }

// verify 只接受以 secret 签名、未过期且 sub 非空的 HS256 令牌。
func (t *Tokens) verify(token string, secret []byte) (Claims, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(t.now),
		jwt.WithExpirationRequired(),
	)
	var parsed tokenClaims
	_, err := parser.ParseWithClaims(token, &parsed, func(*jwt.Token) (any, error) {
		return secret, nil
	})
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if parsed.Subject == "" {
		return Claims{}, fmt.Errorf("%w: missing subject", ErrInvalidToken)
	}
	return Claims{
		Subject:   parsed.Subject,
		Username:  parsed.Username,
		IssuedAt:  parsed.IssuedAt.unix(),
		ExpiresAt: parsed.ExpiresAt.unix(),
	}, nil
}
