package config

import (
	"bytes"
	"errors"
	"fmt"
)

// KeyRotation 是 rotate-key 命令所需、已校验的配置。
type KeyRotation struct {
	DatabaseURL string
	CurrentKey  []byte
	NewKey      []byte
}

// LoadKeyRotation 读取 dir 下的 .env，以 lookup 提供的进程环境优先，只读取并校验 rotate-key 用到的变量。
func LoadKeyRotation(dir string, lookup LookupFunc) (KeyRotation, error) {
	merged, err := mergeDotEnv(dir, lookup)
	if err != nil {
		return KeyRotation{}, err
	}
	return ParseKeyRotation(merged)
}

// ParseKeyRotation 校验 ENCRYPTION_KEY 与 NEW_ENCRYPTION_KEY，拒绝无效、公开或与当前密钥相同的新密钥，错误信息点名变量而不含取值。
func ParseKeyRotation(lookup LookupFunc) (KeyRotation, error) {
	get := func(key string) string {
		value, _ := lookup(key)
		return value
	}
	cfg := KeyRotation{DatabaseURL: get("DATABASE_URL")}
	var errs []error
	current, err := parseEncryptionKey("ENCRYPTION_KEY", get("ENCRYPTION_KEY"))
	if err != nil {
		errs = append(errs, err)
	}
	next, err := parseEncryptionKey("NEW_ENCRYPTION_KEY", get("NEW_ENCRYPTION_KEY"))
	switch {
	case err != nil:
		errs = append(errs, err)
	case IsPublishedSecret(string(next)):
		errs = append(errs, errors.New("NEW_ENCRYPTION_KEY equals a value published in the WebTOTP examples; generate a new key, for example with `openssl rand -hex 16`"))
	case current != nil && bytes.Equal(current, next):
		errs = append(errs, errors.New("NEW_ENCRYPTION_KEY equals ENCRYPTION_KEY; set NEW_ENCRYPTION_KEY to a different key"))
	}
	if len(errs) > 0 {
		return KeyRotation{}, fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}
	cfg.CurrentKey = current
	cfg.NewKey = next
	return cfg, nil
}
