package store

import (
	"crypto/rand"
	"fmt"
	"unicode/utf8"
)

// MinAdminPasswordLength 是首次初始化时 ADMIN_PASSWORD 至少需要的字符数。
const MinAdminPasswordLength = 12

// GeneratedAdminPasswordLength 是未设置 ADMIN_PASSWORD 时生成的管理员密码长度。
const GeneratedAdminPasswordLength = 20

// adminPasswordAlphabet 是生成管理员密码所用的字母数字字符集。
const adminPasswordAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// adminPasswordByteLimit 是可直接取模而无偏差的随机字节上界，即字符集长度不超过 256 的最大整数倍。
const adminPasswordByteLimit = 256 - 256%len(adminPasswordAlphabet)

// CheckAdminPassword 校验首次初始化使用的 ADMIN_PASSWORD 至少有 MinAdminPasswordLength 个 Unicode 字符，错误只点名变量而不含取值。
func CheckAdminPassword(password string) error {
	if n := utf8.RuneCountInString(password); n < MinAdminPasswordLength {
		return fmt.Errorf("ADMIN_PASSWORD must be at least %d characters, got %d", MinAdminPasswordLength, n)
	}
	return nil
}

// GenerateAdminPassword 用 crypto/rand 按拒绝采样生成 GeneratedAdminPasswordLength 位字母数字密码。
func GenerateAdminPassword() (string, error) {
	out := make([]byte, 0, GeneratedAdminPasswordLength)
	buf := make([]byte, 2*GeneratedAdminPasswordLength)
	for len(out) < GeneratedAdminPasswordLength {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("generate administrator password: %w", err)
		}
		for _, b := range buf {
			if int(b) >= adminPasswordByteLimit {
				continue
			}
			out = append(out, adminPasswordAlphabet[int(b)%len(adminPasswordAlphabet)])
			if len(out) == GeneratedAdminPasswordLength {
				break
			}
		}
	}
	return string(out), nil
}
