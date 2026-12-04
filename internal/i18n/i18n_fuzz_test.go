package i18n

import (
	"slices"
	"strings"
	"testing"
)

// negotiateFuzzSeeds 是 FuzzNegotiate 的种子及期望结果，取自 i18n_test.go 的 Negotiate 示例测试。
var negotiateFuzzSeeds = map[string]string{
	"zh-CN,zh;q=0.9,en;q=0.8":       "zh-CN",
	"fr-FR":                         "en",
	"en-US":                         "en",
	"":                              "en",
	"zh-TW":                         "zh-TW",
	"zh":                            "en",
	"zh-HK":                         "en",
	"en;q=0.5,zh-TW;q=0.9":          "zh-TW",
	"en-GB,zh-CN;q=0.5":             "zh-CN",
	"en-US,zh-TW;q=0.9":             "zh-TW",
	"zh-TW,zh-CN":                   "zh-TW",
	"zh-CN;q=0.8,zh-TW;q=0.8":       "zh-CN",
	"zh-TW;q=0.8,zh-CN;q=0.8":       "zh-TW",
	"zh-cn":                         "en",
	"ZH-CN":                         "en",
	"*":                             "en",
	" zh-TW;q=0.9 , en;q=0.1":       "zh-TW",
	"zh-TW ;q=0.9":                  "en",
	"zh-CN; q=0.2,zh-TW;q=0.1":      "zh-CN",
	"zh-CN;,zh-TW;q=0.9":            "zh-CN",
	"en;level=1;q=0.1,zh-TW;q=0.5":  "en",
	"zh-CN;q=0.5x,zh-TW;q=0.4":      "zh-CN",
	"zh-TW;q=0,fr":                  "zh-TW",
	"zh-CN;q=1e999,zh-TW":           "zh-CN",
	",,":                            "en",
	"zh-CN;q=abc,zh-TW;q=0.1":       "zh-TW",
	"zh-CN;q,zh-TW;q=0.1":           "zh-TW",
	"zh-CN;q=NaN,zh-TW;q=0.1":       "zh-TW",
	"zh-CN;q=,zh-TW;q=0.1":          "zh-TW",
	"zh-CN;q=abc":                   "zh-CN",
	"zh-CN;q=abc,zh-TW;q=-Infinity": "zh-CN",
}

func FuzzNegotiate(f *testing.F) {
	for header := range negotiateFuzzSeeds {
		f.Add(header)
	}
	f.Fuzz(func(t *testing.T, header string) {
		got := Negotiate(header)
		if want, ok := negotiateFuzzSeeds[header]; ok && got != want {
			t.Fatalf("Negotiate(%q) = %q, want %q", header, got, want)
		}
		if !slices.Contains(Supported, got) {
			t.Fatalf("Negotiate(%q) = %q, not a supported language", header, got)
		}
		if got != DefaultLanguage && !strings.Contains(header, got) {
			t.Fatalf("Negotiate(%q) = %q, a language the header does not name", header, got)
		}
		if again := Negotiate(got); again != got {
			t.Fatalf("Negotiate(%q) = %q, want the negotiated language to negotiate to itself", got, again)
		}
		for _, lang := range Supported {
			if preferred := lang + ";q=Infinity," + header; Negotiate(preferred) != lang {
				t.Fatalf("Negotiate(%q) = %q, want the leading infinite-quality %q", preferred, Negotiate(preferred), lang)
			}
		}
	})
}
