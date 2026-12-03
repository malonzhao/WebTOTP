package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// KeySize 是 ENCRYPTION_KEY 要求的字节数。
const KeySize = 32

// NonceSize 是每次加密使用的随机 nonce 字节数。
const NonceSize = 12

// TagSize 是 GCM 认证标签的字节数。
const TagSize = 16

// ErrMalformed 表示密文不是 `nonce:ciphertext:tag` 的合法十六进制形式。
var ErrMalformed = errors.New("secretbox: malformed ciphertext")

// ErrAuthentication 表示密文认证失败，可能是密钥不对或内容被篡改。
var ErrAuthentication = errors.New("secretbox: message authentication failed")

// Box 是以固定密钥做 AES-256-GCM 加解密的对象，可并发使用。
type Box struct {
	aead cipher.AEAD
}

// New 用 32 字节密钥构造 Box，长度不对时返回错误。
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("secretbox: key must be %d bytes, got %d", KeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secretbox: create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secretbox: create gcm: %w", err)
	}
	return &Box{aead: aead}, nil
}

// Encrypt 用新的随机 nonce 加密明文，返回小写十六进制的 `nonce:ciphertext:tag`。
func (b *Box) Encrypt(plaintext string) (string, error) {
	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secretbox: generate nonce: %w", err)
	}
	sealed := b.aead.Seal(nil, nonce, []byte(plaintext), nil)
	split := len(sealed) - TagSize
	return hex.EncodeToString(nonce) + ":" + hex.EncodeToString(sealed[:split]) + ":" + hex.EncodeToString(sealed[split:]), nil
}

// Decrypt 解析 `nonce:ciphertext:tag` 并解密，格式错误或认证失败时返回错误。
func (b *Box) Decrypt(encoded string) (string, error) {
	parts := strings.Split(encoded, ":")
	if len(parts) != 3 {
		return "", fmt.Errorf("%w: expected 3 parts, got %d", ErrMalformed, len(parts))
	}
	nonce, err := hex.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("%w: nonce is not hexadecimal", ErrMalformed)
	}
	if len(nonce) != NonceSize {
		return "", fmt.Errorf("%w: nonce must be %d bytes, got %d", ErrMalformed, NonceSize, len(nonce))
	}
	body, err := hex.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("%w: ciphertext is not hexadecimal", ErrMalformed)
	}
	tag, err := hex.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("%w: tag is not hexadecimal", ErrMalformed)
	}
	if len(tag) != TagSize {
		return "", fmt.Errorf("%w: tag must be %d bytes, got %d", ErrMalformed, TagSize, len(tag))
	}
	sealed := make([]byte, 0, len(body)+len(tag))
	sealed = append(sealed, body...)
	sealed = append(sealed, tag...)
	plaintext, err := b.aead.Open(nil, nonce, sealed, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrAuthentication, err)
	}
	return string(plaintext), nil
}
