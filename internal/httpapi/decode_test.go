package httpapi

import (
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestReadJSONBodyProbesBodyOfUnknownLength 确认长度未知的非 JSON 请求体按实际内容判断：非空返回 errUnsupportedMediaType，空体视为没有请求体。
func TestReadJSONBodyProbesBodyOfUnknownLength(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		wantErr error
	}{
		{name: "non-empty", body: "refreshToken=x", wantErr: errUnsupportedMediaType},
		{name: "empty", body: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/auth/logout", io.MultiReader(strings.NewReader(tc.body)))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.ContentLength = -1
			body, err := readJSONBody(r)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("readJSONBody error = %v, want %v", err, tc.wantErr)
			}
			if body.fields != nil {
				t.Fatalf("readJSONBody fields = %v, want none", body.fields)
			}
		})
	}
}
