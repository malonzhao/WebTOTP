package i18n

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"testing"
)

func TestNegotiateSpecScenarios(t *testing.T) {
	cases := map[string]string{
		"zh-CN,zh;q=0.9,en;q=0.8": "zh-CN",
		"fr-FR":                   "en",
		"en-US":                   "en",
	}
	for header, want := range cases {
		if got := Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestNegotiateMatchesNode(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"", "en"},
		{"zh-TW", "zh-TW"},
		{"zh", "en"},
		{"zh-HK", "en"},
		{"en;q=0.5,zh-TW;q=0.9", "zh-TW"},
		{"en-GB,zh-CN;q=0.5", "zh-CN"},
		{"en-US,zh-TW;q=0.9", "zh-TW"},
		{"zh-TW,zh-CN", "zh-TW"},
		{"zh-CN;q=0.8,zh-TW;q=0.8", "zh-CN"},
		{"zh-TW;q=0.8,zh-CN;q=0.8", "zh-TW"},
		{"zh-cn", "en"},
		{"ZH-CN", "en"},
		{"*", "en"},
		{" zh-TW;q=0.9 , en;q=0.1", "zh-TW"},
		{"zh-TW ;q=0.9", "en"},
		{"zh-CN; q=0.2,zh-TW;q=0.1", "zh-CN"},
		{"zh-CN;,zh-TW;q=0.9", "zh-CN"},
		{"en;level=1;q=0.1,zh-TW;q=0.5", "en"},
		{"zh-CN;q=0.5x,zh-TW;q=0.4", "zh-CN"},
		{"zh-TW;q=0,fr", "zh-TW"},
		{"zh-CN;q=1e999,zh-TW", "zh-CN"},
		{",,", "en"},
	}
	for _, c := range cases {
		if got := Negotiate(c.header); got != c.want {
			t.Errorf("Negotiate(%q) = %q, want %q", c.header, got, c.want)
		}
	}
}

func TestNegotiateUnparsableQualityIsLowest(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"zh-CN;q=abc,zh-TW;q=0.1", "zh-TW"},
		{"zh-CN;q,zh-TW;q=0.1", "zh-TW"},
		{"zh-CN;q=NaN,zh-TW;q=0.1", "zh-TW"},
		{"zh-CN;q=,zh-TW;q=0.1", "zh-TW"},
		{"zh-CN;q=abc", "zh-CN"},
		{"zh-CN;q=abc,zh-TW;q=-Infinity", "zh-CN"},
	}
	for _, c := range cases {
		if got := Negotiate(c.header); got != c.want {
			t.Errorf("Negotiate(%q) = %q, want %q", c.header, got, c.want)
		}
	}
}

// loadCatalog 加载内嵌语言文件，失败时终止测试。
func loadCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return c
}

func TestTranslateAuthMessages(t *testing.T) {
	c := loadCatalog(t)
	cases := []struct {
		lang, key, want string
	}{
		{"en", "auth.invalid_credentials", "Invalid username or password"},
		{"en", "auth.invalid_token", "Invalid token"},
		{"zh-CN", "auth.invalid_credentials", "用户名或密码错误"},
		{"zh-CN", "auth.invalid_token", "无效的令牌"},
		{"zh-TW", "auth.invalid_credentials", "用戶名或密碼錯誤"},
		{"zh-TW", "auth.invalid_token", "無效的令牌"},
	}
	for _, tc := range cases {
		if got := c.Translate(tc.lang, tc.key); got != tc.want {
			t.Errorf("Translate(%q, %q) = %q, want %q", tc.lang, tc.key, got, tc.want)
		}
	}
}

func TestTranslateFallbacks(t *testing.T) {
	c := loadCatalog(t)
	english := c.Translate("en", "auth.invalid_credentials")
	cases := []struct {
		lang, key, want string
	}{
		{"fr", "auth.invalid_credentials", english},
		{"", "auth.invalid_credentials", english},
		{"en", "auth.no_such_key", "auth.no_such_key"},
		{"zh-CN", "auth.no_such_key", "auth.no_such_key"},
		{"zh-TW", "no.such.key", "no.such.key"},
		{"en", "auth", "auth"},
		{"zh-CN", "auth", "auth"},
		{"en", "auth.invalid_credentials.extra", "auth.invalid_credentials.extra"},
		{"en", "", ""},
	}
	for _, tc := range cases {
		if got := c.Translate(tc.lang, tc.key); got != tc.want {
			t.Errorf("Translate(%q, %q) = %q, want %q", tc.lang, tc.key, got, tc.want)
		}
	}
}

func TestTranslateFallsBackToEnglishForMissingKey(t *testing.T) {
	c := &Catalog{trees: map[string]map[string]any{
		"en":    {"auth": map[string]any{"only_en": "English text", "both": "English both"}},
		"zh-CN": {"auth": map[string]any{"both": "中文"}},
	}}
	if got := c.Translate("zh-CN", "auth.only_en"); got != "English text" {
		t.Errorf("missing zh-CN key: got %q", got)
	}
	if got := c.Translate("zh-CN", "auth.both"); got != "中文" {
		t.Errorf("present zh-CN key: got %q", got)
	}
	if got := c.Translate("zh-CN", "auth.neither"); got != "auth.neither" {
		t.Errorf("missing everywhere: got %q", got)
	}
}

func TestEmbeddedLocalesCoverSupportedLanguages(t *testing.T) {
	entries, err := fs.ReadDir(localeFiles, "locales")
	if err != nil {
		t.Fatalf("read embedded locales: %v", err)
	}
	if len(entries) != len(Supported) {
		t.Fatalf("embedded %d locale files, want %d", len(entries), len(Supported))
	}
	for _, lang := range Supported {
		if _, err := fs.Stat(localeFiles, "locales/"+lang+".json"); err != nil {
			t.Errorf("missing embedded locale %s: %v", lang, err)
		}
	}
}

func TestEmbeddedLocalesMatchNodeSources(t *testing.T) {
	for _, lang := range Supported {
		name := lang + ".json"
		source, err := os.ReadFile("../../src/i18n/locales/" + name)
		if errors.Is(err, fs.ErrNotExist) {
			t.Skipf("Node source locale %s no longer exists", name)
		}
		if err != nil {
			t.Fatalf("read source %s: %v", name, err)
		}
		embedded, err := localeFiles.ReadFile("locales/" + name)
		if err != nil {
			t.Fatalf("read embedded %s: %v", name, err)
		}
		if !bytes.Equal(source, embedded) {
			t.Errorf("embedded %s differs from the Node source", name)
		}
	}
}
