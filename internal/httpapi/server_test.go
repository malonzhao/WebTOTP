package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
)

// webSpy 是记录是否被调用的 Web 处理器替身。
type webSpy struct {
	calls []string
}

// ServeHTTP 记录路径并返回一段 HTML。
func (w *webSpy) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w.calls = append(w.calls, r.URL.Path)
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(rw, "<!doctype html><title>app</title>")
}

// TestAPIConventions_RouteUnderPrefix 对应场景 “Route under the prefix”。
func TestAPIConventions_RouteUnderPrefix(t *testing.T) {
	env := newEnv(t, envOptions{})
	resp := env.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "admin123"})
	wantStatus(t, resp, http.StatusOK)
	if ct := resp.header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	m := resp.object(t)
	if m["accessToken"] == "" || m["refreshToken"] == "" {
		t.Fatalf("missing tokens: %s", resp.body)
	}
}

// TestAPIConventions_UnknownAPIRoute 对应场景 “Unknown API route”，并覆盖 404 消息的路径与查询串。
func TestAPIConventions_UnknownAPIRoute(t *testing.T) {
	web := &webSpy{}
	env := newEnv(t, envOptions{web: web})
	cases := []struct{ method, target, message string }{
		{"GET", "/api/nope", "Cannot GET /nope"},
		{"GET", "/api/nope?x=1&y", "Cannot GET /nope?x=1&y"},
		{"POST", "/api/nope/deeper/", "Cannot POST /nope/deeper/"},
		{"GET", "/api", "Cannot GET /"},
		{"GET", "/api/", "Cannot GET /"},
		{"GET", "/api?x=1", "Cannot GET /?x=1"},
		{"GET", "/api//platforms", "Cannot GET //platforms"},
		{"GET", "/api/platforms//", "Cannot GET /platforms//"},
		{"GET", "/api/platforms/./x", "Cannot GET /platforms/./x"},
	}
	for _, tc := range cases {
		resp := env.do(tc.method, tc.target, nil)
		wantError(t, resp, http.StatusNotFound, tc.message)
		if ct := resp.header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Fatalf("%s: Content-Type = %q", tc.target, ct)
		}
	}
	resp := env.do("POST", "/api/nope", rawBody{"application/json", `{"broken":`})
	wantError(t, resp, http.StatusNotFound, "Cannot POST /nope")
	if len(web.calls) != 0 {
		t.Fatalf("web handler received API paths: %v", web.calls)
	}
}

// TestEncodedSlashInFirstSegmentIsJSON404 确认首段含编码斜杠的 /api 路径返回 JSON 404，不交给 Web 处理器也不命中任何路由。
func TestEncodedSlashInFirstSegmentIsJSON404(t *testing.T) {
	web := &webSpy{}
	env := newEnv(t, envOptions{web: web})
	tok := env.access(adminID, "admin")
	before := env.snapshotAll()
	cases := []struct {
		method, target, message string
		body                    any
	}{
		{"GET", "/api%2Fplatforms", "Cannot GET %2Fplatforms", nil},
		{"POST", "/api%2Fauth%2Flogin", "Cannot POST %2Fauth%2Flogin", map[string]any{"username": "admin", "password": "admin123"}},
		{"GET", "/api%2fplatforms?x=1", "Cannot GET %2fplatforms?x=1", nil},
	}
	for _, tc := range cases {
		for _, headers := range [][]string{nil, bearer(tok)} {
			resp := env.do(tc.method, tc.target, tc.body, headers...)
			wantError(t, resp, http.StatusNotFound, tc.message)
			if ct := resp.header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
				t.Fatalf("%s: Content-Type = %q", tc.target, ct)
			}
			if resp.header.Get("X-Frame-Options") != "DENY" {
				t.Fatalf("%s: 404 lacks API headers: %v", tc.target, resp.header)
			}
		}
	}
	if len(web.calls) != 0 {
		t.Fatalf("web handler received API paths: %v", web.calls)
	}
	if after := env.snapshotAll(); after != before {
		t.Fatalf("an unmatched request changed stored data")
	}
}

// TestMethodMismatchIs404 确认方法不匹配返回 404 而不是 405。
func TestMethodMismatchIs404(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantError(t, env.do("PUT", "/api/auth/login", nil), http.StatusNotFound, "Cannot PUT /auth/login")
	wantError(t, env.do("DELETE", "/api/users/profile", nil), http.StatusNotFound, "Cannot DELETE /users/profile")
	wantError(t, env.do("PATCH", "/api/platforms", nil), http.StatusNotFound, "Cannot PATCH /platforms")
	wantError(t, env.do("GET", "/api/user-platforms/otp/batch", nil), http.StatusNotFound, "Cannot GET /user-platforms/otp/batch")
}

// TestUnknownSubpathOfProtectedRouteIs404 确认受保护控制器下的未知子路径是 404 而不是 401。
func TestUnknownSubpathOfProtectedRouteIs404(t *testing.T) {
	env := newEnv(t, envOptions{})
	wantError(t, env.do("GET", "/api/user-platforms/x/y", nil), http.StatusNotFound, "Cannot GET /user-platforms/x/y")
	tok := env.access(adminID, "admin")
	wantError(t, env.do("GET", "/api/user-platforms/x/y", nil, bearer(tok)...), http.StatusNotFound, "Cannot GET /user-platforms/x/y")
}

// TestTrailingSlashReachesRoute 确认末尾多一个斜杠仍命中路由。
func TestTrailingSlashReachesRoute(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.do("GET", "/api/platforms/", nil, bearer(tok)...)
	wantStatus(t, resp, http.StatusOK)
	if total := resp.object(t)["total"]; total != float64(legacyPlatformCount) {
		t.Fatalf("total = %v", total)
	}
	resp = env.do("GET", "/api/platforms/"+githubPlatformID+"/", nil, bearer(tok)...)
	wantStatus(t, resp, http.StatusOK)
	if name := resp.object(t)["name"]; name != "GitHub" {
		t.Fatalf("name = %v", name)
	}
	grant, _, err := env.tokens.IssueReveal(adminID, env.tokenVersion(adminID), env.storeSecondaryPassword(adminID, revealSecondaryValue))
	if err != nil {
		t.Fatalf("IssueReveal: %v", err)
	}
	wantStatus(t, env.do("POST", revealPath(adminOctocatID)+"/", revealBody(grant, revealPurposeCopy), bearer(tok)...), http.StatusOK)
	wantStatus(t, env.do("GET", "/api/users/profile/", nil, bearer(tok)...), http.StatusOK)
}

// TestNonAPIPathsGoToWeb 确认 /api 之外的路径交给 Web 处理器且不带 API 响应头，Web 为空时返回 404。
func TestNonAPIPathsGoToWeb(t *testing.T) {
	web := &webSpy{}
	env := newEnv(t, envOptions{web: web})
	for _, p := range []string{"/", "/login", "/apix", "/api.txt", "/assets/app.js", "/API/platforms"} {
		resp := env.do("GET", p, nil)
		wantStatus(t, resp, http.StatusOK)
		if !strings.Contains(string(resp.body), "<title>app</title>") {
			t.Fatalf("%s: body = %q", p, resp.body)
		}
		for _, h := range []string{"X-Frame-Options", "Content-Security-Policy", "Access-Control-Allow-Origin", "Vary"} {
			if v := resp.header.Get(h); v != "" {
				t.Fatalf("%s: web response carries API header %s: %q", p, h, v)
			}
		}
	}
	if len(web.calls) != 6 {
		t.Fatalf("web calls = %v", web.calls)
	}
	noWeb := New(env.deps.withWeb(nil))
	if resp := serve(t, noWeb, "GET", "/", nil); resp.status != http.StatusNotFound {
		t.Fatalf("status without web = %d", resp.status)
	}
}

// withWeb 返回替换了 Web 处理器的依赖副本。
func (d Deps) withWeb(web http.Handler) Deps {
	d.Web = web
	return d
}

// TestAPIConventions_BodyNotValidJSON 对应场景 “Body is not valid JSON”。
func TestAPIConventions_BodyNotValidJSON(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	before := env.snapshotAll()
	cases := []struct {
		method, target, body string
		auth                 bool
	}{
		{"POST", "/api/auth/login", `{"username":`, false},
		{"POST", "/api/auth/login", `"str"`, false},
		{"POST", "/api/auth/login", `42`, false},
		{"POST", "/api/auth/login", "  \n ", false},
		{"POST", "/api/auth/login", `{"username":"admin",}`, false},
		{"POST", "/api/auth/refresh", `nope`, false},
		{"POST", "/api/auth/logout", `{`, false},
		{"PATCH", "/api/users/password", `{"currentPassword":`, true},
		{"PATCH", "/api/users/username", `[1,`, true},
		{"PUT", "/api/users/secondary-password", `{"currentPassword":`, true},
		{"DELETE", "/api/users/secondary-password", `{"currentPassword"`, true},
		{"POST", "/api/users/secondary-password/verify", `{"secondaryPassword":}`, true},
		{"POST", "/api/platforms", `{"name":"x"`, true},
		{"PUT", "/api/platforms/" + githubPlatformID, `{"name"}`, true},
		{"POST", "/api/user-platforms", `null`, true},
		{"PATCH", "/api/user-platforms/" + adminOctocatID, `{"accountName":`, true},
		{"POST", "/api/user-platforms/otp/batch", `{"ids":[}`, true},
	}
	for _, tc := range cases {
		var headers []string
		if tc.auth {
			headers = bearer(tok)
		}
		resp := env.do(tc.method, tc.target, rawBody{"application/json; charset=utf-8", tc.body}, headers...)
		wantError(t, resp, http.StatusBadRequest, invalidJSONMessage)
	}
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a rejected request changed stored data")
	}
	resp := env.do("POST", "/api/auth/login", rawBody{"application/json", "\ufeff" + `{"username":"admin","password":"wrong"}`})
	wantError(t, resp, http.StatusUnauthorized, "Invalid username or password")
}

// TestNonJSONContentTypeIsRejected 确认非空请求体只有 application/json 或 application/*+json（忽略参数）会被解析，其他类型返回 415 且不改库。
func TestNonJSONContentTypeIsRejected(t *testing.T) {
	env := newEnv(t, envOptions{})
	body := `{"username":"admin","password":"admin123"}`
	before := env.snapshotAll()
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", "", "garbage;;", "text/json", "application/jsonp", "application/+json", "multipart/form-data; boundary=x"} {
		t.Run("reject "+ct, func(t *testing.T) {
			wantError(t, env.do("POST", "/api/auth/login", rawBody{ct, body}), http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
		})
	}
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a rejected request changed stored data")
	}
	for _, ct := range []string{"application/json", "Application/JSON", "application/json; charset=UTF-8", "application/json;charset",
		"application/vnd.api+json", "application/merge-patch+json", "Application/Merge-Patch+JSON; charset=utf-8"} {
		t.Run("accept "+ct, func(t *testing.T) {
			wantStatus(t, env.do("POST", "/api/auth/login", rawBody{ct, body}), http.StatusOK)
		})
	}
}

// TestEmptyBodyCountsAsNoBody 确认空请求体无论 Content-Type 是什么、有没有，结果都与没有请求体时相同。
func TestEmptyBodyCountsAsNoBody(t *testing.T) {
	env := newEnv(t, envOptions{})
	for _, body := range []any{nil, rawBody{"", ""}, rawBody{"text/plain", ""}, rawBody{"application/x-www-form-urlencoded", ""}} {
		wantValidation(t, env.do("POST", "/api/auth/login", body), "Username must be a string", "Password must be a string")
		wantBody(t, env.do("POST", "/api/auth/refresh", body), invalidTokenBody)
		resp := env.do("POST", "/api/auth/logout", body)
		if resp.status != http.StatusOK || len(resp.body) != 0 {
			t.Fatalf("logout with %#v: %d %q", body, resp.status, resp.body)
		}
	}
}

// TestAPIConventions_FormEncodedBody 对应场景 “Form-encoded body”：表单请求体的登出与平台重命名返回 415，且什么都没有改变。
func TestAPIConventions_FormEncodedBody(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	tok := env.access(adminID, "admin")
	before := env.snapshotAll()
	form := "application/x-www-form-urlencoded"
	wantError(t, env.do("POST", "/api/auth/logout", rawBody{form, "refreshToken=" + url.QueryEscape(refresh)}),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	wantError(t, env.do("PUT", "/api/platforms/"+githubPlatformID, rawBody{form, "name=Renamed"}, bearer(tok)...),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a form-encoded request changed stored data")
	}
	if name := env.do("GET", "/api/platforms/"+githubPlatformID, nil, bearer(tok)...).object(t)["name"]; name != "GitHub" {
		t.Fatalf("platform name = %v, want GitHub", name)
	}
	wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), http.StatusOK)
}

// TestAPIConventions_BodyWithoutContentType 对应场景 “Body without a content type”：不带 Content-Type 的 JSON 文本返回 415，且什么都没有改变。
func TestAPIConventions_BodyWithoutContentType(t *testing.T) {
	env := newEnv(t, envOptions{})
	_, refresh := env.login("admin", "admin123")
	tok := env.access(adminID, "admin")
	before := env.snapshotAll()
	wantError(t, env.do("POST", "/api/auth/login", rawBody{"", `{"username":"admin","password":"admin123"}`}),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	wantError(t, env.do("POST", "/api/auth/logout", rawBody{"", `{"refreshToken":"` + refresh + `"}`}),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	wantError(t, env.do("PUT", "/api/platforms/"+githubPlatformID, rawBody{"", `{"name":"Renamed"}`}, bearer(tok)...),
		http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a request without a content type changed stored data")
	}
	wantStatus(t, env.do("POST", "/api/auth/refresh", map[string]any{"refreshToken": refresh}), http.StatusOK)
}

// TestJSONSuffixContentTypeIsParsed 确认 application/merge-patch+json 的请求体按 JSON 解析并生效。
func TestJSONSuffixContentTypeIsParsed(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.do("PUT", "/api/platforms/"+githubPlatformID, rawBody{"application/merge-patch+json", `{"name":"GitHub Merge"}`}, bearer(tok)...)
	wantStatus(t, resp, http.StatusOK)
	if name := resp.object(t)["name"]; name != "GitHub Merge" {
		t.Fatalf("renamed platform name = %v", name)
	}
	if name := env.do("GET", "/api/platforms/"+githubPlatformID, nil, bearer(tok)...).object(t)["name"]; name != "GitHub Merge" {
		t.Fatalf("stored platform name = %v", name)
	}
}

// TestOversizedBodyReturns413 确认超过 102400 字节的 JSON 请求体返回 413，且响应体形状与录制相同。
func TestOversizedBodyReturns413(t *testing.T) {
	env := newEnv(t, envOptions{})
	cf := loadContract(t)
	recorded := cf.find(t, "login-oversized-body").Response.RawBody
	big := `{"username":"admin","password":"` + strings.Repeat("x", maxBodyBytes) + `"}`
	resp := env.do("POST", "/api/auth/login", rawBody{"application/json", big})
	wantStatus(t, resp, http.StatusRequestEntityTooLarge)
	if string(resp.body) != recorded {
		t.Fatalf("body = %s, want %s", resp.body, recorded)
	}

	req := httptest.NewRequest("POST", "/api/auth/login", io.MultiReader(strings.NewReader(big)))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked oversized body: status = %d", rec.Code)
	}

	prefix := `{"username":"admin","password":"wrong"`
	fits := prefix + strings.Repeat(" ", maxBodyBytes-len(prefix)-1) + `}`
	wantError(t, env.do("POST", "/api/auth/login", rawBody{"application/json", fits}), http.StatusUnauthorized, "Invalid username or password")
	wantError(t, env.do("POST", "/api/auth/login", rawBody{"text/plain", big}), http.StatusUnsupportedMediaType, unsupportedMediaTypeMessage)
}

// TestPanicReturnsGeneric500 确认处理器 panic 时返回通用 500，细节只进日志。
func TestPanicReturnsGeneric500(t *testing.T) {
	env := newEnv(t, envOptions{})
	s := newServer(env.deps)
	s.register()
	s.routes.Handle("GET /api/test-panic", s.public(func(http.ResponseWriter, *http.Request) error {
		panic("boom: key material 0123456789abcdef")
	}))
	h := s.handler(nil)
	resp := serve(t, h, "GET", "/api/test-panic", nil)
	wantStatus(t, resp, http.StatusInternalServerError)
	if string(resp.body) != `{"statusCode":500,"message":"Internal server error"}` {
		t.Fatalf("body = %s", resp.body)
	}
	if strings.Contains(string(resp.body), "boom") || strings.Contains(resp.header.Get("X-Error"), "boom") {
		t.Fatalf("panic detail leaked")
	}
	if resp.header.Get("X-Frame-Options") != "DENY" || resp.header.Get("Access-Control-Allow-Origin") == "" {
		t.Fatalf("500 lacks API headers: %v", resp.header)
	}
	logs := env.logs.String()
	if !strings.Contains(logs, "panic while handling request") || !strings.Contains(logs, "boom") {
		t.Fatalf("panic not logged: %s", logs)
	}
}

// TestCanceledRequestIsNotLoggedAsError 确认请求在处理中途被取消时只记调试日志、不写响应，也不改库。
func TestCanceledRequestIsNotLoggedAsError(t *testing.T) {
	var cancel context.CancelFunc
	env := newEnv(t, envOptions{configure: func(d *Deps) {
		d.VerifyPassword = func(hash, password string) bool {
			cancel()
			return auth.VerifyPassword(hash, password)
		}
	}})
	tok := env.access(adminID, "admin")
	before := env.snapshotAll()
	cases := []struct {
		name, method, target, body string
		headers                    []string
	}{
		{"login", "POST", "/api/auth/login", `{"username":"admin","password":"admin123"}`, nil},
		{"password change", "PATCH", "/api/users/password",
			`{"currentPassword":"admin123","newPassword":"changed-pass","confirmPassword":"changed-pass"}`, bearer(tok)},
	}
	for _, tc := range cases {
		ctx, c := context.WithCancel(context.Background())
		cancel = c
		req := httptest.NewRequestWithContext(ctx, tc.method, tc.target, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		for i := 0; i+1 < len(tc.headers); i += 2 {
			req.Header.Add(tc.headers[i], tc.headers[i+1])
		}
		rec := httptest.NewRecorder()
		env.handler.ServeHTTP(rec, req)
		if ctx.Err() == nil {
			c()
			t.Fatalf("%s: the request was not canceled mid-handler", tc.name)
		}
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "" {
			t.Errorf("%s: a response was written: %d %q %v", tc.name, rec.Code, rec.Body.String(), rec.Header())
		}
	}
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a canceled request changed stored data")
	}
	logs := env.logs.String()
	if strings.Contains(logs, "level=ERROR") {
		t.Fatalf("a canceled request was logged as an error: %s", logs)
	}
	if n := strings.Count(logs, `level=DEBUG msg="request canceled"`); n != len(cases) {
		t.Fatalf("logged %d canceled requests at debug level, want %d: %s", n, len(cases), logs)
	}
}

// TestDeadlineExceededIsLoggedAsError 确认 context.DeadlineExceeded 仍按未识别错误记 ERROR 并返回通用 500。
func TestDeadlineExceededIsLoggedAsError(t *testing.T) {
	env := newEnv(t, envOptions{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/users/profile", nil)
	env.server.writeError(rec, req, fmt.Errorf("load profile: %w", context.DeadlineExceeded))
	if rec.Code != http.StatusInternalServerError || rec.Body.String() != `{"statusCode":500,"message":"Internal server error"}` {
		t.Fatalf("response = %d %s", rec.Code, rec.Body.String())
	}
	if logs := env.logs.String(); !strings.Contains(logs, `level=ERROR msg="request failed"`) {
		t.Fatalf("deadline exceeded not logged as an error: %s", logs)
	}
}

// TestAPIConventions_UnexpectedFailure 对应场景 “Unexpected failure”：数据库故障返回通用 500，日志记录原因。
func TestAPIConventions_UnexpectedFailure(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	refresh := env.refresh(adminID, "admin")
	if err := env.db.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	for _, tc := range []struct{ method, target string }{
		{"GET", "/api/users/profile"},
		{"POST", "/api/auth/logout"},
	} {
		var body any
		if tc.method == "POST" {
			body = map[string]any{"refreshToken": refresh}
		}
		resp := env.do(tc.method, tc.target, body, bearer(tok)...)
		wantStatus(t, resp, http.StatusInternalServerError)
		if string(resp.body) != `{"statusCode":500,"message":"Internal server error"}` {
			t.Fatalf("%s: body = %s", tc.target, resp.body)
		}
	}
	logs := env.logs.String()
	if !strings.Contains(logs, "request failed") || !strings.Contains(logs, "closed") {
		t.Fatalf("failure not logged: %s", logs)
	}
	for _, secret := range []string{env.golden.Config.JWTSecret, env.golden.Config.EncryptionKey, tok, refresh, "eyJ"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("log contains sensitive value %q: %s", secret, logs)
		}
	}
}

// leakMarker 是测试中填入请求体、不得出现在日志里的特征字符串。
const leakMarker = "Leak-Marker-7f3a9c"

// TestStoreFailureLogOmitsRequestValues 确认数据库故障时响应为通用 500，日志中不含请求体里的用户名。
func TestStoreFailureLogOmitsRequestValues(t *testing.T) {
	t.Run("login with closed database", func(t *testing.T) {
		env := newEnv(t, envOptions{})
		if err := env.db.Close(); err != nil {
			t.Fatalf("close store: %v", err)
		}
		resp := env.do("POST", "/api/auth/login", map[string]any{"username": leakMarker, "password": leakMarker + "-pw"})
		wantGeneric500(t, resp)
		wantLogWithout(t, env.logs.String(), leakMarker)
	})
	t.Run("changeUsername lookup failure", func(t *testing.T) {
		env := newEnv(t, envOptions{})
		tok := env.access(adminID, "admin")
		env.exec(`INSERT INTO "users" ("id", "username", "password", "isActive", "createdAt", "updatedAt") VALUES (?, ?, 'x', 1, 'not-a-time', 'not-a-time')`,
			"cleakmarker000000000000000", leakMarker)
		resp := env.do("PATCH", "/api/users/username", map[string]any{"username": leakMarker}, bearer(tok)...)
		wantGeneric500(t, resp)
		wantLogWithout(t, env.logs.String(), leakMarker)
	})
	t.Run("changeUsername update failure", func(t *testing.T) {
		env := newEnv(t, envOptions{})
		tok := env.access(adminID, "admin")
		env.exec(`CREATE TRIGGER "fail_username_update" BEFORE UPDATE OF "username" ON "users" BEGIN SELECT RAISE(ABORT, 'update rejected by test trigger'); END`)
		resp := env.do("PATCH", "/api/users/username", map[string]any{"username": leakMarker}, bearer(tok)...)
		wantGeneric500(t, resp)
		wantLogWithout(t, env.logs.String(), leakMarker)
	})
	t.Run("createPlatform insert failure", func(t *testing.T) {
		env := newEnv(t, envOptions{})
		tok := env.access(adminID, "admin")
		env.exec(`CREATE TRIGGER "fail_platform_insert" BEFORE INSERT ON "platforms" BEGIN SELECT RAISE(ABORT, 'insert rejected by test trigger'); END`)
		resp := env.do("POST", "/api/platforms", map[string]any{"name": leakMarker}, bearer(tok)...)
		wantGeneric500(t, resp)
		wantLogWithout(t, env.logs.String(), leakMarker)
	})
}

// wantGeneric500 断言响应是不含细节的通用 500。
func wantGeneric500(t *testing.T, resp *response) {
	t.Helper()
	wantStatus(t, resp, http.StatusInternalServerError)
	if string(resp.body) != `{"statusCode":500,"message":"Internal server error"}` {
		t.Fatalf("body = %s", resp.body)
	}
}

// wantLogWithout 断言日志记录了请求失败且不含 marker。
func wantLogWithout(t *testing.T, logs, marker string) {
	t.Helper()
	if !strings.Contains(logs, "request failed") {
		t.Fatalf("failure not logged: %s", logs)
	}
	if strings.Contains(strings.ToLower(logs), strings.ToLower(marker)) {
		t.Fatalf("log contains request value %q: %s", marker, logs)
	}
}

// TestAPIConventions_BusinessError 对应场景 “Business error”。
func TestAPIConventions_BusinessError(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.do("POST", "/api/platforms", map[string]any{"name": "GitHub"}, bearer(tok)...)
	wantError(t, resp, http.StatusConflict, "Platform already exists")
}

// TestAPIConventions_RequiredFieldMissingOrWronglyTyped 对应场景 “Required field missing or wrongly typed”。
func TestAPIConventions_RequiredFieldMissingOrWronglyTyped(t *testing.T) {
	env := newEnv(t, envOptions{})
	before := env.snapshotAll()
	wantValidation(t, env.do("POST", "/api/auth/login", map[string]any{"username": "admin"}), "Password must be a string")
	wantValidation(t, env.do("POST", "/api/auth/login", map[string]any{"username": 123, "password": "admin123"}), "Username must be a string")
	wantValidation(t, env.do("POST", "/api/auth/login", map[string]any{"username": []any{"admin"}, "password": map[string]any{}}),
		"Username must be a string", "Password must be a string")
	wantValidation(t, env.do("POST", "/api/auth/login", []any{"admin", "admin123"}), "Username must be a string", "Password must be a string")
	if after := env.snapshotAll(); after != before {
		t.Fatalf("a rejected request changed stored data")
	}
}

// TestAPIConventions_InvalidPaginationValue 对应场景 “Invalid pagination value”。
func TestAPIConventions_InvalidPaginationValue(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	for _, base := range []string{"/api/platforms", "/api/user-platforms"} {
		for _, q := range []string{"page=abc", "page=", "page", "page=-1", "page=0", "page=00", "page=+1", "page=%201", "page=1e3"} {
			wantBody(t, env.do("GET", base+"?"+q, nil, bearer(tok)...), pageBody)
		}
		for _, q := range []string{"limit=0", "limit=abc", "limit=-5", "limit=", "limit=0x10"} {
			wantBody(t, env.do("GET", base+"?"+q, nil, bearer(tok)...), limitBody)
		}
		wantValidation(t, env.do("GET", base+"?page=0&limit=0", nil, bearer(tok)...),
			"page must be a positive integer", "limit must be a positive integer")
		for _, q := range []string{"limit=101", "limit=0101", "limit=1000", "limit=" + strings.Repeat("9", 30)} {
			wantBody(t, env.do("GET", base+"?"+q, nil, bearer(tok)...), limitCapBody)
		}
		wantValidation(t, env.do("GET", base+"?page=abc&limit=101", nil, bearer(tok)...),
			"page must be a positive integer", "limit must not be greater than 100")
		wantStatus(t, env.do("GET", base+"?page=01&limit=007", nil, bearer(tok)...), http.StatusOK)
		wantStatus(t, env.do("GET", base+"?page=1&page=abc", nil, bearer(tok)...), http.StatusOK)
		wantStatus(t, env.do("GET", base+"?page=abc&page=1", nil, bearer(tok)...), http.StatusBadRequest)
	}
}

// TestAPIConventions_LargestPageSize 对应场景 “Largest page size”：limit=100 正常处理并最多返回 100 条。
func TestAPIConventions_LargestPageSize(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	for i := range 120 {
		platformID := fmt.Sprintf("cpage%021d", i)
		env.exec(`INSERT INTO "platforms" ("id", "name", "createdAt", "updatedAt") VALUES (?, ?, 1763629534111, 1763629534111)`,
			platformID, fmt.Sprintf("Page Platform %03d", i))
		env.exec(`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES (?, ?, ?, ?, 'x', 1763629534111, 1763629534111)`,
			fmt.Sprintf("cbind%021d", i), adminID, platformID, fmt.Sprintf("page-account-%03d", i))
	}
	resp := env.do("GET", "/api/platforms?limit=100", nil, bearer(tok)...)
	wantStatus(t, resp, http.StatusOK)
	m := resp.object(t)
	if n := len(m["platforms"].([]any)); n != 100 || m["total"] != float64(legacyPlatformCount+120) {
		t.Fatalf("platforms: %d items, total %v", n, m["total"])
	}
	resp = env.do("GET", "/api/user-platforms?limit=100", nil, bearer(tok)...)
	wantStatus(t, resp, http.StatusOK)
	m = resp.object(t)
	if n := len(m["data"].([]any)); n != 100 || m["total"] != float64(legacyAdminBindCount+120) || m["hasMore"] != true {
		t.Fatalf("bindings: %d items, total %v, hasMore %v", n, m["total"], m["hasMore"])
	}
}

// TestAPIConventions_PaginationNumericPrefix 对应场景 “Pagination value with a numeric prefix”。
func TestAPIConventions_PaginationNumericPrefix(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	for _, base := range []string{"/api/platforms", "/api/user-platforms"} {
		wantBody(t, env.do("GET", base+"?page=1.5", nil, bearer(tok)...), pageBody)
		wantBody(t, env.do("GET", base+"?page=2abc", nil, bearer(tok)...), pageBody)
		wantBody(t, env.do("GET", base+"?limit=2abc", nil, bearer(tok)...), limitBody)
	}
}

// TestPaginationOverflowDoesNotFail 确认位数极多的 page 按超出末尾处理、位数极多的 limit 按超过上限返回 400，都不是 500。
func TestPaginationOverflowDoesNotFail(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	huge := strings.Repeat("9", 40)
	resp := env.do("GET", "/api/platforms?page="+huge+"&limit=100", nil, bearer(tok)...)
	wantBody(t, resp, `{"platforms":[],"total":12}`)
	resp = env.do("GET", "/api/user-platforms?page=9223372036854775807&limit=100", nil, bearer(tok)...)
	wantBody(t, resp, `{"data":[],"total":12,"hasMore":false}`)
	resp = env.do("GET", "/api/user-platforms?page="+huge, nil, bearer(tok)...)
	wantBody(t, resp, `{"data":[],"total":12,"hasMore":false}`)
	wantBody(t, env.do("GET", "/api/platforms?limit="+huge, nil, bearer(tok)...), limitCapBody)
	wantBody(t, env.do("GET", "/api/user-platforms?page=2&limit=9223372036854775807", nil, bearer(tok)...), limitCapBody)
}

// TestAPIConventions_TimestampOfStoredRecord 对应场景 “Timestamp of a stored record”。
func TestAPIConventions_TimestampOfStoredRecord(t *testing.T) {
	env := newEnv(t, envOptions{})
	env.exec(`INSERT INTO "platforms" ("id", "name", "createdAt", "updatedAt") VALUES ('cts', 'Timestamped', 1763629534111, 1763629534111)`)
	tok := env.access(adminID, "admin")
	resp := env.do("GET", "/api/platforms/cts", nil, bearer(tok)...)
	wantStatus(t, resp, http.StatusOK)
	if !bytes.Contains(resp.body, []byte(`"createdAt":"2025-11-20T09:05:34.111Z","updatedAt":"2025-11-20T09:05:34.111Z"`)) {
		t.Fatalf("body = %s", resp.body)
	}
}

// TestJSTimeFormat 确认时间格式与 Date.prototype.toISOString 相同。
func TestJSTimeFormat(t *testing.T) {
	cases := []struct {
		at   time.Time
		want string
	}{
		{time.UnixMilli(1763629534111), `"2025-11-20T09:05:34.111Z"`},
		{time.UnixMilli(0), `"1970-01-01T00:00:00.000Z"`},
		{time.Date(2026, 1, 2, 3, 4, 5, 999_999_999, time.FixedZone("x", 8*3600)), `"2026-01-01T19:04:05.999Z"`},
		{time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), `"+010000-01-01T00:00:00.000Z"`},
		{time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC), `"-000001-01-01T00:00:00.000Z"`},
	}
	for _, tc := range cases {
		got, err := json.Marshal(jsTime(tc.at))
		if err != nil || string(got) != tc.want {
			t.Errorf("jsTime(%v) = %s, %v; want %s", tc.at, got, err, tc.want)
		}
	}
}

// TestJSONOutputMatchesJSONStringify 确认输出不转义 HTML 字符、没有末尾换行、空列表为 []。
func TestJSONOutputMatchesJSONStringify(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	resp := env.do("POST", "/api/platforms", map[string]any{"name": "<b>&\"x\"</b>"}, bearer(tok)...)
	wantStatus(t, resp, http.StatusCreated)
	if !bytes.Contains(resp.body, []byte(`"name":"<b>&\"x\"</b>"`)) || bytes.HasSuffix(resp.body, []byte("\n")) {
		t.Fatalf("body = %q", resp.body)
	}
	resp = env.do("GET", "/api/user-platforms?search=nothing-matches", nil, bearer(tok)...)
	if string(resp.body) != `{"data":[],"total":0,"hasMore":false}` {
		t.Fatalf("body = %s", resp.body)
	}
}

// TestAPIConventions_SecurityHeadersPresent 对应场景 “Security headers present”。
func TestAPIConventions_SecurityHeadersPresent(t *testing.T) {
	env := newEnv(t, envOptions{})
	tok := env.access(adminID, "admin")
	responses := []*response{
		env.do("GET", "/api/users/profile", nil, bearer(tok)...),
		env.do("GET", "/api/users/profile", nil),
		env.do("GET", "/api/nope", nil),
		env.do("OPTIONS", "/api/auth/login", nil, "Origin", "http://localhost:5173", "Access-Control-Request-Method", "POST"),
		env.do("DELETE", "/api/user-platforms/"+adminOctocatID, nil, bearer(tok)...),
		env.do("POST", "/api/auth/logout", nil),
	}
	for i, resp := range responses {
		for name, want := range wantAPISecurityHeaders {
			if got := resp.header.Values(name); len(got) != 1 || got[0] != want {
				t.Errorf("response %d (%d): %s = %q, want %q", i, resp.status, name, got, want)
			}
		}
		if csp := resp.header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "frame-ancestors 'self'") {
			t.Errorf("response %d: Content-Security-Policy = %q", i, csp)
		}
	}
}

// wantAPISecurityHeaders 是每个 API 响应必须逐字携带的安全响应头。
var wantAPISecurityHeaders = map[string]string{
	"Content-Security-Policy":           "default-src 'self';base-uri 'self';font-src 'self' https: data:;form-action 'self';frame-ancestors 'none';img-src 'self' data:;object-src 'none';script-src 'self';script-src-attr 'none';style-src 'self' https: 'unsafe-inline';upgrade-insecure-requests",
	"Cross-Origin-Opener-Policy":        "same-origin",
	"Cross-Origin-Resource-Policy":      "same-origin",
	"Origin-Agent-Cluster":              "?1",
	"Referrer-Policy":                   "no-referrer",
	"Strict-Transport-Security":         "max-age=31536000; includeSubDomains",
	"X-Content-Type-Options":            "nosniff",
	"X-Dns-Prefetch-Control":            "off",
	"X-Download-Options":                "noopen",
	"X-Frame-Options":                   "DENY",
	"X-Permitted-Cross-Domain-Policies": "none",
	"X-Xss-Protection":                  "0",
}

// TestAPIConventions_NoImplementationDisclosure 对应场景 “No implementation disclosure”。
func TestAPIConventions_NoImplementationDisclosure(t *testing.T) {
	env := newEnv(t, envOptions{})
	srv := httptest.NewServer(env.handler)
	defer srv.Close()
	for _, p := range []string{"/api/nope", "/api/users/profile", "/api/auth/logout"} {
		resp, err := srv.Client().Post(srv.URL+p, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatalf("post %s: %v", p, err)
		}
		_ = resp.Body.Close()
		for _, h := range []string{"X-Powered-By", "Server"} {
			if v := resp.Header.Get(h); v != "" {
				t.Fatalf("%s discloses %s: %q", p, h, v)
			}
		}
	}
}

// TestSecurityAndCORSHeadersMatchRecording 确认安全头与 CORS 头逐项等于 contract.json 的录制值，intendedHeaderChanges 声明的头除外。
func TestSecurityAndCORSHeadersMatchRecording(t *testing.T) {
	env := newEnv(t, envOptions{})
	cf := loadContract(t)
	tok := env.access(adminID, "admin")
	names := []string{
		"unknown-path", "profile-no-auth", "login-wrong-password", "platform-delete-unknown",
		"cors-preflight-allowed-origin", "cors-preflight-other-origin", "cors-preflight-protected-route",
		"cors-request-allowed-origin", "cors-request-other-origin", "cors-request-no-origin",
	}
	for _, name := range names {
		ex := cf.find(t, name)
		var headers []string
		for k, v := range ex.Request.Headers {
			headers = append(headers, k, strings.ReplaceAll(v, "{{adminAccess}}", tok))
		}
		var body any
		if ex.Request.Body != nil {
			body = rawBody{"application/json", string(ex.Request.Body)}
		}
		resp := env.do(ex.Request.Method, ex.Request.Path, body, headers...)
		wantStatus(t, resp, ex.Response.Status)
		if d := headerDiffs(withIntendedHeaderChanges(t, ex.Response.Headers), resp.header); len(d) != 0 {
			t.Errorf("%s: header differences: %v", name, d)
		}
	}
}

// TestAPIConventions_CORSConfiguredOrigin 对应场景 “Configured origin”。
func TestAPIConventions_CORSConfiguredOrigin(t *testing.T) {
	env := newEnv(t, envOptions{frontendURL: "https://totp.example.com"})
	resp := env.do("OPTIONS", "/api/auth/login", nil,
		"Origin", "https://totp.example.com", "Access-Control-Request-Method", "POST", "Access-Control-Request-Headers", "content-type")
	wantStatus(t, resp, http.StatusNoContent)
	if len(resp.body) != 0 || resp.header.Get("Content-Type") != "" {
		t.Fatalf("preflight has a body: %q %v", resp.body, resp.header)
	}
	want := map[string]string{
		"Access-Control-Allow-Origin":      "https://totp.example.com",
		"Access-Control-Allow-Credentials": "true",
		"Access-Control-Allow-Methods":     "GET,HEAD,PUT,PATCH,POST,DELETE",
		"Access-Control-Allow-Headers":     "content-type",
		"Vary":                             "Origin, Access-Control-Request-Headers",
		"Content-Length":                   "0",
	}
	for k, v := range want {
		if got := resp.header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	resp = env.do("OPTIONS", "/api/anything/at/all", nil)
	wantStatus(t, resp, http.StatusNoContent)
	if resp.header.Get("Access-Control-Allow-Headers") != "" || resp.header.Get("Vary") != "Origin, Access-Control-Request-Headers" {
		t.Fatalf("preflight without requested headers: %v", resp.header)
	}
}

// TestAPIConventions_CORSOtherOrigin 对应场景 “Other origin”，并确认 FrontendURL 为空时使用默认来源。
func TestAPIConventions_CORSOtherOrigin(t *testing.T) {
	env := newEnv(t, envOptions{frontendURL: "https://totp.example.com"})
	tok := env.access(adminID, "admin")
	resp := env.do("GET", "/api/users/profile", nil, append(bearer(tok), "Origin", "https://evil.example")...)
	wantStatus(t, resp, http.StatusOK)
	if got := resp.header.Get("Access-Control-Allow-Origin"); got != "https://totp.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q", got)
	}
	if resp.header.Get("Vary") != "Origin" || resp.header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("headers = %v", resp.header)
	}
	def := newEnv(t, envOptions{})
	if got := def.do("GET", "/api/nope", nil, "Origin", "https://evil.example").header.Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("default origin = %q", got)
	}
}

// TestParseQuery 确认查询串按 node:querystring 的规则解码并取首个值。
func TestParseQuery(t *testing.T) {
	q := parseQuery("search=%25&a=1&a=2&b&c=x+y&d=my%na&e=%E4%B8%AD&f=%E4%B8&%70age=3&g=50%25_off&h=%zz%41")
	want := map[string]string{
		"search": "%", "a": "1", "b": "", "c": "x y", "d": "my%na", "e": "中", "f": "\ufffd", "page": "3",
		"g": "50%_off", "h": "%zzA",
	}
	for k, v := range want {
		if got, ok := q.get(k); !ok || got != v {
			t.Errorf("%s = %q (%v), want %q", k, got, ok, v)
		}
	}
	if _, ok := q.get("missing"); ok {
		t.Errorf("missing key reported present")
	}
	many := strings.Repeat("x=1&", maxQueryPairs) + "late=1"
	if _, ok := parseQuery(many).get("late"); ok {
		t.Errorf("pairs beyond the limit were parsed")
	}
}

// TestPositiveInt 确认分页值只接受十进制数字且大于 0，溢出时钳制。
func TestPositiveInt(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"1", 1, true}, {"010", 10, true}, {"0", 0, false}, {"000", 0, false}, {"", 0, false}, {"-1", 0, false},
		{"+1", 0, false}, {"1.5", 0, false}, {"2abc", 0, false}, {" 1", 0, false}, {"\uff11", 0, false},
		{strings.Repeat("9", 30), math.MaxInt, true}, {"9223372036854775808", math.MaxInt, true},
	}
	for _, tc := range cases {
		got, ok := positiveInt(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("positiveInt(%q) = %d, %v; want %d, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	limit, offset, err := pagination(queryValues{"page": strings.Repeat("9", 30), "limit": "2"}, 10)
	if err != nil || limit != 2 || offset != math.MaxInt {
		t.Errorf("overflowing offset = %d, %d, %v", limit, offset, err)
	}
	limit, offset, err = pagination(queryValues{}, 20)
	if err != nil || limit != 20 || offset != 0 {
		t.Errorf("defaults = %d, %d, %v", limit, offset, err)
	}
	limit, offset, err = pagination(queryValues{"page": "3", "limit": "100"}, 10)
	if err != nil || limit != 100 || offset != 200 {
		t.Errorf("limit 100 = %d, %d, %v", limit, offset, err)
	}
	for _, raw := range []string{"101", "1000", strings.Repeat("9", 30)} {
		if _, _, err := pagination(queryValues{"limit": raw}, 10); err == nil {
			t.Errorf("limit %s accepted", raw)
		}
	}
}

// TestSearchTerm 确认搜索词按 JavaScript 的 trim().slice(0, 200) 规整。
func TestSearchTerm(t *testing.T) {
	cases := []struct{ in, want string }{
		{"  git  ", "git"},
		{"\u3000\ufeff\u00a0git\u2028\t", "git"},
		{"\u0085git", "\u0085git"},
		{strings.Repeat("a", 250), strings.Repeat("a", 200)},
		{strings.Repeat("a", 199) + "\U0001F600", strings.Repeat("a", 199) + "\ufffd"},
		{strings.Repeat("a", 198) + "\U0001F600b", strings.Repeat("a", 198) + "\U0001F600"},
		{strings.Repeat("中", 201), strings.Repeat("中", 200)},
	}
	for _, tc := range cases {
		if got := searchTerm(queryValues{"search": tc.in}); got != tc.want {
			t.Errorf("searchTerm(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestBearerToken 确认 Authorization 头按 passport-jwt 的规则解析。
func TestBearerToken(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"Bearer abc", "abc", true},
		{"bearer abc", "abc", true},
		{"BEARER abc", "abc", true},
		{"  Bearer \t abc  extra", "abc", true},
		{"Basic abc", "", false},
		{"Bearer", "", false},
		{"Bearer ", "", false},
		{"", "", false},
		{"Token Bearer abc", "", false},
		{"Bearer\u00a0abc", "abc", true},
	}
	for _, tc := range cases {
		got, ok := bearerToken(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("bearerToken(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// TestJSPropertyOrder 确认请求体的键按 JavaScript 属性枚举顺序排列。
func TestJSPropertyOrder(t *testing.T) {
	body, err := parseJSONBody([]byte(`{"b":1,"10":2,"a":3,"2":4,"01":5,"b":6,"4294967295":7}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := []string{"2", "10", "b", "a", "01", "4294967295"}
	if strings.Join(body.keys, ",") != strings.Join(want, ",") {
		t.Fatalf("keys = %v, want %v", body.keys, want)
	}
	if string(body.fields["b"]) != "6" {
		t.Fatalf("duplicate key should keep the last value, got %s", body.fields["b"])
	}
}

// TestCleanPath 确认规范路径判断与 http.ServeMux 一致。
func TestCleanPath(t *testing.T) {
	cases := map[string]string{
		"/api/x": "/api/x", "/api/x/": "/api/x/", "/api//x": "/api/x", "/api/./x": "/api/x", "/api/x/..": "/api",
		"": "/", "api": "/api",
	}
	for in, want := range cases {
		if got := cleanPath(in); got != want {
			t.Errorf("cleanPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestToValidUTF8 确认非法 UTF-8 按 WHATWG 的最大子段规则替换，与 Node 的 Buffer 解码一致。
func TestToValidUTF8(t *testing.T) {
	cases := []struct {
		in   []byte
		want string
	}{
		{[]byte("ok"), "ok"},
		{[]byte{0xE4, 0xB8}, "\ufffd"},
		{[]byte{0xE4, 0xB8, 'a'}, "\ufffda"},
		{[]byte{0xF0, 0x9F, 0x98}, "\ufffd"},
		{[]byte{0xC0, 0x80}, "\ufffd\ufffd"},
		{[]byte{0xED, 0xA0, 0x80}, "\ufffd\ufffd\ufffd"},
		{[]byte{0xFF, 'x', 0x80}, "\ufffdx\ufffd"},
		{[]byte("\ufffd"), "\ufffd"},
	}
	for _, tc := range cases {
		if got := toValidUTF8(tc.in); got != tc.want {
			t.Errorf("toValidUTF8(% x) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
