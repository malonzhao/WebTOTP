package auth

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// PasswordCost 是新密码哈希使用的 bcrypt cost。
const PasswordCost = 12

// dummyPasswordBytes 是 dummy 哈希所用随机密码的字节数。
const dummyPasswordBytes = 32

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

// HashPassword 以 PasswordCost 计算密码的 `$2b$` 格式 bcrypt 哈希，超过 72 字节的部分被忽略。
func HashPassword(password string) (string, error) {
	return hashPassword(password, PasswordCost)
}

// hashPassword 以给定 cost 计算密码的 `$2b$` 格式 bcrypt 哈希，超过 72 字节的部分被忽略。
func hashPassword(password string, cost int) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(truncatePassword(password), cost)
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

// PasswordHashCost 返回 bcrypt 哈希中记录的 cost，哈希格式错误时返回错误。
func PasswordHashCost(hash string) (int, error) {
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		return 0, fmt.Errorf("auth: read password hash cost: %w", err)
	}
	return cost, nil
}

// dummyPasswordHash 在首次调用时生成并缓存 dummy 哈希。
var dummyPasswordHash = sync.OnceValues(func() (string, error) {
	password := make([]byte, dummyPasswordBytes)
	if _, err := rand.Read(password); err != nil {
		return "", fmt.Errorf("auth: generate dummy password: %w", err)
	}
	hash, err := hashPassword(string(password), PasswordCost)
	if err != nil {
		return "", fmt.Errorf("auth: generate dummy password hash: %w", err)
	}
	return hash, nil
})

// DummyPasswordHash 返回进程内唯一、以 PasswordCost 计算的随机密码哈希，供未知或停用用户登录时做等时比较。
func DummyPasswordHash() (string, error) {
	return dummyPasswordHash()
}
