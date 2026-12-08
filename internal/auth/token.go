package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// RefreshLifetimeSeconds 是刷新令牌的固定有效秒数（7 天）。
const RefreshLifetimeSeconds int64 = 7 * 24 * 60 * 60

// 令牌声明 typ 的取值。
const (
	TypeAccess  = "access"
	TypeRefresh = "refresh"
)

// tokenIDBytes 是 jti 所含随机字节数。
const tokenIDBytes = 16

// encodedHeader 是 `{"alg":"HS256","typ":"JWT"}` 的 base64url 编码。
var encodedHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

// ErrInvalidToken 表示令牌格式、算法、签名、有效期或声明不合法。
var ErrInvalidToken = errors.New("auth: invalid token")

// Claims 是令牌携带的声明，字段顺序即签发时 payload 的键顺序。
type Claims struct {
	Subject   string `json:"sub"`
	Username  string `json:"username"`
	Type      string `json:"typ"`
	ID        string `json:"jti"`
	Version   int64  `json:"sv"`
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

// IssueAccess 用 JWT_SECRET 签发配置有效期、携带会话版本 version 的访问令牌。
func (t *Tokens) IssueAccess(userID, username string, version int64) (string, error) {
	token, err := t.issue(t.accessSecret, TypeAccess, userID, username, version, t.accessLifetimeSeconds)
	if err != nil {
		return "", fmt.Errorf("auth: issue access token: %w", err)
	}
	return token, nil
}

// IssueRefresh 用刷新密钥签发 7 天有效、携带会话版本 version 的刷新令牌。
func (t *Tokens) IssueRefresh(userID, username string, version int64) (string, error) {
	token, err := t.issue(t.refreshSecret, TypeRefresh, userID, username, version, RefreshLifetimeSeconds)
	if err != nil {
		return "", fmt.Errorf("auth: issue refresh token: %w", err)
	}
	return token, nil
}

// VerifyAccess 校验访问令牌并返回其声明。
func (t *Tokens) VerifyAccess(token string) (Claims, error) {
	claims, err := t.verify(token, t.accessSecret, TypeAccess)
	if err != nil {
		return Claims{}, fmt.Errorf("auth: verify access token: %w", err)
	}
	return claims, nil
}

// VerifyRefresh 校验刷新令牌并返回其声明。
func (t *Tokens) VerifyRefresh(token string) (Claims, error) {
	claims, err := t.verify(token, t.refreshSecret, TypeRefresh)
	if err != nil {
		return Claims{}, fmt.Errorf("auth: verify refresh token: %w", err)
	}
	return claims, nil
}

// issue 以当前时刻和新的 jti 组装声明并签名。
func (t *Tokens) issue(secret []byte, kind, userID, username string, version, lifetimeSeconds int64) (string, error) {
	id, err := newTokenID()
	if err != nil {
		return "", err
	}
	issuedAt := t.now().Unix()
	return sign(secret, Claims{
		Subject:   userID,
		Username:  username,
		Type:      kind,
		ID:        id,
		Version:   version,
		IssuedAt:  issuedAt,
		ExpiresAt: saturatingAdd(issuedAt, lifetimeSeconds),
	})
}

// newTokenID 返回 16 个 crypto/rand 随机字节的无填充 base64url 编码。
func newTokenID() (string, error) {
	b := make([]byte, tokenIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token id: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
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
func sign(secret []byte, c any) (string, error) {
	payload, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("encode claims: %w", err)
	}
	signingString := encodedHeader + "." + base64.RawURLEncoding.EncodeToString(payload)
	sig, err := jwt.SigningMethodHS256.Sign(signingString, secret)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return signingString + "." + base64.RawURLEncoding.EncodeToString(sig), nil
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

// registeredClaims 是解析令牌与 grant 时共用的主体与时间声明。
type registeredClaims struct {
	Subject   string       `json:"sub"`
	IssuedAt  *numericDate `json:"iat"`
	ExpiresAt *numericDate `json:"exp"`
	NotBefore *numericDate `json:"nbf"`
}

// GetExpirationTime 实现 jwt.Claims。
func (c *registeredClaims) GetExpirationTime() (*jwt.NumericDate, error) {
	return c.ExpiresAt.date(), nil
}

// GetIssuedAt 实现 jwt.Claims。
func (c *registeredClaims) GetIssuedAt() (*jwt.NumericDate, error) { return c.IssuedAt.date(), nil }

// GetNotBefore 实现 jwt.Claims。
func (c *registeredClaims) GetNotBefore() (*jwt.NumericDate, error) { return c.NotBefore.date(), nil }

// GetIssuer 实现 jwt.Claims。
func (c *registeredClaims) GetIssuer() (string, error) { return "", nil }

// GetSubject 实现 jwt.Claims。
func (c *registeredClaims) GetSubject() (string, error) { return c.Subject, nil }

// GetAudience 实现 jwt.Claims。
func (c *registeredClaims) GetAudience() (jwt.ClaimStrings, error) { return nil, nil }

// tokenClaims 是解析令牌时使用的声明结构。
type tokenClaims struct {
	registeredClaims
	Username string          `json:"username"`
	Type     json.RawMessage `json:"typ"`
	ID       json.RawMessage `json:"jti"`
	Version  json.RawMessage `json:"sv"`
}

// stringClaim 把原始声明解析为 JSON 字符串，缺失或不是字符串时返回 false。
func stringClaim(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

// integerClaim 把原始声明解析为不含小数点与指数的 JSON 整数，缺失或不是整数时返回 false。
func integerClaim(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	for i, c := range raw {
		if (c < '0' || c > '9') && !(i == 0 && c == '-') {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseSigned 只接受以 secret 签名、带有 exp 且未过期的 HS256 令牌，并把声明解析进 claims。
func (t *Tokens) parseSigned(token string, secret []byte, claims jwt.Claims) error {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(t.now),
		jwt.WithExpirationRequired(),
	)
	_, err := parser.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return secret, nil
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return nil
}

// verify 只接受以 secret 签名、未过期、typ 等于 kind 且带有 sub、jti 与整数 sv 的 HS256 令牌。
func (t *Tokens) verify(token string, secret []byte, kind string) (Claims, error) {
	var parsed tokenClaims
	if err := t.parseSigned(token, secret, &parsed); err != nil {
		return Claims{}, err
	}
	if parsed.Subject == "" {
		return Claims{}, fmt.Errorf("%w: missing subject", ErrInvalidToken)
	}
	if typ, ok := stringClaim(parsed.Type); !ok || typ != kind {
		return Claims{}, fmt.Errorf("%w: token type is not %s", ErrInvalidToken, kind)
	}
	id, ok := stringClaim(parsed.ID)
	if !ok || id == "" {
		return Claims{}, fmt.Errorf("%w: missing token id", ErrInvalidToken)
	}
	version, ok := integerClaim(parsed.Version)
	if !ok {
		return Claims{}, fmt.Errorf("%w: session version is not an integer", ErrInvalidToken)
	}
	return Claims{
		Subject:   parsed.Subject,
		Username:  parsed.Username,
		Type:      kind,
		ID:        id,
		Version:   version,
		IssuedAt:  parsed.IssuedAt.unix(),
		ExpiresAt: parsed.ExpiresAt.unix(),
	}, nil
}
