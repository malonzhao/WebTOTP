package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/malonzhao/WebTOTP/internal/auth"
	"github.com/malonzhao/WebTOTP/internal/config"
	"github.com/malonzhao/WebTOTP/internal/httpapi"
	"github.com/malonzhao/WebTOTP/internal/i18n"
	"github.com/malonzhao/WebTOTP/internal/secretbox"
	"github.com/malonzhao/WebTOTP/internal/store"
	"github.com/malonzhao/WebTOTP/internal/webui"
)

// exitOK 是正常结束时的退出状态。
const exitOK = 0

// exitFailure 是启动失败或关闭异常时的退出状态。
const exitFailure = 1

// exitUsage 是命令行参数错误时的退出状态。
const exitUsage = 2

// shutdownTimeout 是收到停止信号后等待进行中请求结束的上限，小于 Docker 默认的 10 秒停止超时。
const shutdownTimeout = 8 * time.Second

// readHeaderTimeout 是读取请求头的上限。
const readHeaderTimeout = 10 * time.Second

// readTimeout 是读取整个请求的上限。
const readTimeout = 60 * time.Second

// writeTimeout 是写完响应的上限。
const writeTimeout = 60 * time.Second

// idleTimeout 是 keep-alive 连接空闲等待下一个请求的上限。
const idleTimeout = 120 * time.Second

// usageText 是命令行用法说明，列出启动服务器、轮换加密密钥、健康探测与打印版本四种用法。
const usageText = "usage: webtotp [--web-dir DIR] starts the server; webtotp rotate-key re-encrypts the stored secrets from ENCRYPTION_KEY to NEW_ENCRYPTION_KEY (both read from the environment or .env) while the server is stopped; webtotp healthcheck exits 0 when the server on PORT (read from the environment or .env, default 8080) of this host answers an API request within 3 seconds; webtotp --version prints the version"

// webSource 描述 Web 应用的来源，用于启动日志。
type webSource string

// 以下常量是 Web 应用可能的来源。
const (
	webEmbedded  webSource = "embedded"
	webDirectory webSource = "directory"
	webNone      webSource = "none"
)

// options 是解析后的命令行参数。
type options struct {
	webDir      string
	showVersion bool
}

// serverHooks 是服务器的监听器来源与关闭超时，listener 为 nil 时在 :PORT 上监听。
type serverHooks struct {
	listener        net.Listener
	shutdownTimeout time.Duration
}

// listen 返回预先提供的监听器，没有时在通配地址的 port 端口上监听。
func (h serverHooks) listen(port int) (net.Listener, error) {
	if h.listener != nil {
		return h.listener, nil
	}
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return nil, fmt.Errorf("listen on port %d: %w", port, err)
	}
	return listener, nil
}

// run 第一个参数为 rotate-key 或 healthcheck 时执行对应子命令，带 --version 时向 stdout 打印版本，否则按参数、环境与工作目录启动服务器，直到 ctx 结束后优雅关闭，返回进程退出状态。
func run(ctx context.Context, args []string, lookup config.LookupFunc, workDir string, stdout, stderr io.Writer) int {
	return runWithHooks(ctx, args, lookup, workDir, stdout, stderr, serverHooks{shutdownTimeout: shutdownTimeout})
}

// runWithHooks 与 run 相同，但服务器的监听器与关闭超时取自 hooks。
func runWithHooks(ctx context.Context, args []string, lookup config.LookupFunc, workDir string, stdout, stderr io.Writer, hooks serverHooks) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	if len(args) > 0 {
		switch args[0] {
		case rotateKeyCommand:
			return runRotateKey(ctx, args[1:], lookup, workDir, logger)
		case healthcheckCommand:
			return runHealthcheck(ctx, args[1:], lookup, workDir, logger)
		}
	}

	opts, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		logger.Info(usageText)
		return exitOK
	}
	if err != nil {
		logger.Error("invalid command line", "error", err, "usage", usageText)
		return exitUsage
	}
	if opts.showVersion {
		if _, err := fmt.Fprintln(stdout, version); err != nil {
			logger.Error("print version", "error", err)
			return exitFailure
		}
		return exitOK
	}

	cfg, err := config.Load(workDir, lookup)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return exitFailure
	}
	if cfg.RefreshSecretDerived {
		logger.Warn("JWT_REFRESH_SECRET is not set; signing refresh tokens with a key derived from JWT_SECRET; set JWT_REFRESH_SECRET to its own random value of at least 32 bytes")
	}

	path, err := store.ResolveDatabasePath(cfg.DatabaseURL, homeDirFrom(lookup))
	if err != nil {
		logger.Error("cannot start", "error", err)
		return exitFailure
	}
	if err := dropPrivileges(path, lookup, logger); err != nil {
		logger.Error("cannot start", "error", err, "database", path)
		return exitFailure
	}

	web, source, webDir, err := resolveWeb(opts.webDir, cfg.WebDir)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return exitFailure
	}
	if source == webNone {
		logger.Warn("no web app is available: the executable contains no web bundle and no web directory was given; serving the API only")
	}

	unlock, err := store.LockDatabase(path, logger)
	if errors.Is(err, store.ErrDatabaseLocked) {
		logger.Error("cannot start", "error", err, "database", path, "hint", "another WebTOTP server or a running rotate-key uses this database; stop it or wait for it to finish")
		return exitFailure
	}
	if err != nil {
		logger.Error("cannot start", "error", err, "database", path)
		return exitFailure
	}
	return releaseLock(logger, unlock, startServer(ctx, cfg, path, web, source, webDir, logger, hooks))
}

// startServer 在已持有数据库锁时打开数据库、开始监听并提供服务，直到 ctx 结束后优雅关闭，返回进程退出状态。
func startServer(ctx context.Context, cfg config.Config, path string, web http.Handler, source webSource, webDir string, logger *slog.Logger, hooks serverHooks) int {
	db, err := openDatabase(ctx, cfg, path, logger)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return exitFailure
	}

	handler, err := newHandler(cfg, db, web, logger)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return closeDatabase(logger, db, exitFailure)
	}

	listener, err := hooks.listen(cfg.Port)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return closeDatabase(logger, db, exitFailure)
	}

	webAttrs := []any{"web", string(source)}
	if source == webDirectory {
		webAttrs = append(webAttrs, "web_dir", webDir)
	}
	logger.Info("server started", append([]any{"version", version, "address", listener.Addr().String(), "database", db.Path()}, webAttrs...)...)

	return serve(ctx, logger, newHTTPServer(handler, logger), listener, db, hooks.shutdownTimeout)
}

// parseArgs 解析命令行参数，只接受 --web-dir 与 --version，拒绝未知参数与多余的位置参数。
func parseArgs(args []string) (options, error) {
	var opts options
	fs := flag.NewFlagSet("webtotp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.webDir, "web-dir", "", "directory to serve the web app from instead of the embedded bundle")
	fs.BoolVar(&opts.showVersion, "version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return opts, nil
}

// resolveWeb 按 --web-dir、WEB_DIR、内嵌产物的优先级选出 Web 处理器，并返回其来源与所用目录。
func resolveWeb(flagDir, envDir string) (http.Handler, webSource, string, error) {
	dir := flagDir
	if dir == "" {
		dir = envDir
	}
	if dir != "" {
		h, err := webui.FromDir(dir)
		if err != nil {
			return nil, "", "", fmt.Errorf("web app: %w", err)
		}
		return h, webDirectory, dir, nil
	}
	h, ok := webui.Embedded()
	if !ok {
		return h, webNone, "", nil
	}
	return h, webEmbedded, "", nil
}

// homeDirFrom 返回从给定环境读取用户主目录的函数，变量缺失或为空时返回错误。
func homeDirFrom(lookup config.LookupFunc) func() (string, error) {
	key := "HOME"
	if runtime.GOOS == "windows" {
		key = "USERPROFILE"
	}
	return func() (string, error) {
		home, ok := lookup(key)
		if !ok || home == "" {
			return "", fmt.Errorf("%s is not set", key)
		}
		return home, nil
	}
}

// openDatabase 打开 path 处的数据库、按是否为新库检查密钥与管理员密码，再完成 schema 准备，失败时关闭已打开的连接。
func openDatabase(ctx context.Context, cfg config.Config, path string, logger *slog.Logger) (*store.DB, error) {
	db, err := store.Open(ctx, path, store.Options{Logger: logger})
	if err != nil {
		return nil, err
	}
	initialized, err := db.Initialized(ctx)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	if err := checkFirstRun(cfg, initialized, logger); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	err = db.Prepare(ctx, store.PrepareOptions{
		HashPassword:  auth.HashPassword,
		AdminPassword: cfg.AdminPassword,
		OnAdminPasswordGenerated: func(password string) {
			logger.Warn("initial administrator password generated",
				"username", store.SeedUsername,
				"password", password,
				"hint", "sign in and change this password now; this is the only time it is logged, and setting ADMIN_PASSWORD before the first start avoids it")
		},
	})
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// checkFirstRun 在新库上拒绝密钥弱点与过短的 ADMIN_PASSWORD，在已初始化的库上为每个弱点记一条警告并说明 ADMIN_PASSWORD 被忽略。
func checkFirstRun(cfg config.Config, initialized bool, logger *slog.Logger) error {
	if initialized {
		for _, w := range cfg.Weaknesses {
			logger.Warn("weak secret", "problem", w.Problem, "variables", strings.Join(w.Variables, ","), "remedy", w.Remedy)
		}
		if cfg.AdminPassword != "" {
			logger.Info("ADMIN_PASSWORD is ignored because the database is already initialized; no stored password was changed")
		}
		return nil
	}
	var errs []error
	if len(cfg.Weaknesses) > 0 {
		problems := make([]string, 0, len(cfg.Weaknesses))
		for _, w := range cfg.Weaknesses {
			problems = append(problems, w.Problem)
		}
		errs = append(errs, fmt.Errorf("refusing to initialize a new database with weak secrets: %s; generate ENCRYPTION_KEY with `openssl rand -hex 16` and each JWT secret with `openssl rand -hex 32`", strings.Join(problems, "; ")))
	}
	if cfg.AdminPassword != "" {
		if err := store.CheckAdminPassword(cfg.AdminPassword); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// newHandler 用配置与数据库构造整个站点的 HTTP 处理器。
func newHandler(cfg config.Config, db *store.DB, web http.Handler, logger *slog.Logger) (http.Handler, error) {
	box, err := secretbox.New(cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	catalog, err := i18n.Load()
	if err != nil {
		return nil, err
	}
	tokens := auth.NewTokens(auth.TokenConfig{
		AccessSecret:          cfg.JWTSecret,
		RefreshSecret:         cfg.JWTRefreshSecret,
		AccessLifetimeSeconds: config.TokenLifetimeSeconds(cfg.AccessTokenTTL),
	})
	dummy, err := auth.DummyPasswordHash()
	if err != nil {
		return nil, err
	}
	return httpapi.New(httpapi.Deps{
		Store:             db,
		Tokens:            tokens,
		Box:               box,
		Catalog:           catalog,
		FrontendURL:       cfg.FrontendURL,
		Logger:            logger,
		Web:               web,
		TrustedProxies:    cfg.TrustedProxies,
		DummyPasswordHash: dummy,
	}), nil
}

// newHTTPServer 返回带保守超时、错误日志接入 logger 的 http.Server。
func newHTTPServer(handler http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}

// serve 在 listener 上提供服务，ctx 结束后停止接收新连接、在 timeout 内等待进行中的请求并关闭数据库。
func serve(ctx context.Context, logger *slog.Logger, srv *http.Server, listener net.Listener, db *store.DB, timeout time.Duration) int {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		logger.Error("server stopped unexpectedly", "error", err)
		return closeDatabase(logger, db, exitFailure)
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", timeout.String())
	code := exitOK
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("in-flight requests did not finish in time", "error", err)
		code = exitFailure
		if err := srv.Close(); err != nil {
			logger.Error("close server", "error", err)
		}
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped with an error", "error", err)
		code = exitFailure
	}
	code = closeDatabase(logger, db, code)
	if code == exitOK {
		logger.Info("server stopped")
	}
	return code
}

// releaseLock 释放数据库锁，失败时记日志并返回失败状态，否则原样返回 code。
func releaseLock(logger *slog.Logger, unlock func() error, code int) int {
	if err := unlock(); err != nil {
		logger.Error("release database lock", "error", err)
		return exitFailure
	}
	return code
}

// closeDatabase 关闭数据库，失败时记日志并返回失败状态，否则原样返回 code。
func closeDatabase(logger *slog.Logger, db *store.DB, code int) int {
	if err := db.Close(); err != nil {
		logger.Error("close database", "error", err)
		return exitFailure
	}
	return code
}
