package auth

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// PasswordCost 是新密码哈希使用的 bcrypt cost。
const PasswordCost = 10

// maxPasswordBytes 是 bcrypt 实际参与运算的密码字节上限。
const maxPasswordBytes = 72

// hashLength 是 bcrypt 哈希字符串的固定长度。
const hashLength = 60

// saltEnd 是哈希字符串中 22 个盐字符之后的位置。
const saltEnd = 29

// bcryptAlphabet 是 bcrypt 使用的 base64 字母表。
const bcryptAlphabet = "./ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// truncatePassword 返回密码的前 72 个字节。
func truncatePassword(password string) []byte {
	b := []byte(password)
	if len(b) > maxPasswordBytes {
		b = b[:maxPasswordBytes]
	}
	return b
}

// HashPassword 以 cost 10 计算密码的 `$2b$` 格式 bcrypt 哈希，超过 72 字节的部分被忽略。
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(truncatePassword(password), PasswordCost)
	if err != nil {
		return "", fmt.Errorf("auth: hash password: %w", err)
	}
	if !strings.HasPrefix(string(hash), "$2a$") {
		return "", errors.New("auth: hash password: unexpected bcrypt version")
	}
	hash[2] = 'b'
	return string(hash), nil
}

// VerifyPassword 判断密码是否与 `$2a$` 或 `$2b$` 格式的 bcrypt 哈希匹配，哈希格式错误时返回 false。
func VerifyPassword(hash, password string) bool {
	if len(hash) != hashLength || !strings.HasPrefix(hash, "$2a$") && !strings.HasPrefix(hash, "$2b$") {
		return false
	}
	if i := strings.IndexByte(bcryptAlphabet, hash[saltEnd-1]); i < 0 || i&0x0f != 0 {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), truncatePassword(password)) == nil
}
