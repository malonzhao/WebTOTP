package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// validKey 是一个恰好 32 字节的 ASCII 加密密钥。
const validKey = "0123456789abcdef0123456789abcdef"

// testJWTSecret 是不构成弱点的测试用 JWT_SECRET。
const testJWTSecret = "config-test-access-secret-0123456789"

// testRefreshSecret 是不构成弱点的测试用 JWT_REFRESH_SECRET。
const testRefreshSecret = "config-test-refresh-secret-0123456789"

// mapLookup 把 map 包装为 LookupFunc。
func mapLookup(m map[string]string) LookupFunc {
	return func(key string) (string, bool) {
		value, ok := m[key]
		return value, ok
	}
}

// baseEnv 返回一组能通过校验的最小变量集合，并按 overrides 覆盖或删除（值为 nil 时删除）。
func baseEnv(overrides map[string]*string) map[string]string {
	env := map[string]string{
		"ENCRYPTION_KEY":     validKey,
		"JWT_SECRET":         testJWTSecret,
		"JWT_REFRESH_SECRET": testRefreshSecret,
	}
	for key, value := range overrides {
		if value == nil {
			delete(env, key)
		} else {
			env[key] = *value
		}
	}
	return env
}

// ptr 返回字符串的指针。
func ptr(s string) *string {
	return &s
}

// writeDotEnv 在临时目录写入 .env 并返回该目录。
func writeDotEnv(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, DotEnvFileName), []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	return dir
}

func TestParseEncryptionKey(t *testing.T) {
	tests := []struct {
		name    string
		key     *string
		wantErr bool
	}{
		{"32 ASCII characters", ptr(validKey), false},
		{"31 bytes", ptr(validKey[:31]), true},
		{"33 bytes", ptr(validKey + "x"), true},
		{"multibyte characters totalling 32 bytes", ptr("密钥密钥" + strings.Repeat("a", 20)), false},
		{"32 multibyte characters", ptr(strings.Repeat("密", 32)), true},
		{"empty", ptr(""), true},
		{"missing", nil, true},
		{"invalid UTF-8", ptr("\xff" + validKey[1:]), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse(mapLookup(baseEnv(map[string]*string{"ENCRYPTION_KEY": tc.key})))
			if tc.wantErr {
				if err == nil {
					t.Fatal("Parse succeeded, want error")
				}
				if !strings.Contains(err.Error(), "ENCRYPTION_KEY") {
					t.Fatalf("error %q does not name ENCRYPTION_KEY", err)
				}
				if tc.key != nil && *tc.key != "" && strings.Contains(err.Error(), *tc.key) {
					t.Fatalf("error %q contains the key value", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			if string(cfg.EncryptionKey) != *tc.key || len(cfg.EncryptionKey) != EncryptionKeySize {
				t.Fatalf("EncryptionKey = %q, want %q", cfg.EncryptionKey, *tc.key)
			}
		})
	}
}

func TestParseJWTSecret(t *testing.T) {
	tests := []struct {
		name   string
		secret *string
	}{
		{"missing", nil},
		{"empty", ptr("")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(mapLookup(baseEnv(map[string]*string{"JWT_SECRET": tc.secret})))
			if err == nil {
				t.Fatal("Parse succeeded, want error")
			}
			if !strings.Contains(err.Error(), "JWT_SECRET") {
				t.Fatalf("error %q does not name JWT_SECRET", err)
			}
		})
	}
}

func TestParseRefreshSecret(t *testing.T) {
	tests := []struct {
		name        string
		secret      *string
		wantSecret  string
		wantDerived bool
	}{
		{"missing", nil, DeriveRefreshSecret(testJWTSecret), true},
		{"empty", ptr(""), DeriveRefreshSecret(testJWTSecret), true},
		{"set", ptr("my-refresh-secret"), "my-refresh-secret", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse(mapLookup(baseEnv(map[string]*string{"JWT_REFRESH_SECRET": tc.secret})))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			if cfg.JWTRefreshSecret != tc.wantSecret {
				t.Fatalf("JWTRefreshSecret = %q, want %q", cfg.JWTRefreshSecret, tc.wantSecret)
			}
			if cfg.RefreshSecretDerived != tc.wantDerived {
				t.Fatalf("RefreshSecretDerived = %v, want %v", cfg.RefreshSecretDerived, tc.wantDerived)
			}
		})
	}
}

func TestParseAccessTokenTTL(t *testing.T) {
	tests := []struct {
		name        string
		value       *string
		want        time.Duration
		wantSeconds int64
		wantErr     bool
	}{
		{"missing", nil, 1800 * time.Second, 1800, false},
		{"empty", ptr(""), 1800 * time.Second, 1800, false},
		{"seconds", ptr("1800s"), 1800 * time.Second, 1800, false},
		{"minutes", ptr("30m"), 30 * time.Minute, 1800, false},
		{"hours", ptr("2h"), 2 * time.Hour, 7200, false},
		{"days", ptr("7d"), 7 * 24 * time.Hour, 604800, false},
		{"lower bound", ptr("60s"), 60 * time.Second, 60, false},
		{"upper bound", ptr("30d"), 30 * 24 * time.Hour, 2592000, false},
		{"bare milliseconds within range", ptr("60000"), 60 * time.Second, 60, false},
		{"bare number read as milliseconds", ptr("1800"), 0, 0, true},
		{"zero", ptr("0"), 0, 0, true},
		{"negative", ptr("-1h"), 0, 0, true},
		{"just below lower bound", ptr("59s"), 0, 0, true},
		{"above upper bound", ptr("31d"), 0, 0, true},
		{"saturated", ptr("1000y"), 0, 0, true},
		{"invalid", ptr("10x"), 0, 0, true},
		{"leading space", ptr(" 30m"), 0, 0, true},
		{"compound", ptr("1m30s"), 0, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse(mapLookup(baseEnv(map[string]*string{"JWT_EXPIRES_IN": tc.value})))
			if tc.wantErr {
				if err == nil {
					t.Fatal("Parse succeeded, want error")
				}
				for _, want := range []string{"JWT_EXPIRES_IN", "between 60s and 30d", "1800s"} {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("error %q does not contain %q", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			if cfg.AccessTokenTTL != tc.want {
				t.Fatalf("AccessTokenTTL = %v, want %v", cfg.AccessTokenTTL, tc.want)
			}
			if got := TokenLifetimeSeconds(cfg.AccessTokenTTL); got != tc.wantSeconds {
				t.Fatalf("TokenLifetimeSeconds = %d, want %d", got, tc.wantSeconds)
			}
		})
	}
}

func TestParsePort(t *testing.T) {
	tests := []struct {
		name    string
		value   *string
		want    int
		wantErr bool
	}{
		{"missing", nil, 8080, false},
		{"empty", ptr(""), 8080, false},
		{"valid", ptr("9000"), 9000, false},
		{"lowest", ptr("1"), 1, false},
		{"highest", ptr("65535"), 65535, false},
		{"zero", ptr("0"), 0, true},
		{"too large", ptr("65536"), 0, true},
		{"negative", ptr("-1"), 0, true},
		{"signed", ptr("+80"), 0, true},
		{"not a number", ptr("http"), 0, true},
		{"fraction", ptr("80.5"), 0, true},
		{"surrounding space", ptr(" 80"), 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse(mapLookup(baseEnv(map[string]*string{"PORT": tc.value})))
			if tc.wantErr {
				if err == nil {
					t.Fatal("Parse succeeded, want error")
				}
				if !strings.Contains(err.Error(), "PORT") {
					t.Fatalf("error %q does not name PORT", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			if cfg.Port != tc.want {
				t.Fatalf("Port = %d, want %d", cfg.Port, tc.want)
			}
		})
	}
}

// TestLoadPort 验证 LoadPort 先查进程环境再查 .env、缺省为 DefaultPort、不要求任何密钥变量，并在取值非法时点名 PORT。
func TestLoadPort(t *testing.T) {
	tests := []struct {
		name    string
		dotEnv  string
		env     map[string]string
		want    int
		wantErr string
	}{
		{name: "unset everywhere", want: DefaultPort},
		{name: "process environment", env: map[string]string{"PORT": "9000"}, want: 9000},
		{name: "dotenv", dotEnv: "PORT=3000\n", want: 3000},
		{name: "process environment wins", dotEnv: "PORT=3000\n", env: map[string]string{"PORT": "9000"}, want: 9000},
		{name: "empty process value", dotEnv: "PORT=3000\n", env: map[string]string{"PORT": ""}, want: DefaultPort},
		{name: "dotenv expansion", dotEnv: "BASE=70\nPORT=${BASE}00\n", want: 7000},
		{name: "invalid in dotenv", dotEnv: "PORT=eighty\n", wantErr: "PORT"},
		{name: "invalid in process environment", env: map[string]string{"PORT": "0"}, wantErr: "PORT"},
		{name: "malformed dotenv", dotEnv: "PORT\n", wantErr: DotEnvFileName},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.dotEnv != "" {
				dir = writeDotEnv(t, tc.dotEnv)
			}
			port, err := LoadPort(dir, mapLookup(tc.env))
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("LoadPort = %d, want an error", port)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error %q does not contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadPort error: %v", err)
			}
			if port != tc.want {
				t.Fatalf("LoadPort = %d, want %d", port, tc.want)
			}
		})
	}
}

func TestParseOptionalVariables(t *testing.T) {
	cfg, err := Parse(mapLookup(baseEnv(nil)))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if cfg.DatabaseURL != "" || cfg.WebDir != "" || cfg.FrontendURL != DefaultFrontendURL {
		t.Fatalf("defaults = %+v", cfg)
	}
	if DefaultFrontendURL != "http://localhost:5173" {
		t.Fatalf("DefaultFrontendURL = %q", DefaultFrontendURL)
	}
	cfg, err = Parse(mapLookup(baseEnv(map[string]*string{
		"DATABASE_URL": ptr("file:/root/.otp/otp.db"),
		"WEB_DIR":      ptr("/srv/web"),
		"FRONTEND_URL": ptr("https://totp.example.com"),
	})))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if cfg.DatabaseURL != "file:/root/.otp/otp.db" || cfg.WebDir != "/srv/web" || cfg.FrontendURL != "https://totp.example.com" {
		t.Fatalf("configured values = %+v", cfg)
	}
}

func TestParseReportsAllErrorsWithoutSecrets(t *testing.T) {
	env := map[string]string{
		"ENCRYPTION_KEY": "short-secret-key-value",
		"JWT_EXPIRES_IN": "soon",
		"PORT":           "eighty",
	}
	_, err := Parse(mapLookup(env))
	if err == nil {
		t.Fatal("Parse succeeded, want error")
	}
	for _, name := range []string{"ENCRYPTION_KEY", "JWT_SECRET", "JWT_EXPIRES_IN", "PORT"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
	if strings.Contains(err.Error(), env["ENCRYPTION_KEY"]) {
		t.Errorf("error %q contains the key value", err)
	}
}

func TestLoadDotEnvScenarios(t *testing.T) {
	t.Run("value only in .env", func(t *testing.T) {
		dir := writeDotEnv(t, "JWT_SECRET=from-dotenv\n")
		cfg, err := Load(dir, mapLookup(baseEnv(map[string]*string{"JWT_SECRET": nil})))
		if err != nil {
			t.Fatalf("Load error: %v", err)
		}
		if cfg.JWTSecret != "from-dotenv" {
			t.Fatalf("JWTSecret = %q, want from-dotenv", cfg.JWTSecret)
		}
	})
	t.Run("value in both places", func(t *testing.T) {
		dir := writeDotEnv(t, "PORT=3000\n")
		cfg, err := Load(dir, mapLookup(baseEnv(map[string]*string{"PORT": ptr("9000")})))
		if err != nil {
			t.Fatalf("Load error: %v", err)
		}
		if cfg.Port != 9000 {
			t.Fatalf("Port = %d, want 9000", cfg.Port)
		}
	})
	t.Run("empty process value still wins", func(t *testing.T) {
		dir := writeDotEnv(t, "JWT_REFRESH_SECRET=from-dotenv\n")
		cfg, err := Load(dir, mapLookup(baseEnv(map[string]*string{"JWT_REFRESH_SECRET": ptr("")})))
		if err != nil {
			t.Fatalf("Load error: %v", err)
		}
		if !cfg.RefreshSecretDerived {
			t.Fatalf("JWTRefreshSecret = %q, want derived", cfg.JWTRefreshSecret)
		}
	})
	t.Run("no .env file", func(t *testing.T) {
		cfg, err := Load(t.TempDir(), mapLookup(baseEnv(nil)))
		if err != nil {
			t.Fatalf("Load error: %v", err)
		}
		if cfg.JWTSecret != testJWTSecret {
			t.Fatalf("JWTSecret = %q", cfg.JWTSecret)
		}
	})
	t.Run("full configuration from .env", func(t *testing.T) {
		dir := writeDotEnv(t, strings.Join([]string{
			"ENCRYPTION_KEY=abcdefghijklmnopqrstuvwxyz123456",
			"JWT_SECRET=webtotp_secret_key",
			"JWT_EXPIRES_IN=1800s",
			"DATABASE_URL=file:${HOME}/.otp/otp.db",
		}, "\n"))
		cfg, err := Load(dir, mapLookup(map[string]string{"HOME": "/home/tester"}))
		if err != nil {
			t.Fatalf("Load error: %v", err)
		}
		if cfg.DatabaseURL != "file:/home/tester/.otp/otp.db" {
			t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
		}
		if string(cfg.EncryptionKey) != "abcdefghijklmnopqrstuvwxyz123456" || cfg.AccessTokenTTL != 1800*time.Second {
			t.Fatalf("cfg = %+v", cfg)
		}
		if !cfg.RefreshSecretDerived {
			t.Fatal("RefreshSecretDerived = false, want true")
		}
		if len(cfg.Weaknesses) == 0 {
			t.Fatal("published example values produced no weaknesses")
		}
	})
	t.Run("malformed .env fails", func(t *testing.T) {
		dir := writeDotEnv(t, "JWT_SECRET=ok\nnot a variable\n")
		_, err := Load(dir, mapLookup(baseEnv(nil)))
		if err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Fatalf("Load error = %v, want line 2", err)
		}
	})
	t.Run("unreadable .env path fails", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, DotEnvFileName), 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if _, err := Load(dir, mapLookup(baseEnv(nil))); err == nil {
			t.Fatal("Load succeeded, want error")
		}
	})
}

func TestLoadFromProcess(t *testing.T) {
	t.Chdir(writeDotEnv(t, "JWT_SECRET=from-dotenv\nPORT=3000\n"))
	t.Setenv("ENCRYPTION_KEY", validKey)
	t.Setenv("PORT", "9000")
	t.Setenv("JWT_REFRESH_SECRET", "refresh")
	t.Setenv("JWT_EXPIRES_IN", "")
	t.Setenv("JWT_SECRET", "")
	if err := os.Unsetenv("JWT_SECRET"); err != nil {
		t.Fatalf("unset JWT_SECRET: %v", err)
	}
	cfg, err := LoadFromProcess()
	if err != nil {
		t.Fatalf("LoadFromProcess error: %v", err)
	}
	if cfg.Port != 9000 {
		t.Fatalf("Port = %d, want 9000", cfg.Port)
	}
	if cfg.JWTSecret != "from-dotenv" {
		t.Fatalf("JWTSecret = %q, want from-dotenv", cfg.JWTSecret)
	}
}
