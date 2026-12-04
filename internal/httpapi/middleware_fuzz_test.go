package httpapi

import (
	"strings"
	"testing"
)

// bearerTokenFuzzSeed 是 bearerToken 的期望结果。
type bearerTokenFuzzSeed struct {
	token string
	ok    bool
}

// bearerTokenFuzzSeeds 是 FuzzBearerToken 的种子及期望结果，取自 TestBearerToken。
var bearerTokenFuzzSeeds = map[string]bearerTokenFuzzSeed{
	"Bearer abc":             {"abc", true},
	"bearer abc":             {"abc", true},
	"BEARER abc":             {"abc", true},
	"  Bearer \t abc  extra": {"abc", true},
	"Basic abc":              {"", false},
	"Bearer":                 {"", false},
	"Bearer ":                {"", false},
	"":                       {"", false},
	"Token Bearer abc":       {"", false},
	"Bearer\u00a0abc":        {"abc", true},
}

func FuzzBearerToken(f *testing.F) {
	for header := range bearerTokenFuzzSeeds {
		f.Add(header)
	}
	f.Fuzz(func(t *testing.T, header string) {
		token, ok := bearerToken(header)
		if want, seeded := bearerTokenFuzzSeeds[header]; seeded && (token != want.token || ok != want.ok) {
			t.Fatalf("bearerToken(%q) = %q, %v; want %q, %v", header, token, ok, want.token, want.ok)
		}
		fields := strings.FieldsFunc(header, isJSSpace)
		wantOK := len(fields) >= 2 && strings.ToLower(fields[0]) == "bearer"
		if ok != wantOK || ok && token != fields[1] {
			t.Fatalf("bearerToken(%q) = %q, %v; want the second whitespace-separated field after a bearer scheme", header, token, ok)
		}
		if !ok && token != "" {
			t.Fatalf("bearerToken(%q) = %q, false; want an empty token on failure", header, token)
		}
		for _, field := range fields {
			if got, ok := bearerToken("Bearer " + field); !ok || got != field {
				t.Fatalf("bearerToken(%q) = %q, %v; want %q, true", "Bearer "+field, got, ok, field)
			}
		}
	})
}
