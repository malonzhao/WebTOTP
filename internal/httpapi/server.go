package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/config"
	"github.com/malonzhao/WebTOTP/internal/i18n"
	"github.com/malonzhao/WebTOTP/internal/pathutil"
	"github.com/malonzhao/WebTOTP/internal/secretbox"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// Deps 是构造 API 处理器所需的依赖。
type Deps struct {
	Store       *store.DB
	Tokens      *auth.Tokens
	Box         *secretbox.Box
	Catalog     *i18n.Catalog
	FrontendURL string
	Now         func() time.Time
	Logger      *slog.Logger
	Web         http.Handler
	// TrustedProxies 是允许以 X-Forwarded-For 声明客户端地址的对端范围。
	TrustedProxies []netip.Prefix
	// HashPassword 计算新密码的哈希，为空时使用 auth.HashPassword。
	HashPassword func(password string) (string, error)
	// VerifyPassword 判断密码是否与哈希匹配，为空时使用 auth.VerifyPassword。
	VerifyPassword func(hash, password string) bool
	// PasswordCost 是登录成功后无需重哈希的最低 bcrypt cost，为零时使用 auth.PasswordCost。
	PasswordCost int
	// DummyPasswordHash 是未知或停用用户登录时比较的哈希，为空时使用 auth.DummyPasswordHash。
	DummyPasswordHash string
}

// server 持有各处理器共享的依赖与路由表。
type server struct {
	store       *store.DB
	tokens      *auth.Tokens
	box         *secretbox.Box
	catalog     *i18n.Catalog
	frontendURL string
	now         func() time.Time
	logger      *slog.Logger
	routes      *http.ServeMux

	trustedProxies    []netip.Prefix
	limiter           *loginLimiter
	secondaryLimiter  *secondaryLimiter
	hashPassword      func(password string) (string, error)
	verifyPassword    func(hash, password string) bool
	passwordCost      int
	dummyPasswordHash string
}

// New 返回整个站点的处理器：/api 及其子路径走 API，其余交给 Deps.Web，Web 为空时返回 404。
func New(d Deps) http.Handler {
	s := newServer(d)
	s.register()
	return s.handler(d.Web)
}

// newServer 按依赖构造 server 并补齐默认值，尚未注册路由。
func newServer(d Deps) *server {
	s := &server{
		store:       d.Store,
		tokens:      d.Tokens,
		box:         d.Box,
		catalog:     d.Catalog,
		frontendURL: d.FrontendURL,
		now:         d.Now,
		logger:      d.Logger,
		routes:      http.NewServeMux(),

		trustedProxies:    d.TrustedProxies,
		limiter:           newLoginLimiter(loginLimiterCapacity),
		secondaryLimiter:  newSecondaryLimiter(secondaryLimiterCapacity),
		hashPassword:      d.HashPassword,
		verifyPassword:    d.VerifyPassword,
		passwordCost:      d.PasswordCost,
		dummyPasswordHash: d.DummyPasswordHash,
	}
	if s.frontendURL == "" {
		s.frontendURL = config.DefaultFrontendURL
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.logger == nil {
		s.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if s.hashPassword == nil {
		s.hashPassword = auth.HashPassword
	}
	if s.verifyPassword == nil {
		s.verifyPassword = auth.VerifyPassword
	}
	if s.passwordCost == 0 {
		s.passwordCost = auth.PasswordCost
	}
	return s
}

// handler 组装中间件链，并按路径在 API 与 web 之间分流。
func (s *server) handler(web http.Handler) http.Handler {
	api := s.recoverPanics(securityHeaders(s.cors(negotiateLanguage(http.HandlerFunc(s.dispatch)))))
	if web == nil {
		web = http.NotFoundHandler()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if pathutil.IsAPIPath(r.URL.Path) {
			api.ServeHTTP(w, r)
			return
		}
		web.ServeHTTP(w, r)
	})
}

// register 注册 20 条 API 路由与返回 JSON 404 的兜底路由。
func (s *server) register() {
	s.routes.Handle("POST /api/auth/login", s.public(s.login))
	s.routes.Handle("POST /api/auth/refresh", s.public(s.refresh))
	s.routes.Handle("POST /api/auth/logout", s.public(s.logout))

	s.routes.Handle("GET /api/users/profile", s.protected(s.profile))
	s.routes.Handle("PATCH /api/users/password", s.protected(s.changePassword))
	s.routes.Handle("PATCH /api/users/username", s.protected(s.changeUsername))
	s.routes.Handle("PUT /api/users/secondary-password", s.protected(s.setSecondaryPassword))
	s.routes.Handle("DELETE /api/users/secondary-password", s.protected(s.clearSecondaryPassword))
	s.routes.Handle("POST /api/users/secondary-password/verify", s.protected(s.verifySecondaryPassword))

	s.routes.Handle("GET /api/platforms", s.protected(s.listPlatforms))
	s.routes.Handle("GET /api/platforms/{id}", s.protected(s.getPlatform))
	s.routes.Handle("POST /api/platforms", s.protected(s.createPlatform))
	s.routes.Handle("PUT /api/platforms/{id}", s.protected(s.renamePlatform))
	s.routes.Handle("DELETE /api/platforms/{id}", s.protected(s.deletePlatform))

	s.routes.Handle("GET /api/user-platforms", s.protected(s.listBindings))
	s.routes.Handle("POST /api/user-platforms", s.protected(s.createBinding))
	s.routes.Handle("PATCH /api/user-platforms/{id}", s.protected(s.updateBinding))
	s.routes.Handle("DELETE /api/user-platforms/{id}", s.protected(s.deleteBinding))
	s.routes.Handle("POST /api/user-platforms/otp/batch", s.protected(s.batchCodes))
	s.routes.Handle("POST /api/user-platforms/{id}/reveal", s.protected(s.revealBinding))

	s.routes.Handle(pathutil.APIPrefix+"/", s.public(routeNotFound))
}

// dispatch 拒绝非规范路径，去掉一个末尾斜杠后交给路由表，路由表中没有任何模式匹配时返回 JSON 404。
func (s *server) dispatch(w http.ResponseWriter, r *http.Request) {
	escaped := r.URL.EscapedPath()
	if r.URL.Path == pathutil.APIPrefix || cleanPath(escaped) != escaped {
		s.writeError(w, r, routeNotFound(w, r))
		return
	}
	if len(escaped) > len(pathutil.APIPrefix)+1 && strings.HasSuffix(escaped, "/") {
		r = r.Clone(r.Context())
		r.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
		r.URL.RawPath = strings.TrimSuffix(r.URL.RawPath, "/")
	}
	if _, pattern := s.routes.Handler(r); pattern == "" {
		s.writeError(w, r, routeNotFound(w, r))
		return
	}
	s.routes.ServeHTTP(w, r)
}

// routeNotFound 返回 Nest 风格的 404，消息中的路径不含 /api 前缀但保留查询串。
func routeNotFound(_ http.ResponseWriter, r *http.Request) error {
	uri := r.RequestURI
	if uri == "" {
		uri = r.URL.RequestURI()
	}
	if rest, ok := strings.CutPrefix(uri, pathutil.APIPrefix); ok {
		uri = rest
	}
	if uri == "" || uri[0] == '?' {
		uri = "/" + uri
	}
	return notFound("Cannot " + r.Method + " " + uri)
}

// cleanPath 按 http.ServeMux 的规则返回规范路径，保留末尾斜杠。
func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	if p[0] != '/' {
		p = "/" + p
	}
	np := path.Clean(p)
	if p[len(p)-1] == '/' && np != "/" {
		if len(p) == len(np)+1 && strings.HasPrefix(p, np) {
			np = p
		} else {
			np += "/"
		}
	}
	return np
}
