package webui

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
)

// indexName 是 Web 产物入口页的文件名。
const indexName = "index.html"

// assetsPrefix 是带内容哈希、可长期缓存的文件所在目录前缀。
const assetsPrefix = "assets/"

// indexCacheControl 是入口页的缓存策略。
const indexCacheControl = "no-cache"

// assetsCacheControl 是 assets 目录下文件的缓存策略。
const assetsCacheControl = "public, max-age=31536000, immutable"

// contentSecurityPolicy 是 Web 页面所有响应携带的内容安全策略。
const contentSecurityPolicy = "default-src 'self'; base-uri 'self'; connect-src 'self'; font-src 'self' data:; form-action 'self'; frame-ancestors 'none'; img-src 'self' data:; object-src 'none'; script-src 'self'; script-src-attr 'none'; style-src 'self' 'unsafe-inline'"

// securityHeaders 是 Web 页面所有响应（含错误响应）都携带的安全响应头。
var securityHeaders = [][2]string{
	{"Content-Security-Policy", contentSecurityPolicy},
	{"X-Frame-Options", "DENY"},
	{"X-Content-Type-Options", "nosniff"},
	{"Referrer-Policy", "no-referrer"},
}

// bundle 是构建时内嵌的 Web 产物目录。
//
//go:embed all:bundle
var bundle embed.FS

// contentTypes 是不依赖操作系统 mime 数据库的常见 Web 扩展名到 Content-Type 的映射。
var contentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json",
	".map":         "application/json",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".gif":         "image/gif",
	".webp":        "image/webp",
	".ico":         "image/x-icon",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".txt":         "text/plain; charset=utf-8",
	".webmanifest": "application/manifest+json",
	".wasm":        "application/wasm",
}

// handler 基于一个文件系统提供 Web 产物，未命中文件时回退到入口页。
type handler struct {
	fsys      fs.FS
	available bool
}

// New 返回基于 fsys 提供 Web 产物的处理器，fsys 根下没有 index.html 时对所有请求返回 404。
func New(fsys fs.FS) http.Handler {
	return &handler{fsys: fsys, available: hasIndex(fsys)}
}

// FromDir 返回基于目录 dir 提供 Web 产物的处理器，目录不存在或缺少 index.html 时返回错误。
func FromDir(dir string) (http.Handler, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("web directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("web directory %q is not a directory", dir)
	}
	fsys := os.DirFS(dir)
	if !hasIndex(fsys) {
		return nil, fmt.Errorf("web directory %q has no %s", dir, indexName)
	}
	return &handler{fsys: fsys, available: true}, nil
}

// Embedded 返回基于内嵌产物的处理器，以及内嵌产物是否存在。
func Embedded() (http.Handler, bool) {
	fsys, err := fs.Sub(bundle, "bundle")
	if err != nil {
		panic(fmt.Sprintf("webui: open embedded bundle: %v", err))
	}
	h := &handler{fsys: fsys, available: hasIndex(fsys)}
	return h, h.available
}

// hasIndex 判断 fsys 根下是否有作为入口页的普通文件 index.html。
func hasIndex(fsys fs.FS) bool {
	info, err := fs.Stat(fsys, indexName)
	return err == nil && info.Mode().IsRegular()
}

// ServeHTTP 返回请求路径对应的普通文件，点段路径与 assets 下未命中的路径返回 404，其余未命中时返回 index.html。
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w.Header())
	cleaned := path.Clean("/" + r.URL.Path)
	if isAPIPath(r.URL.Path) || isAPIPath(cleaned) || !h.available {
		writeError(w, r, http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, r, http.StatusMethodNotAllowed)
		return
	}
	if hasDotSegment(cleaned) {
		writeError(w, r, http.StatusNotFound)
		return
	}
	if name, ok := assetName(r.URL.Path, cleaned); ok && h.serveAsset(w, r, name) {
		return
	}
	if strings.HasPrefix(cleaned, "/"+assetsPrefix) {
		writeError(w, r, http.StatusNotFound)
		return
	}
	h.serveIndex(w, r)
}

// setSecurityHeaders 把 Web 页面的安全响应头写入 header。
func setSecurityHeaders(header http.Header) {
	for _, kv := range securityHeaders {
		header.Set(kv[0], kv[1])
	}
}

// hasDotSegment 判断路径中是否有以 "." 开头的段。
func hasDotSegment(p string) bool {
	for _, segment := range strings.Split(p, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

// serveAsset 在 name 是普通文件时返回该文件并报告 true，否则不写响应并报告 false。
func (h *handler) serveAsset(w http.ResponseWriter, r *http.Request, name string) bool {
	f, info, err := openRegular(h.fsys, name)
	if err != nil {
		return false
	}
	defer f.Close()
	content, err := readSeeker(f)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError)
		return true
	}
	if strings.HasPrefix(name, assetsPrefix) {
		w.Header().Set("Cache-Control", assetsCacheControl)
	}
	w.Header().Set("Content-Type", contentType(name))
	http.ServeContent(w, r, name, info.ModTime(), content)
	return true
}

// serveIndex 以 no-cache 策略返回入口页。
func (h *handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	f, info, err := openRegular(h.fsys, indexName)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeError(w, r, http.StatusNotFound)
		} else {
			writeError(w, r, http.StatusInternalServerError)
		}
		return
	}
	defer f.Close()
	content, err := readSeeker(f)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", indexCacheControl)
	w.Header().Set("Content-Type", contentType(indexName))
	http.ServeContent(w, r, indexName, info.ModTime(), content)
}

// openRegular 打开 fsys 中的 name，并在其不是普通文件时返回 fs.ErrNotExist。
func openRegular(fsys fs.FS, name string) (fs.File, fs.FileInfo, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, nil, fmt.Errorf("open %q: %w", name, err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, fmt.Errorf("stat %q: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, fmt.Errorf("open %q: not a regular file: %w", name, fs.ErrNotExist)
	}
	return f, info, nil
}

// readSeeker 返回文件内容的可定位读取器，文件本身不支持定位时读入内存。
func readSeeker(f fs.File) (io.ReadSeeker, error) {
	if rs, ok := f.(io.ReadSeeker); ok {
		return rs, nil
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read web file: %w", err)
	}
	return bytes.NewReader(data), nil
}

// assetName 把请求路径转换为 fs.FS 中的文件名，路径非法、指向根或入口页、含点段时报告 false。
func assetName(raw, cleaned string) (string, bool) {
	if strings.ContainsAny(raw, "\\\x00") || hasDotSegment(cleaned) {
		return "", false
	}
	name := strings.TrimPrefix(cleaned, "/")
	if name == "" || name == indexName || !fs.ValidPath(name) {
		return "", false
	}
	return name, true
}

// isAPIPath 判断路径是否为 /api 或位于 /api/ 之下。
func isAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/")
}

// contentType 按扩展名返回 Content-Type，内置表优先，其次标准库，最终兜底 application/octet-stream。
func contentType(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if ct, ok := contentTypes[ext]; ok {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// writeError 写出纯文本错误响应，HEAD 请求不写响应体。
func writeError(w http.ResponseWriter, r *http.Request, status int) {
	body := http.StatusText(status) + "\n"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body)
	}
}
