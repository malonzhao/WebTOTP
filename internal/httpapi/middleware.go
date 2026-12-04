package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/malonzhao/WebTOTP/internal/i18n"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// securityHeaderValues 是每个 API 响应上的安全响应头，沿用 helmet 的头集合并完全拒绝被嵌入框架。
var securityHeaderValues = [][2]string{
	{"Content-Security-Policy", "default-src 'self';base-uri 'self';font-src 'self' https: data:;form-action 'self';frame-ancestors 'none';img-src 'self' data:;object-src 'none';script-src 'self';script-src-attr 'none';style-src 'self' https: 'unsafe-inline';upgrade-insecure-requests"},
	{"Cross-Origin-Opener-Policy", "same-origin"},
	{"Cross-Origin-Resource-Policy", "same-origin"},
	{"Origin-Agent-Cluster", "?1"},
	{"Referrer-Policy", "no-referrer"},
	{"Strict-Transport-Security", "max-age=31536000; includeSubDomains"},
	{"X-Content-Type-Options", "nosniff"},
	{"X-Dns-Prefetch-Control", "off"},
	{"X-Download-Options", "noopen"},
	{"X-Frame-Options", "DENY"},
	{"X-Permitted-Cross-Domain-Policies", "none"},
	{"X-Xss-Protection", "0"},
}

// corsAllowedMethods 是预检响应中允许的方法列表。
const corsAllowedMethods = "GET,HEAD,PUT,PATCH,POST,DELETE"

// errGuardRejected 表示 bearer 鉴权失败。
var errGuardRejected = errors.New("bearer authentication failed")

// handlerFunc 是返回错误、由 public 统一渲染错误的处理器。
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

// userHandlerFunc 是已通过 bearer 鉴权、拿到当前用户的处理器。
type userHandlerFunc func(w http.ResponseWriter, r *http.Request, user store.User) error

// contextKey 是本包放入请求上下文的键类型。
type contextKey int

// languageKey 是协商出的语言在请求上下文中的键。
const languageKey contextKey = iota

// statusRecorder 记录响应头是否已经写出。
type statusRecorder struct {
	http.ResponseWriter
	wroteHeader bool
}

// WriteHeader 实现 http.ResponseWriter。
func (sr *statusRecorder) WriteHeader(code int) {
	sr.wroteHeader = true
	sr.ResponseWriter.WriteHeader(code)
}

// Write 实现 http.ResponseWriter。
func (sr *statusRecorder) Write(b []byte) (int, error) {
	sr.wroteHeader = true
	return sr.ResponseWriter.Write(b)
}

// Unwrap 供 http.ResponseController 取得底层 ResponseWriter。
func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

// recoverPanics 把处理器中的 panic 记入日志并返回不含细节的 500。
func (s *server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sr := &statusRecorder{ResponseWriter: w}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			s.logger.Error("panic while handling request",
				"method", r.Method, "path", r.URL.Path, "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
			if sr.wroteHeader {
				return
			}
			s.writeInternalError(sr, r)
		}()
		next.ServeHTTP(sr, r)
	})
}

// securityHeaders 在每个 API 响应上设置安全响应头。
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for _, kv := range securityHeaderValues {
			h.Set(kv[0], kv[1])
		}
		next.ServeHTTP(w, r)
	})
}

// cors 设置固定来源的跨域响应头，并对所有 OPTIONS 请求直接返回预检响应。
func (s *server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", s.frontendURL)
		h.Set("Access-Control-Allow-Credentials", "true")
		if r.Method != http.MethodOptions {
			h.Set("Vary", "Origin")
			next.ServeHTTP(w, r)
			return
		}
		h.Set("Access-Control-Allow-Methods", corsAllowedMethods)
		if requested := strings.Join(r.Header.Values("Access-Control-Request-Headers"), ", "); requested != "" {
			h.Set("Access-Control-Allow-Headers", requested)
		}
		h.Set("Vary", "Origin, Access-Control-Request-Headers")
		h.Set("Content-Length", "0")
		w.WriteHeader(http.StatusNoContent)
	})
}

// negotiateLanguage 按 Accept-Language 协商语言并放入请求上下文。
func negotiateLanguage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := i18n.Negotiate(strings.Join(r.Header.Values("Accept-Language"), ", "))
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), languageKey, lang)))
	})
}

// languageOf 返回请求协商出的语言。
func languageOf(r *http.Request) string {
	if lang, ok := r.Context().Value(languageKey).(string); ok {
		return lang
	}
	return i18n.DefaultLanguage
}

// public 把返回错误的处理器适配为 http.Handler，错误统一交给 writeError。
func (s *server) public(h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			s.writeError(w, r, err)
		}
	})
}

// protected 在调用处理器前完成 bearer 鉴权。
func (s *server) protected(h userHandlerFunc) http.Handler {
	return s.public(func(w http.ResponseWriter, r *http.Request) error {
		user, err := s.authenticate(r)
		if err != nil {
			return err
		}
		return h(w, r, user)
	})
}

// authenticate 校验 bearer 访问令牌并从库中读取当前仍启用、会话版本与令牌一致的用户。
func (s *server) authenticate(r *http.Request) (store.User, error) {
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		return store.User{}, errGuardRejected
	}
	claims, err := s.tokens.VerifyAccess(token)
	if err != nil {
		return store.User{}, errGuardRejected
	}
	user, err := s.store.UserByID(r.Context(), claims.Subject)
	if errors.Is(err, store.ErrNotFound) {
		return store.User{}, errGuardRejected
	}
	if err != nil {
		return store.User{}, fmt.Errorf("authenticate request: %w", err)
	}
	if !user.IsActive || claims.Version != user.TokenVersion {
		return store.User{}, errGuardRejected
	}
	return user, nil
}

// jsSpaceClass 是 JavaScript 正则 \s 所含字符的 RE2 字符类内容。
const jsSpaceClass = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// authHeaderPattern 是 passport-jwt 解析 Authorization 头的正则 /(\S+)\s+(\S+)/。
var authHeaderPattern = regexp.MustCompile(`([^` + jsSpaceClass + `]+)[` + jsSpaceClass + `]+([^` + jsSpaceClass + `]+)`)

// bearerToken 按 passport-jwt 的规则从 Authorization 头取出 bearer 令牌，scheme 不区分大小写。
func bearerToken(header string) (string, bool) {
	m := authHeaderPattern.FindStringSubmatch(header)
	if m == nil || strings.ToLower(m[1]) != "bearer" {
		return "", false
	}
	return m[2], true
}
