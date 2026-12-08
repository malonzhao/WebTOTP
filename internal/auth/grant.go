package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// GrantLifetimeSeconds 是 reveal grant 与 card grant 的固定有效秒数（5 分钟）。
const GrantLifetimeSeconds int64 = 5 * 60

// grant 声明 typ 的取值。
const (
	TypeReveal = "reveal"
	TypeCard   = "card"
)

// Grant 是 reveal grant 或 card grant 的声明，字段顺序即签发时 payload 的键顺序。
type Grant struct {
	Type              string `json:"typ"`
	Subject           string `json:"sub"`
	Version           int64  `json:"sv"`
	SecondaryPassword string `json:"sp"`
	BindingID         string `json:"bid,omitempty"`
	IssuedAt          int64  `json:"iat"`
	ExpiresAt         int64  `json:"exp"`
}

// grantClaims 是解析 grant 时使用的声明结构。
type grantClaims struct {
	registeredClaims
	Type              json.RawMessage `json:"typ"`
	Version           json.RawMessage `json:"sv"`
	SecondaryPassword json.RawMessage `json:"sp"`
	BindingID         json.RawMessage `json:"bid"`
}

// SecondaryPasswordDigest 返回二级密码哈希的 SHA-256 的无填充 base64url 编码，即 grant 的 sp 声明。
func SecondaryPasswordDigest(hash string) string {
	sum := sha256.Sum256([]byte(hash))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// IssueReveal 用访问令牌密钥签发 5 分钟有效、绑定会话版本与二级密码哈希的 reveal grant，返回令牌与其声明。
func (t *Tokens) IssueReveal(userID string, version int64, secondaryHash string) (string, Grant, error) {
	token, g, err := t.issueGrant(TypeReveal, userID, version, secondaryHash, "")
	if err != nil {
		return "", Grant{}, fmt.Errorf("auth: issue reveal grant: %w", err)
	}
	return token, g, nil
}

// IssueCard 用访问令牌密钥签发 5 分钟有效、只对绑定 bindingID 有效的 card grant，返回令牌与其声明。
func (t *Tokens) IssueCard(userID string, version int64, secondaryHash, bindingID string) (string, Grant, error) {
	if bindingID == "" {
		return "", Grant{}, errors.New("auth: issue card grant: empty binding id")
	}
	token, g, err := t.issueGrant(TypeCard, userID, version, secondaryHash, bindingID)
	if err != nil {
		return "", Grant{}, fmt.Errorf("auth: issue card grant: %w", err)
	}
	return token, g, nil
}

// VerifyGrant 校验 reveal grant 或 card grant 的签名、类型与有效期并返回其声明，sub、sv、sp、bid 由调用方比对。
func (t *Tokens) VerifyGrant(token string) (Grant, error) {
	g, err := t.verifyGrant(token)
	if err != nil {
		return Grant{}, fmt.Errorf("auth: verify grant: %w", err)
	}
	return g, nil
}

// issueGrant 以当前时刻组装 grant 声明并用访问令牌密钥签名。
func (t *Tokens) issueGrant(kind, userID string, version int64, secondaryHash, bindingID string) (string, Grant, error) {
	issuedAt := t.now().Unix()
	g := Grant{
		Type:              kind,
		Subject:           userID,
		Version:           version,
		SecondaryPassword: SecondaryPasswordDigest(secondaryHash),
		BindingID:         bindingID,
		IssuedAt:          issuedAt,
		ExpiresAt:         saturatingAdd(issuedAt, GrantLifetimeSeconds),
	}
	token, err := sign(t.accessSecret, g)
	if err != nil {
		return "", Grant{}, err
	}
	return token, g, nil
}

// verifyGrant 只接受以访问令牌密钥签名、未过期、typ 为 reveal 或 card 且声明齐全的 HS256 grant，card 必须带 bid，reveal 不得带 bid。
func (t *Tokens) verifyGrant(token string) (Grant, error) {
	var parsed grantClaims
	if err := t.parseSigned(token, t.accessSecret, &parsed); err != nil {
		return Grant{}, err
	}
	if parsed.Subject == "" {
		return Grant{}, fmt.Errorf("%w: missing subject", ErrInvalidToken)
	}
	kind, ok := stringClaim(parsed.Type)
	if !ok || kind != TypeReveal && kind != TypeCard {
		return Grant{}, fmt.Errorf("%w: token type is not a grant", ErrInvalidToken)
	}
	version, ok := integerClaim(parsed.Version)
	if !ok {
		return Grant{}, fmt.Errorf("%w: session version is not an integer", ErrInvalidToken)
	}
	digest, ok := stringClaim(parsed.SecondaryPassword)
	if !ok || digest == "" {
		return Grant{}, fmt.Errorf("%w: missing secondary password digest", ErrInvalidToken)
	}
	var bindingID string
	if kind == TypeCard {
		bindingID, ok = stringClaim(parsed.BindingID)
		if !ok || bindingID == "" {
			return Grant{}, fmt.Errorf("%w: card grant without binding id", ErrInvalidToken)
		}
	} else if parsed.BindingID != nil {
		return Grant{}, fmt.Errorf("%w: reveal grant with binding id", ErrInvalidToken)
	}
	return Grant{
		Type:              kind,
		Subject:           parsed.Subject,
		Version:           version,
		SecondaryPassword: digest,
		BindingID:         bindingID,
		IssuedAt:          parsed.IssuedAt.unix(),
		ExpiresAt:         parsed.ExpiresAt.unix(),
	}, nil
}
