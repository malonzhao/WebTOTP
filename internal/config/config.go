package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"regexp"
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

// MinAccessTokenTTL 是 JWT_EXPIRES_IN 允许的最短有效期。
const MinAccessTokenTTL = 60 * time.Second

// MaxAccessTokenTTL 是 JWT_EXPIRES_IN 允许的最长有效期。
const MaxAccessTokenTTL = 30 * 24 * time.Hour

// accessTokenTTLRange 是错误信息中描述 JWT_EXPIRES_IN 可接受范围的文字。
const accessTokenTTLRange = "between 60s and 30d"

// EncryptionKeySize 是 ENCRYPTION_KEY 按 UTF-8 编码后必须具有的字节数。
const EncryptionKeySize = 32

// bareNumberPattern 匹配不带单位、会被按毫秒解析的纯数字时长。
var bareNumberPattern = regexp.MustCompile(`^-?[0-9]*\.?[0-9]+$`)

// Config 是启动时一次性校验完成的服务器运行配置。
type Config struct {
	Port             int
	DatabaseURL      string
	EncryptionKey    []byte
	JWTSecret        string
	JWTRefreshSecret string
	// RefreshSecretDerived 表示 JWT_REFRESH_SECRET 未设置、JWTRefreshSecret 由 DeriveRefreshSecret 从 JWT_SECRET 派生。
	RefreshSecretDerived bool
	AccessTokenTTL       time.Duration
	FrontendURL          string
	WebDir               string
	// AdminPassword 是 ADMIN_PASSWORD 的原值，只在首次初始化时使用，空串表示未设置。
	AdminPassword string
	// TrustedProxies 是 TRUSTED_PROXIES 解析出的可信代理前缀。
	TrustedProxies []netip.Prefix
	// Weaknesses 是不阻止解析、但禁止初始化新数据库的密钥弱点。
	Weaknesses []Weakness
}

// LoadFromProcess 读取当前工作目录的 .env 并结合真实进程环境生成配置。
func LoadFromProcess() (Config, error) {
	return Load("", os.LookupEnv)
}

// Load 读取 dir 下的 .env，以 lookup 提供的进程环境优先，合并后校验并生成配置。
func Load(dir string, lookup LookupFunc) (Config, error) {
	merged, err := mergeDotEnv(dir, lookup)
	if err != nil {
		return Config{}, err
	}
	return Parse(merged)
}

// LoadPort 读取 dir 下的 .env，以 lookup 提供的进程环境优先，只校验并返回 PORT 指定的端口，未设置或为空时返回 DefaultPort。
func LoadPort(dir string, lookup LookupFunc) (int, error) {
	merged, err := mergeDotEnv(dir, lookup)
	if err != nil {
		return 0, err
	}
	raw, _ := merged("PORT")
	if raw == "" {
		return DefaultPort, nil
	}
	port, err := parsePort(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid configuration: %w", err)
	}
	return port, nil
}

// mergeDotEnv 读取 dir 下的 .env，返回先查 lookup、再查文件变量的合并查找函数。
func mergeDotEnv(dir string, lookup LookupFunc) (LookupFunc, error) {
	fileVars, err := ReadDotEnv(dir, lookup)
	if err != nil {
		return nil, fmt.Errorf("load configuration: %w", err)
	}
	return func(key string) (string, bool) {
		if value, ok := lookup(key); ok {
			return value, true
		}
		value, ok := fileVars[key]
		return value, ok
	}, nil
}

// Parse 从 lookup 读取各变量并校验，返回的错误会点名所有出错的变量且不含密钥值，密钥弱点放在 Config.Weaknesses 中单独返回。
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
		AdminPassword:  get("ADMIN_PASSWORD"),
	}
	var errs []error

	if raw := get("PORT"); raw != "" {
		port, err := parsePort(raw)
		if err != nil {
			errs = append(errs, err)
		}
		cfg.Port = port
	}

	if key, err := parseEncryptionKey("ENCRYPTION_KEY", get("ENCRYPTION_KEY")); err != nil {
		errs = append(errs, err)
	} else {
		cfg.EncryptionKey = key
	}

	cfg.JWTSecret = get("JWT_SECRET")
	if cfg.JWTSecret == "" {
		errs = append(errs, errors.New("JWT_SECRET is required"))
	}

	refreshSecret := get("JWT_REFRESH_SECRET")
	cfg.JWTRefreshSecret = refreshSecret
	if refreshSecret == "" {
		cfg.JWTRefreshSecret = DeriveRefreshSecret(cfg.JWTSecret)
		cfg.RefreshSecretDerived = true
	}

	if raw := get("JWT_EXPIRES_IN"); raw != "" {
		ttl, err := parseAccessTokenTTL(raw)
		if err != nil {
			errs = append(errs, err)
		}
		cfg.AccessTokenTTL = ttl
	}

	if raw := get("TRUSTED_PROXIES"); raw != "" {
		proxies, err := ParseTrustedProxies(raw)
		if err != nil {
			errs = append(errs, err)
		}
		cfg.TrustedProxies = proxies
	}

	if raw := get("FRONTEND_URL"); raw != "" {
		cfg.FrontendURL = raw
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}
	cfg.Weaknesses = secretWeaknesses(string(cfg.EncryptionKey), cfg.JWTSecret, refreshSecret)
	return cfg, nil
}

// parseEncryptionKey 要求名为 name 的变量是恰好 EncryptionKeySize 字节的有效 UTF-8，错误信息点名变量而不含取值。
func parseEncryptionKey(name, value string) ([]byte, error) {
	switch {
	case value == "":
		return nil, fmt.Errorf("%s is required", name)
	case len(value) != EncryptionKeySize:
		return nil, fmt.Errorf("%s must be exactly %d bytes in UTF-8, got %d", name, EncryptionKeySize, len(value))
	case !utf8.ValidString(value):
		return nil, fmt.Errorf("%s must be valid UTF-8", name)
	}
	return []byte(value), nil
}

// parseAccessTokenTTL 解析 JWT_EXPIRES_IN 并要求结果落在 [MinAccessTokenTTL, MaxAccessTokenTTL]，错误信息点名变量、给出范围并建议带单位的写法。
func parseAccessTokenTTL(raw string) (time.Duration, error) {
	ttl, err := ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("JWT_EXPIRES_IN must be a duration %s with a unit, such as 1800s: %w", accessTokenTTLRange, err)
	}
	if ttl >= MinAccessTokenTTL && ttl <= MaxAccessTokenTTL {
		return ttl, nil
	}
	hint := "use a value with a unit, such as 1800s"
	if bareNumberPattern.MatchString(raw) {
		hint = "a number without a unit is read as milliseconds; use a value with a unit, such as 1800s"
		if asSeconds, err := ParseDuration(raw + "s"); err == nil && asSeconds >= MinAccessTokenTTL && asSeconds <= MaxAccessTokenTTL {
			hint = fmt.Sprintf("a number without a unit is read as milliseconds; write %ss for %s seconds", raw, raw)
		}
	}
	return 0, fmt.Errorf("JWT_EXPIRES_IN must be %s, got %q (%s); %s", accessTokenTTLRange, raw, ttl, hint)
}

// parsePort 把 PORT 的取值解析为 1 到 65535 之间的十进制端口号。
func parsePort(raw string) (int, error) {
	port, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("PORT must be a decimal number between 1 and 65535, got %q", raw)
	}
	return int(port), nil
}
