package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
	"unicode/utf8"
)

// DefaultPort 是未设置 PORT 时监听的端口。
const DefaultPort = 8080

// DefaultAccessTokenTTL 是未设置 JWT_EXPIRES_IN 时 access token 的有效期。
const DefaultAccessTokenTTL = 1800 * time.Second

// DefaultFrontendURL 是未设置 FRONTEND_URL 时允许跨域访问的来源。
const DefaultFrontendURL = "http://localhost:5173"

// DefaultRefreshSecret 是未设置 JWT_REFRESH_SECRET 时沿用旧版本的 refresh token 签名回退值。
const DefaultRefreshSecret = "default-refresh-secret"

// EncryptionKeySize 是 ENCRYPTION_KEY 按 UTF-8 编码后必须具有的字节数。
const EncryptionKeySize = 32

// Config 是启动时一次性校验完成的服务器运行配置。
type Config struct {
	Port             int
	DatabaseURL      string
	EncryptionKey    []byte
	JWTSecret        string
	JWTRefreshSecret string
	// RefreshSecretIsFallback 表示 JWT_REFRESH_SECRET 未设置、正在使用 DefaultRefreshSecret。
	RefreshSecretIsFallback bool
	AccessTokenTTL          time.Duration
	FrontendURL             string
	WebDir                  string
}

// LoadFromProcess 读取当前工作目录的 .env 并结合真实进程环境生成配置。
func LoadFromProcess() (Config, error) {
	return Load("", os.LookupEnv)
}

// Load 读取 dir 下的 .env，以 lookup 提供的进程环境优先，合并后校验并生成配置。
func Load(dir string, lookup LookupFunc) (Config, error) {
	fileVars, err := ReadDotEnv(dir, lookup)
	if err != nil {
		return Config{}, fmt.Errorf("load configuration: %w", err)
	}
	return Parse(func(key string) (string, bool) {
		if value, ok := lookup(key); ok {
			return value, true
		}
		value, ok := fileVars[key]
		return value, ok
	})
}

// Parse 从 lookup 读取各变量并校验，返回的错误会点名所有出错的变量且不含密钥值。
func Parse(lookup LookupFunc) (Config, error) {
	get := func(key string) string {
		value, _ := lookup(key)
		return value
	}
	cfg := Config{
		Port:           DefaultPort,
		DatabaseURL:    get("DATABASE_URL"),
		AccessTokenTTL: DefaultAccessTokenTTL,
		FrontendURL:    DefaultFrontendURL,
		WebDir:         get("WEB_DIR"),
	}
	var errs []error

	if raw := get("PORT"); raw != "" {
		port, err := parsePort(raw)
		if err != nil {
			errs = append(errs, err)
		}
		cfg.Port = port
	}

	key := get("ENCRYPTION_KEY")
	switch {
	case key == "":
		errs = append(errs, errors.New("ENCRYPTION_KEY is required"))
	case len(key) != EncryptionKeySize:
		errs = append(errs, fmt.Errorf("ENCRYPTION_KEY must be exactly %d bytes in UTF-8, got %d", EncryptionKeySize, len(key)))
	case !utf8.ValidString(key):
		errs = append(errs, errors.New("ENCRYPTION_KEY must be valid UTF-8"))
	default:
		cfg.EncryptionKey = []byte(key)
	}

	cfg.JWTSecret = get("JWT_SECRET")
	if cfg.JWTSecret == "" {
		errs = append(errs, errors.New("JWT_SECRET is required"))
	}

	cfg.JWTRefreshSecret = get("JWT_REFRESH_SECRET")
	if cfg.JWTRefreshSecret == "" {
		cfg.JWTRefreshSecret = DefaultRefreshSecret
		cfg.RefreshSecretIsFallback = true
	}

	if raw := get("JWT_EXPIRES_IN"); raw != "" {
		ttl, err := ParseDuration(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("JWT_EXPIRES_IN: %w", err))
		}
		cfg.AccessTokenTTL = ttl
	}

	if raw := get("FRONTEND_URL"); raw != "" {
		cfg.FrontendURL = raw
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}
	return cfg, nil
}

// parsePort 把 PORT 的取值解析为 1 到 65535 之间的十进制端口号。
func parsePort(raw string) (int, error) {
	port, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("PORT must be a decimal number between 1 and 65535, got %q", raw)
	}
	return int(port), nil
}
