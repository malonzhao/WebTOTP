package webui

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// indexBody 是测试产物中入口页的内容。
const indexBody = "<!doctype html><title>index</title><script>theme()</script>"

// testBundle 返回模拟 Vite 构建产物的内存文件系统。
func testBundle() fstest.MapFS {
	return fstest.MapFS{
		"index.html":              {Data: []byte(indexBody)},
		".gitkeep":                {Data: []byte("placeholder")},
		"favicon.svg":             {Data: []byte("<svg></svg>")},
		"robots.txt":              {Data: []byte("User-agent: *")},
		"site.webmanifest":        {Data: []byte(`{"name":"x"}`)},
		"logo.PNG":                {Data: []byte("png")},
		"data.unknownext":         {Data: []byte("raw")},
		"assets/app-abc123.js":    {Data: []byte("console.log(1)")},
		"assets/index-def456.css": {Data: []byte("body{}")},
		"assets/font-1.woff2":     {Data: []byte("woff2")},
		"assets/nested/chunk.mjs": {Data: []byte("export {}")},
	}
}

// serve 以给定方法与路径请求处理器并返回响应记录。
func serve(t *testing.T, h http.Handler, method, p string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/", nil)
	req.URL = &url.URL{Path: p}
	req.RequestURI = p
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// assertIndex 断言响应是以 no-cache 返回的入口页。
func assertIndex(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != indexBody {
		t.Fatalf("body = %q, want index.html", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestBundleFileServedWithContentType(t *testing.T) {
	h := New(testBundle())
	cases := []struct {
		path, body, contentType string
	}{
		{"/assets/app-abc123.js", "console.log(1)", "text/javascript; charset=utf-8"},
		{"/assets/index-def456.css", "body{}", "text/css; charset=utf-8"},
		{"/assets/font-1.woff2", "woff2", "font/woff2"},
		{"/assets/nested/chunk.mjs", "export {}", "text/javascript; charset=utf-8"},
		{"/favicon.svg", "<svg></svg>", "image/svg+xml"},
		{"/robots.txt", "User-agent: *", "text/plain; charset=utf-8"},
		{"/site.webmanifest", `{"name":"x"}`, "application/manifest+json"},
		{"/logo.PNG", "png", "image/png"},
		{"/data.unknownext", "raw", "application/octet-stream"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			rec := serve(t, h, http.MethodGet, tc.path)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Body.String(); got != tc.body {
				t.Fatalf("body = %q, want %q", got, tc.body)
			}
			if got := rec.Header().Get("Content-Type"); got != tc.contentType {
				t.Fatalf("Content-Type = %q, want %q", got, tc.contentType)
			}
		})
	}
}

func TestContentTypeTable(t *testing.T) {
	cases := map[string]string{
		"a.html":        "text/html; charset=utf-8",
		"a.js":          "text/javascript; charset=utf-8",
		"a.mjs":         "text/javascript; charset=utf-8",
		"a.css":         "text/css; charset=utf-8",
		"a.json":        "application/json",
		"a.js.map":      "application/json",
		"a.svg":         "image/svg+xml",
		"a.png":         "image/png",
		"a.jpg":         "image/jpeg",
		"a.jpeg":        "image/jpeg",
		"a.gif":         "image/gif",
		"a.webp":        "image/webp",
		"a.ico":         "image/x-icon",
		"a.woff":        "font/woff",
		"a.woff2":       "font/woff2",
		"a.ttf":         "font/ttf",
		"a.txt":         "text/plain; charset=utf-8",
		"a.webmanifest": "application/manifest+json",
		"a.wasm":        "application/wasm",
		"noext":         "application/octet-stream",
	}
	for name, want := range cases {
		if got := contentType(name); got != want {
			t.Errorf("contentType(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestDeepLinkFallsBackToIndex(t *testing.T) {
	h := New(testBundle())
	for _, p := range []string{"/dashboard/settings", "/login", "/platforms/42", "/apiary", "/missing.js"} {
		t.Run(p, func(t *testing.T) {
			assertIndex(t, serve(t, h, http.MethodGet, p))
		})
	}
}

func TestEntryPageNoCache(t *testing.T) {
	h := New(testBundle())
	for _, p := range []string{"/", "/index.html", ""} {
		t.Run(p, func(t *testing.T) {
			assertIndex(t, serve(t, h, http.MethodGet, p))
		})
	}
}

func TestHashedAssetImmutable(t *testing.T) {
	h := New(testBundle())
	rec := serve(t, h, http.MethodGet, "/assets/app-abc123.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestMissingAssetFallsBackToIndex(t *testing.T) {
	assertIndex(t, serve(t, New(testBundle()), http.MethodGet, "/assets/missing.js"))
}

func TestPlainFileHasNoCacheControl(t *testing.T) {
	rec := serve(t, New(testBundle()), http.MethodGet, "/favicon.svg")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if _, ok := rec.Header()["Cache-Control"]; ok {
		t.Fatalf("Cache-Control = %q, want unset", rec.Header().Get("Cache-Control"))
	}
}

func TestDirectoryFallsBackToIndex(t *testing.T) {
	h := New(testBundle())
	for _, p := range []string{"/assets", "/assets/", "/assets/nested", "/assets/nested/"} {
		t.Run(p, func(t *testing.T) {
			assertIndex(t, serve(t, h, http.MethodGet, p))
		})
	}
}

func TestPlaceholderNotServed(t *testing.T) {
	assertIndex(t, serve(t, New(testBundle()), http.MethodGet, "/.gitkeep"))
}

func TestHeadMatchesGet(t *testing.T) {
	h := New(testBundle())
	paths := []string{"/", "/index.html", "/dashboard", "/assets/app-abc123.js", "/assets/missing.js", "/favicon.svg", "/assets/", "/api/auth/login"}
	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			get := serve(t, h, http.MethodGet, p)
			head := serve(t, h, http.MethodHead, p)
			if head.Code != get.Code {
				t.Fatalf("HEAD status = %d, GET status = %d", head.Code, get.Code)
			}
			if head.Body.Len() != 0 {
				t.Fatalf("HEAD body = %q, want empty", head.Body.String())
			}
			for _, k := range []string{"Content-Type", "Content-Length", "Cache-Control", "Allow"} {
				if g, hd := get.Header().Values(k), head.Header().Values(k); strings.Join(g, ",") != strings.Join(hd, ",") {
					t.Fatalf("%s: HEAD %q, GET %q", k, hd, g)
				}
			}
		})
	}
}

func TestHeadOverRealServer(t *testing.T) {
	srv := httptest.NewServer(New(testBundle()))
	defer srv.Close()
	for _, p := range []string{"/", "/dashboard", "/assets/app-abc123.js"} {
		resp, err := http.Head(srv.URL + p)
		if err != nil {
			t.Fatalf("HEAD %s: %v", p, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("HEAD %s status = %d", p, resp.StatusCode)
		}
		if resp.ContentLength <= 0 {
			t.Fatalf("HEAD %s Content-Length = %d", p, resp.ContentLength)
		}
	}
}

func TestOtherMethodsRejected(t *testing.T) {
	h := New(testBundle())
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions} {
		t.Run(m, func(t *testing.T) {
			rec := serve(t, h, m, "/")
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want 405", rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
				t.Fatalf("Allow = %q", got)
			}
			if strings.Contains(rec.Body.String(), indexBody) {
				t.Fatal("405 body contains index.html")
			}
		})
	}
}

func TestAPIPathsNeverGetIndex(t *testing.T) {
	h := New(testBundle())
	paths := []string{"/api", "/api/", "/api/auth/login", "/api/unknown", "//api/x", "/api/../dashboard", "/x/../api/y"}
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		for _, p := range paths {
			t.Run(m+" "+p, func(t *testing.T) {
				rec := serve(t, h, m, p)
				if rec.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want 404", rec.Code)
				}
				if strings.Contains(rec.Body.String(), indexBody) {
					t.Fatal("body is index.html")
				}
				if rec.Header().Get("Cache-Control") != "" {
					t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
				}
			})
		}
	}
}

func TestNoSecurityHeaders(t *testing.T) {
	h := New(testBundle())
	forbidden := []string{"X-Content-Type-Options", "Content-Security-Policy", "X-Frame-Options", "Strict-Transport-Security", "Referrer-Policy", "Access-Control-Allow-Origin"}
	for _, p := range []string{"/", "/dashboard", "/assets/app-abc123.js", "/favicon.svg"} {
		rec := serve(t, h, http.MethodGet, p)
		for _, k := range forbidden {
			if v := rec.Header().Get(k); v != "" {
				t.Errorf("%s: %s = %q", p, k, v)
			}
		}
	}
}

func TestAbsentBundleReturns404(t *testing.T) {
	cases := map[string]fs.FS{
		"empty":           fstest.MapFS{},
		"placeholder":     fstest.MapFS{".gitkeep": {Data: nil}},
		"index directory": fstest.MapFS{"index.html/x": {Data: []byte("x")}},
	}
	for name, fsys := range cases {
		t.Run(name, func(t *testing.T) {
			h := New(fsys)
			for _, p := range []string{"/", "/index.html", "/dashboard", "/.gitkeep"} {
				for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
					rec := serve(t, h, m, p)
					if rec.Code != http.StatusNotFound {
						t.Fatalf("%s %s status = %d, want 404", m, p, rec.Code)
					}
				}
			}
		})
	}
}

func TestEmbedded(t *testing.T) {
	h, available := Embedded()
	if h == nil {
		t.Fatal("Embedded returned nil handler")
	}
	entries, err := fs.ReadDir(bundle, "bundle")
	if err != nil {
		t.Fatalf("read embedded bundle: %v", err)
	}
	onlyPlaceholder := len(entries) == 1 && entries[0].Name() == placeholderName
	_, statErr := fs.Stat(bundle, "bundle/index.html")
	if available != (statErr == nil) {
		t.Fatalf("available = %v, index.html stat error = %v", available, statErr)
	}
	if onlyPlaceholder && available {
		t.Fatal("available = true for a bundle containing only the placeholder")
	}
	rec := serve(t, h, http.MethodGet, "/")
	if available {
		assertBodyNotEmpty(t, rec)
		return
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET / status = %d, want 404", rec.Code)
	}
	if rec := serve(t, h, http.MethodGet, "/.gitkeep"); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /.gitkeep status = %d, want 404", rec.Code)
	}
}

// assertBodyNotEmpty 断言响应为 200 且有响应体。
func assertBodyNotEmpty(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("status = %d, body length = %d", rec.Code, rec.Body.Len())
	}
}

func TestFromDirServesDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "override index")
	writeFile(t, filepath.Join(dir, "assets", "main-1.js"), "override js")
	h, err := FromDir(dir)
	if err != nil {
		t.Fatalf("FromDir: %v", err)
	}
	rec := serve(t, h, http.MethodGet, "/dashboard")
	if rec.Code != http.StatusOK || rec.Body.String() != "override index" {
		t.Fatalf("deep link: status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("index Cache-Control = %q", got)
	}
	rec = serve(t, h, http.MethodGet, "/assets/main-1.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "override js" {
		t.Fatalf("asset: status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("asset Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/javascript; charset=utf-8" {
		t.Fatalf("asset Content-Type = %q", got)
	}
}

func TestFromDirErrors(t *testing.T) {
	noIndex := t.TempDir()
	writeFile(t, filepath.Join(noIndex, "assets", "a.js"), "x")
	indexIsDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(indexIsDir, "index.html"), 0o755); err != nil {
		t.Fatal(err)
	}
	plainFile := filepath.Join(t.TempDir(), "file")
	writeFile(t, plainFile, "x")
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	for name, dir := range map[string]string{
		"no index":          noIndex,
		"index is dir":      indexIsDir,
		"not a directory":   plainFile,
		"missing directory": missing,
	} {
		t.Run(name, func(t *testing.T) {
			h, err := FromDir(dir)
			if err == nil {
				t.Fatal("FromDir succeeded, want error")
			}
			if h != nil {
				t.Fatal("FromDir returned a handler with an error")
			}
			if !strings.Contains(err.Error(), dir) {
				t.Fatalf("error %q does not name %q", err, dir)
			}
		})
	}
}

func TestPathTraversal(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "secret.txt"), "TOP-SECRET")
	web := filepath.Join(root, "web")
	writeFile(t, filepath.Join(web, "index.html"), indexBody)
	writeFile(t, filepath.Join(web, "assets", "a.js"), "asset")
	dirHandler, err := FromDir(web)
	if err != nil {
		t.Fatalf("FromDir: %v", err)
	}
	paths := []string{
		"/../secret.txt",
		"/../../secret.txt",
		"/assets/../../secret.txt",
		"//../secret.txt",
		"/..\\secret.txt",
		"\\..\\secret.txt",
		"/assets\\..\\..\\secret.txt",
		"../secret.txt",
		"/./../secret.txt",
		"/\x00/secret.txt",
		"/secret.txt\x00",
		"/" + strings.Repeat("../", 50) + "etc/passwd",
		"/" + strings.Repeat("a", 5000),
		"/index.html/x",
		"/%2e%2e/secret.txt",
		"/..%2fsecret.txt",
	}
	handlers := map[string]http.Handler{"dir": dirHandler, "mapfs": New(testBundle())}
	for hname, h := range handlers {
		for _, p := range paths {
			t.Run(hname+" "+p, func(t *testing.T) {
				rec := serve(t, h, http.MethodGet, p)
				if strings.Contains(rec.Body.String(), "TOP-SECRET") || strings.Contains(rec.Body.String(), "root:") {
					t.Fatalf("leaked content: %q", rec.Body.String())
				}
				if rec.Code != http.StatusOK || rec.Body.String() != indexBody {
					t.Fatalf("status = %d, body = %q, want index.html fallback", rec.Code, rec.Body.String())
				}
			})
		}
	}
}

func TestEncodedTraversalOverRealServer(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "secret.txt"), "TOP-SECRET")
	web := filepath.Join(root, "web")
	writeFile(t, filepath.Join(web, "index.html"), indexBody)
	h, err := FromDir(web)
	if err != nil {
		t.Fatalf("FromDir: %v", err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	for _, p := range []string{"/%2e%2e/secret.txt", "/..%2fsecret.txt", "/%2e%2e%2fsecret.txt", "/..%5csecret.txt", "/%5c..%5csecret.txt"} {
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.URL.Opaque = "//" + req.URL.Host + p
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		body := readBody(t, resp)
		if strings.Contains(body, "TOP-SECRET") {
			t.Fatalf("GET %s leaked content", p)
		}
		if resp.StatusCode != http.StatusOK || body != indexBody {
			t.Fatalf("GET %s: status = %d, body = %q", p, resp.StatusCode, body)
		}
	}
}

// readBody 读出并关闭响应体。
func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(data)
}

// writeFile 创建文件及其父目录并写入内容。
func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
