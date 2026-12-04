package config

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
)

// MinJWTSecretBytes 是 JWT 密钥不被视为弱点所需的最少字节数。
const MinJWTSecretBytes = 32

// refreshKeyDerivationLabel 是从 JWT_SECRET 派生 refresh 密钥时作为 HMAC 消息的固定标签。
const refreshKeyDerivationLabel = "webtotp/refresh-token-key/v1"

// PlaceholderEncryptionKey 是示例文件中 ENCRYPTION_KEY 的占位值，恰好 32 字节。
const PlaceholderEncryptionKey = "CHANGE_ME_32_BYTE_ENCRYPTION_KEY"

// PlaceholderJWTSecret 是示例文件中 JWT_SECRET 的占位值。
const PlaceholderJWTSecret = "CHANGE_ME_JWT_SECRET_AT_LEAST_32_BYTES"

// PlaceholderJWTRefreshSecret 是示例文件中 JWT_REFRESH_SECRET 的占位值。
const PlaceholderJWTRefreshSecret = "CHANGE_ME_JWT_REFRESH_SECRET_AT_LEAST_32_BYTES"

// PlaceholderAdminPassword 是示例文件中 ADMIN_PASSWORD 的占位值。
const PlaceholderAdminPassword = "CHANGE_ME_ADMIN_PASSWORD"

// PublishedSecrets 是本仓库示例与文档中出现过的全部密钥取值，以及早期版本内置的 refresh 回退值。
var PublishedSecrets = []string{
	"abcdefghijklmnopqrstuvwxyz123456",
	"web_otp_secret_key",
	"web_otp_refresh_secret_key",
	"webotp_secret_key",
	"webotp_refresh_secret_key",
	"webtotp_secret_key",
	"webtotp_refresh_secret_key",
	"default-refresh-secret",
	PlaceholderEncryptionKey,
	PlaceholderJWTSecret,
	PlaceholderJWTRefreshSecret,
	PlaceholderAdminPassword,
}

// IsPublishedSecret 判断 value 是否是 PublishedSecrets 中的某个公开值。
func IsPublishedSecret(value string) bool {
	return slices.Contains(PublishedSecrets, value)
}

// DeriveRefreshSecret 返回未设置 JWT_REFRESH_SECRET 时使用的 refresh 密钥，即以 jwtSecret 为键对固定标签做 HMAC-SHA256 后的十六进制串。
func DeriveRefreshSecret(jwtSecret string) string {
	mac := hmac.New(sha256.New, []byte(jwtSecret))
	mac.Write([]byte(refreshKeyDerivationLabel))
	return hex.EncodeToString(mac.Sum(nil))
}

// Weakness 是一项不妨碍解析、但禁止初始化新数据库的密钥弱点，描述只点名变量而不含取值。
type Weakness struct {
	Variables []string
	Problem   string
	Remedy    string
}

// encryptionKeyRemedy 是 ENCRYPTION_KEY 弱点的处理建议。
const encryptionKeyRemedy = "generate a new key (for example with `openssl rand -hex 16`) and re-encrypt the stored secrets with `webtotp rotate-key`"

// jwtSecretRemedy 是 JWT 密钥弱点的处理建议。
const jwtSecretRemedy = "set a new random value of at least 32 bytes (for example with `openssl rand -hex 32`); users sign in again afterwards"

// secretWeaknesses 收集 ENCRYPTION_KEY、JWT_SECRET 与已设置的 JWT_REFRESH_SECRET 的弱点，encryptionKey 为空表示该变量已因硬错误被拒绝。
func secretWeaknesses(encryptionKey, jwtSecret, refreshSecret string) []Weakness {
	var out []Weakness
	if encryptionKey != "" && IsPublishedSecret(encryptionKey) {
		out = append(out, Weakness{
			Variables: []string{"ENCRYPTION_KEY"},
			Problem:   "ENCRYPTION_KEY equals a value published in the WebTOTP examples",
			Remedy:    encryptionKeyRemedy,
		})
	}
	for _, s := range []struct {
		name  string
		value string
	}{{"JWT_SECRET", jwtSecret}, {"JWT_REFRESH_SECRET", refreshSecret}} {
		if s.value == "" {
			continue
		}
		if IsPublishedSecret(s.value) {
			out = append(out, Weakness{
				Variables: []string{s.name},
				Problem:   s.name + " equals a value published in the WebTOTP examples",
				Remedy:    jwtSecretRemedy,
			})
		}
		if len(s.value) < MinJWTSecretBytes {
			out = append(out, Weakness{
				Variables: []string{s.name},
				Problem:   fmt.Sprintf("%s is shorter than %d bytes", s.name, MinJWTSecretBytes),
				Remedy:    jwtSecretRemedy,
			})
		}
	}
	if jwtSecret != "" && refreshSecret != "" && jwtSecret == refreshSecret {
		out = append(out, Weakness{
			Variables: []string{"JWT_SECRET", "JWT_REFRESH_SECRET"},
			Problem:   "JWT_SECRET and JWT_REFRESH_SECRET are equal",
			Remedy:    "give JWT_REFRESH_SECRET its own random value of at least 32 bytes; users sign in again afterwards",
		})
	}
	return out
}
