package pathutil

import "testing"

func TestIsAPIPath(t *testing.T) {
	cases := map[string]bool{
		"/api":            true,
		"/api/":           true,
		"/api/auth/login": true,
		"/api/x/../y":     true,
		"/apis":           false,
		"/apix/auth":      false,
		"/":               false,
		"":                false,
		"/web/api":        false,
		"/API/auth/login": false,
		"api/auth/login":  false,
		"/index.html":     false,
	}
	for p, want := range cases {
		if got := IsAPIPath(p); got != want {
			t.Errorf("IsAPIPath(%q) = %v, want %v", p, got, want)
		}
	}
}
