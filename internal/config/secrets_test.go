package config

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/secretbox"
)

// exampleFiles 是相对仓库根目录、会被扫描密钥赋值的示例与文档文件。
var exampleFiles = []string{
	"docker/docker-compose.yaml",
	"docker/.env.example",
	".env.example",
	"web/.env.example",
	"README.md",
	"README.zh-CN.md",
}

// scannedSecretVariables 是扫描示例文件时关心的变量名。
const scannedSecretVariables = `ENCRYPTION_KEY|NEW_ENCRYPTION_KEY|JWT_SECRET|JWT_REFRESH_SECRET|ADMIN_PASSWORD`

// envAssignmentPattern 匹配行内任意位置的 KEY=value 写法，含 `- KEY=`、`-e KEY=`、`ENV KEY=` 与带引号的键。
var envAssignmentPattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])["']?(` + scannedSecretVariables + `)["']?[ \t]*=[ \t]*(.*)$`)

// yamlAssignmentPattern 匹配行首的 KEY: value 写法，含列表项与带引号的键。
var yamlAssignmentPattern = regexp.MustCompile(`^[ \t]*(?:-[ \t]*)?["']?(` + scannedSecretVariables + `)["']?[ \t]*:[ \t]*(.*)$`)

// secretAssignment 是示例文件里一处密钥变量赋值。
type secretAssignment struct {
	line     int
	variable string
	value    string
}

// scanSecretAssignments 找出 content 中所有密钥变量的字面赋值，跳过空值与以 $ 开头的变量引用。
func scanSecretAssignments(content string) []secretAssignment {
	var out []secretAssignment
	for i, line := range strings.Split(content, "\n") {
		for _, pattern := range []*regexp.Regexp{envAssignmentPattern, yamlAssignmentPattern} {
			m := pattern.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			value := assignmentValue(m[2])
			if value == "" || strings.HasPrefix(value, "$") {
				continue
			}
			out = append(out, secretAssignment{line: i + 1, variable: m[1], value: value})
		}
	}
	return out
}

// assignmentValue 取出赋值右侧的值：带引号时取到配对引号为止，否则取到空白、反引号或行尾续行符为止。
func assignmentValue(rest string) string {
	if rest == "" {
		return ""
	}
	if q := rest[0]; q == '"' || q == '\'' {
		if end := strings.IndexByte(rest[1:], q); end >= 0 {
			return rest[1 : 1+end]
		}
		return rest[1:]
	}
	if end := strings.IndexAny(rest, " \t`\\"); end >= 0 {
		return rest[:end]
	}
	return strings.TrimRight(rest, "\r")
}

func TestScanSecretAssignments(t *testing.T) {
	content := strings.Join([]string{
		"ENCRYPTION_KEY=plain-env-value",
		"      - JWT_SECRET=compose-list-value",
		"  -e JWT_REFRESH_SECRET=docker-run-value \\",
		"docker run -d -e ADMIN_PASSWORD='single-quoted value' image",
		`ENV JWT_SECRET="double-quoted"`,
		"      ENCRYPTION_KEY: yaml-map-value",
		`  "JWT_SECRET": "quoted-key-value"`,
		"export JWT_REFRESH_SECRET=exported-value # comment",
		"Run with `ADMIN_PASSWORD=inline-code` once.",
		"ENCRYPTION_KEY=",
		"      - JWT_SECRET=${JWT_SECRET}",
		"      JWT_REFRESH_SECRET: ${JWT_REFRESH_SECRET:?set it in .env}",
		"ADMIN_PASSWORD=$(openssl rand -hex 12)",
		"      - ENCRYPTION_KEY",
		"Configure `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` as described above.",
		"NEW_ENCRYPTION_KEY_SUFFIX=not-scanned",
		"MY_JWT_SECRET=not-scanned",
		"JWT_EXPIRES_IN=1800s",
		"NEW_ENCRYPTION_KEY=new-env-value",
		"  -e NEW_ENCRYPTION_KEY=new-docker-run-value \\",
		"      NEW_ENCRYPTION_KEY: new-yaml-value",
		`docker compose run --rm -e NEW_ENCRYPTION_KEY="$NEW_KEY" webtotp rotate-key`,
		"OLD_NEW_ENCRYPTION_KEY=not-scanned",
	}, "\n")
	want := []secretAssignment{
		{1, "ENCRYPTION_KEY", "plain-env-value"},
		{2, "JWT_SECRET", "compose-list-value"},
		{3, "JWT_REFRESH_SECRET", "docker-run-value"},
		{4, "ADMIN_PASSWORD", "single-quoted value"},
		{5, "JWT_SECRET", "double-quoted"},
		{6, "ENCRYPTION_KEY", "yaml-map-value"},
		{7, "JWT_SECRET", "quoted-key-value"},
		{8, "JWT_REFRESH_SECRET", "exported-value"},
		{9, "ADMIN_PASSWORD", "inline-code"},
		{19, "NEW_ENCRYPTION_KEY", "new-env-value"},
		{20, "NEW_ENCRYPTION_KEY", "new-docker-run-value"},
		{21, "NEW_ENCRYPTION_KEY", "new-yaml-value"},
	}
	if got := scanSecretAssignments(content); !reflect.DeepEqual(got, want) {
		t.Fatalf("scanSecretAssignments =\n %v\nwant\n %v", got, want)
	}
}

// TestPublishedSecretsCoverExamples 确认示例与文档文件中的每个密钥赋值都在 PublishedSecrets 中，且没有给 ADMIN_PASSWORD 赋任何值。
func TestPublishedSecretsCoverExamples(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, name := range exampleFiles {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, a := range scanSecretAssignments(string(data)) {
			if a.variable == "ADMIN_PASSWORD" {
				t.Errorf("%s:%d assigns ADMIN_PASSWORD a value; examples must leave it unset because the server does not reject published administrator passwords", name, a.line)
				continue
			}
			if !IsPublishedSecret(a.value) {
				t.Errorf("%s:%d assigns %s a value that is not in config.PublishedSecrets", name, a.line, a.variable)
			}
		}
	}
}

func TestPublishedSecretsContents(t *testing.T) {
	for _, v := range []string{
		"abcdefghijklmnopqrstuvwxyz123456",
		"webtotp_secret_key",
		"webtotp_refresh_secret_key",
		"default-refresh-secret",
	} {
		if !IsPublishedSecret(v) {
			t.Errorf("%q is not in PublishedSecrets", v)
		}
	}
	if IsPublishedSecret(validKey) || IsPublishedSecret("") {
		t.Error("IsPublishedSecret reports an unpublished value")
	}
	if n := len(PlaceholderEncryptionKey); n != secretbox.KeySize {
		t.Errorf("PlaceholderEncryptionKey has %d bytes, want %d", n, secretbox.KeySize)
	}
	for _, p := range []string{PlaceholderJWTSecret, PlaceholderJWTRefreshSecret} {
		if len(p) < MinJWTSecretBytes {
			t.Errorf("placeholder %q is shorter than %d bytes", p, MinJWTSecretBytes)
		}
	}
	if PlaceholderJWTSecret == PlaceholderJWTRefreshSecret {
		t.Error("JWT placeholders are equal")
	}
	seen := map[string]bool{}
	for _, v := range PublishedSecrets {
		if seen[v] {
			t.Errorf("PublishedSecrets lists %q twice", v)
		}
		seen[v] = true
	}
}

// TestPlaceholdersAreReportedAsPublished 确认原样使用占位值时报告的是公开值而不是长度或相等问题。
func TestPlaceholdersAreReportedAsPublished(t *testing.T) {
	cfg, err := Parse(mapLookup(map[string]string{
		"ENCRYPTION_KEY":     PlaceholderEncryptionKey,
		"JWT_SECRET":         PlaceholderJWTSecret,
		"JWT_REFRESH_SECRET": PlaceholderJWTRefreshSecret,
	}))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	var problems []string
	for _, w := range cfg.Weaknesses {
		problems = append(problems, w.Problem)
	}
	want := []string{
		"ENCRYPTION_KEY equals a value published in the WebTOTP examples",
		"JWT_SECRET equals a value published in the WebTOTP examples",
		"JWT_REFRESH_SECRET equals a value published in the WebTOTP examples",
	}
	if !slices.Equal(problems, want) {
		t.Fatalf("weaknesses = %q, want %q", problems, want)
	}
}

func TestParseWeaknesses(t *testing.T) {
	short := "short-but-unpublished-secret"
	tests := []struct {
		name      string
		overrides map[string]*string
		want      [][]string
	}{
		{"strong secrets", nil, nil},
		{"published encryption key", map[string]*string{"ENCRYPTION_KEY": ptr("abcdefghijklmnopqrstuvwxyz123456")}, [][]string{{"ENCRYPTION_KEY"}}},
		{"published and short access secret", map[string]*string{"JWT_SECRET": ptr("webtotp_secret_key")}, [][]string{{"JWT_SECRET"}, {"JWT_SECRET"}}},
		{"short refresh secret", map[string]*string{"JWT_REFRESH_SECRET": ptr(short)}, [][]string{{"JWT_REFRESH_SECRET"}}},
		{"equal secrets", map[string]*string{"JWT_REFRESH_SECRET": ptr(testJWTSecret)}, [][]string{{"JWT_SECRET", "JWT_REFRESH_SECRET"}}},
		{"derived refresh secret is not weak", map[string]*string{"JWT_REFRESH_SECRET": nil}, nil},
		{"fallback constant as refresh secret", map[string]*string{"JWT_REFRESH_SECRET": ptr("default-refresh-secret")}, [][]string{{"JWT_REFRESH_SECRET"}, {"JWT_REFRESH_SECRET"}}},
		{"old compose values", map[string]*string{
			"ENCRYPTION_KEY":     ptr("abcdefghijklmnopqrstuvwxyz123456"),
			"JWT_SECRET":         ptr("webtotp_secret_key"),
			"JWT_REFRESH_SECRET": ptr("webtotp_refresh_secret_key"),
		}, [][]string{{"ENCRYPTION_KEY"}, {"JWT_SECRET"}, {"JWT_SECRET"}, {"JWT_REFRESH_SECRET"}, {"JWT_REFRESH_SECRET"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := baseEnv(tc.overrides)
			cfg, err := Parse(mapLookup(env))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			var got [][]string
			for _, w := range cfg.Weaknesses {
				got = append(got, w.Variables)
				text := w.Problem + " " + w.Remedy
				for _, name := range w.Variables {
					if !strings.Contains(w.Problem, name) {
						t.Errorf("problem %q does not name %s", w.Problem, name)
					}
				}
				for _, key := range []string{"ENCRYPTION_KEY", "JWT_SECRET", "JWT_REFRESH_SECRET"} {
					if v := env[key]; v != "" && strings.Contains(text, v) {
						t.Errorf("weakness %q contains the value of %s", text, key)
					}
				}
				if slices.Contains(w.Variables, "ENCRYPTION_KEY") && !strings.Contains(w.Remedy, "rotate-key") {
					t.Errorf("ENCRYPTION_KEY remedy %q does not name rotate-key", w.Remedy)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("weakness variables = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseAdminPassword(t *testing.T) {
	cfg, err := Parse(mapLookup(baseEnv(nil)))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if cfg.AdminPassword != "" {
		t.Fatalf("AdminPassword = %q, want empty", cfg.AdminPassword)
	}
	cfg, err = Parse(mapLookup(baseEnv(map[string]*string{"ADMIN_PASSWORD": ptr("  short  ")})))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if cfg.AdminPassword != "  short  " || len(cfg.Weaknesses) != 0 {
		t.Fatalf("AdminPassword = %q, weaknesses %v", cfg.AdminPassword, cfg.Weaknesses)
	}
}

// TestDeriveRefreshSecret 确认派生的 refresh 密钥稳定、不同于 JWT_SECRET，且旧回退常量签出的令牌无法通过校验。
func TestDeriveRefreshSecret(t *testing.T) {
	first := DeriveRefreshSecret(testJWTSecret)
	if want := "7e85c2b1f4325bf1c587d33381bbb61046204a4d49af2de0091e2a628a592c04"; first != want {
		t.Fatalf("DeriveRefreshSecret = %q, want the HMAC-SHA256 vector %q", first, want)
	}
	if again := DeriveRefreshSecret(testJWTSecret); again != first {
		t.Fatalf("derived key is not stable: %q then %q", first, again)
	}
	if first == testJWTSecret || first == "default-refresh-secret" {
		t.Fatalf("derived key %q equals an input or the old fallback", first)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(first) {
		t.Fatalf("derived key %q is not 64 lowercase hex digits", first)
	}
	if other := DeriveRefreshSecret(testJWTSecret + "x"); other == first {
		t.Fatal("different JWT secrets derive the same key")
	}

	cfg, err := Parse(mapLookup(baseEnv(map[string]*string{"JWT_REFRESH_SECRET": nil})))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if cfg.JWTRefreshSecret != first {
		t.Fatalf("JWTRefreshSecret = %q, want the derived key", cfg.JWTRefreshSecret)
	}

	oldFallback := auth.NewTokens(auth.TokenConfig{AccessSecret: testJWTSecret, RefreshSecret: "default-refresh-secret"})
	derived := auth.NewTokens(auth.TokenConfig{AccessSecret: testJWTSecret, RefreshSecret: cfg.JWTRefreshSecret})
	forged, err := oldFallback.IssueRefresh("cuser", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := derived.VerifyRefresh(forged); err == nil {
		t.Fatal("a refresh token signed with the old fallback constant verifies under the derived key")
	}
	issued, err := derived.IssueRefresh("cuser", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := derived.VerifyRefresh(issued); err != nil {
		t.Fatalf("derived key does not verify its own token: %v", err)
	}
	if _, err := oldFallback.VerifyRefresh(issued); err == nil {
		t.Fatal("a token signed with the derived key verifies under the old fallback constant")
	}
}

func TestParseTrustedProxies(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{"unset", "", nil},
		{"single IPv4", "10.1.2.3", []string{"10.1.2.3/32"}},
		{"single IPv6", "2001:db8::1", []string{"2001:db8::1/128"}},
		{"IPv4-mapped IPv6 address", "::ffff:192.0.2.7", []string{"192.0.2.7/32"}},
		{"IPv4-mapped IPv6 range", "::ffff:172.16.0.0/108", []string{"172.16.0.0/12"}},
		{"CIDR with host bits", "172.18.0.5/12", []string{"172.16.0.0/12"}},
		{"list with spaces and empty entries", " 10.0.0.0/8 , ,192.168.1.1,fd00::/8,", []string{"10.0.0.0/8", "192.168.1.1/32", "fd00::/8"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse(mapLookup(baseEnv(map[string]*string{"TRUSTED_PROXIES": ptr(tc.raw)})))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			var got []string
			for _, p := range cfg.TrustedProxies {
				got = append(got, p.String())
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("TrustedProxies = %v, want %v", got, tc.want)
			}
			for _, p := range cfg.TrustedProxies {
				if p != p.Masked() || !p.IsValid() {
					t.Fatalf("prefix %v is not canonical", p)
				}
			}
		})
	}
}

func TestParseTrustedProxiesRejectsInvalidEntries(t *testing.T) {
	for _, entry := range []string{"proxy.local", "10.0.0.0/33", "300.1.1.1", "fe80::1%eth0", "10.0.0.1/", "*"} {
		t.Run(entry, func(t *testing.T) {
			_, err := Parse(mapLookup(baseEnv(map[string]*string{"TRUSTED_PROXIES": ptr("10.0.0.0/8, " + entry)})))
			if err == nil {
				t.Fatal("Parse succeeded, want error")
			}
			for _, want := range []string{"TRUSTED_PROXIES", entry} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}
