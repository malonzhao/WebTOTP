package httpapi

import (
	"maps"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

// parseQueryFuzzSeeds 是 FuzzParseQuery 的种子及期望结果，取自 TestParseQuery。
var parseQueryFuzzSeeds = map[string]queryValues{
	"search=%25&a=1&a=2&b&c=x+y&d=my%na&e=%E4%B8%AD&f=%E4%B8&%70age=3&g=50%25_off&h=%zz%41": {
		"search": "%", "a": "1", "b": "", "c": "x y", "d": "my%na", "e": "中", "f": "\ufffd", "page": "3",
		"g": "50%_off", "h": "%zzA",
	},
	"":                           {},
	"page=1&limit=20&search=git": {"page": "1", "limit": "20", "search": "git"},
}

// unescapeQueryFuzzSeeds 是 FuzzUnescapeQuery 的种子及期望结果，取自 TestParseQuery 中的键与值。
var unescapeQueryFuzzSeeds = map[string]string{
	"%25":          "%",
	"x+y":          "x y",
	"my%na":        "my%na",
	"%E4%B8%AD":    "中",
	"%E4%B8":       "\ufffd",
	"%70age":       "page",
	"50%25_off":    "50%_off",
	"%zz%41":       "%zzA",
	"plain":        "plain",
	"%":            "%",
	"%4":           "%4",
	"%C0%80":       "\ufffd\ufffd",
	"%ED%A0%80":    "\ufffd\ufffd\ufffd",
	"%FFx%80":      "\ufffdx\ufffd",
	"%EF%BF%BD":    "\ufffd",
	"a\xffb+":      "a\ufffdb ",
	"%F0%9F%98%80": "\U0001F600",
}

// toValidUTF8FuzzSeeds 是 FuzzToValidUTF8 的种子及期望结果，取自 TestToValidUTF8。
var toValidUTF8FuzzSeeds = map[string]string{
	"ok":               "ok",
	"\xE4\xB8":         "\ufffd",
	"\xE4\xB8a":        "\ufffda",
	"\xF0\x9F\x98":     "\ufffd",
	"\xC0\x80":         "\ufffd\ufffd",
	"\xED\xA0\x80":     "\ufffd\ufffd\ufffd",
	"\xFFx\x80":        "\ufffdx\ufffd",
	"\ufffd":           "\ufffd",
	"":                 "",
	"\xF4\x90\x80\x80": "\ufffd\ufffd\ufffd\ufffd",
}

// queryResultValid 判断 unescapeQuery 对 s 的结果是否承诺为合法 UTF-8：s 本身合法或含有需要解码的 % 与 +。
func queryResultValid(s string) bool {
	return utf8.ValidString(s) || strings.ContainsAny(s, "%+")
}

func FuzzParseQuery(f *testing.F) {
	for raw := range parseQueryFuzzSeeds {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		q := parseQuery(raw)
		if want, ok := parseQueryFuzzSeeds[raw]; ok && !maps.Equal(q, want) {
			t.Fatalf("parseQuery(%q) = %q, want %q", raw, q, want)
		}
		if len(q) > maxQueryPairs {
			t.Fatalf("parseQuery(%q) returned %d pairs, more than %d", raw, len(q), maxQueryPairs)
		}
		if raw == "" {
			if len(q) != 0 {
				t.Fatalf("parseQuery(\"\") = %q, want empty", q)
			}
			return
		}
		first := map[string]string{}
		for i, pair := range strings.Split(raw, "&") {
			if i >= maxQueryPairs {
				break
			}
			key, value, _ := strings.Cut(pair, "=")
			if queryResultValid(key) && !utf8.ValidString(unescapeQuery(key)) || queryResultValid(value) && !utf8.ValidString(unescapeQuery(value)) {
				t.Fatalf("parseQuery(%q) decoded pair %q to invalid UTF-8", raw, pair)
			}
			k := unescapeQuery(key)
			if _, seen := first[k]; !seen {
				first[k] = unescapeQuery(value)
			}
		}
		if !maps.Equal(q, first) {
			t.Fatalf("parseQuery(%q) = %q, want the first value of each key %q", raw, q, first)
		}
	})
}

func FuzzUnescapeQuery(f *testing.F) {
	for s := range unescapeQueryFuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := unescapeQuery(s)
		if want, ok := unescapeQueryFuzzSeeds[s]; ok && got != want {
			t.Fatalf("unescapeQuery(%q) = %q, want %q", s, got, want)
		}
		if queryResultValid(s) {
			if !utf8.ValidString(got) {
				t.Fatalf("unescapeQuery(%q) = %q, not valid UTF-8", s, got)
			}
		} else if got != s {
			t.Fatalf("unescapeQuery(%q) = %q, want the input unchanged", s, got)
		}
		if decoded, err := url.QueryUnescape(s); err == nil && queryResultValid(s) {
			if want := toValidUTF8([]byte(decoded)); got != want {
				t.Fatalf("unescapeQuery(%q) = %q, url.QueryUnescape gives %q", s, got, want)
			}
		}
		if utf8.ValidString(s) {
			if back := unescapeQuery(url.QueryEscape(s)); back != s {
				t.Fatalf("unescapeQuery(url.QueryEscape(%q)) = %q, want the original", s, back)
			}
			if back := unescapeQuery(url.PathEscape(s)); back != strings.ReplaceAll(s, "+", " ") {
				t.Fatalf("unescapeQuery(url.PathEscape(%q)) = %q", s, back)
			}
		}
	})
}

func FuzzToValidUTF8(f *testing.F) {
	for s := range toValidUTF8FuzzSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		got := toValidUTF8(b)
		if want, ok := toValidUTF8FuzzSeeds[string(b)]; ok && got != want {
			t.Fatalf("toValidUTF8(% x) = %q, want %q", b, got, want)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("toValidUTF8(% x) = %q, not valid UTF-8", b, got)
		}
		if utf8.Valid(b) {
			if got != string(b) {
				t.Fatalf("toValidUTF8(% x) = %q, want the valid input unchanged", b, got)
			}
			return
		}
		inputKept, invalidBytes := validRunesOf(string(b))
		outputKept, _ := validRunesOf(got)
		if inputKept != outputKept {
			t.Fatalf("toValidUTF8(% x) kept %q, want the valid characters %q", b, outputKept, inputKept)
		}
		inserted := strings.Count(got, "\ufffd") - strings.Count(string(b), "\ufffd")
		if inserted < 1 || inserted > invalidBytes {
			t.Fatalf("toValidUTF8(% x) inserted %d replacements for %d invalid bytes", b, inserted, invalidBytes)
		}
	})
}

// validRunesOf 返回 s 中除 U+FFFD 外的合法字符，以及逐字节跳过的非法字节数。
func validRunesOf(s string) (kept string, invalidBytes int) {
	var b strings.Builder
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		switch {
		case r == utf8.RuneError && size == 1:
			invalidBytes++
		case r != utf8.RuneError:
			b.WriteRune(r)
		}
		s = s[size:]
	}
	return b.String(), invalidBytes
}
