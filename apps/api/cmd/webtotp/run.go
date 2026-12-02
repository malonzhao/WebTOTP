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
	"time"

	"github.com/malonzhao/WebTOTP/apps/api/internal/auth"
	"github.com/malonzhao/WebTOTP/apps/api/internal/config"
	"github.com/malonzhao/WebTOTP/apps/api/internal/httpapi"
	"github.com/malonzhao/WebTOTP/apps/api/internal/i18n"
	"github.com/malonzhao/WebTOTP/apps/api/internal/secretbox"
	"github.com/malonzhao/WebTOTP/apps/api/internal/store"
	"github.com/malonzhao/WebTOTP/apps/api/internal/webui"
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

// usageText 是命令行用法说明。
const usageText = "usage: webtotp [--web-dir DIR]"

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
	webDir string
}

// run 按参数、环境与工作目录启动服务器，直到 ctx 结束后优雅关闭，返回进程退出状态。
func run(ctx context.Context, args []string, lookup config.LookupFunc, workDir string, stderr io.Writer) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	opts, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		logger.Info(usageText)
		return exitOK
	}
	if err != nil {
		logger.Error("invalid command line", "error", err, "usage", usageText)
		return exitUsage
	}

	cfg, err := config.Load(workDir, lookup)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return exitFailure
	}
	if cfg.RefreshSecretIsFallback {
		logger.Warn("JWT_REFRESH_SECRET is not set; signing refresh tokens with the built-in fallback secret of earlier releases")
	}

	web, source, webDir, err := resolveWeb(opts.webDir, cfg.WebDir)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return exitFailure
	}
	if source == webNone {
		logger.Warn("no web app is available: the executable contains no web bundle and no web directory was given; serving the API only")
	}

	db, err := openDatabase(ctx, cfg.DatabaseURL, homeDirFrom(lookup))
	if err != nil {
		logger.Error("cannot start", "error", err)
		return exitFailure
	}

	handler, err := newHandler(cfg, db, web, logger)
	if err != nil {
		logger.Error("cannot start", "error", err)
		return closeDatabase(logger, db, exitFailure)
	}

	listener, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		logger.Error("cannot start", "error", fmt.Errorf("listen on port %d: %w", cfg.Port, err))
		return closeDatabase(logger, db, exitFailure)
	}

	webAttrs := []any{"web", string(source)}
	if source == webDirectory {
		webAttrs = append(webAttrs, "web_dir", webDir)
	}
	logger.Info("server started", append([]any{"address", listener.Addr().String(), "database", db.Path()}, webAttrs...)...)

	return serve(ctx, logger, newHTTPServer(handler, logger), listener, db)
}

// parseArgs 解析命令行参数，只接受 --web-dir，拒绝未知参数与多余的位置参数。
func parseArgs(args []string) (options, error) {
	var opts options
	fs := flag.NewFlagSet("webtotp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.webDir, "web-dir", "", "directory to serve the web app from instead of the embedded bundle")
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

// openDatabase 解析数据库路径、打开数据库并完成 schema 准备，失败时关闭已打开的连接。
func openDatabase(ctx context.Context, databaseURL string, homeDir func() (string, error)) (*store.DB, error) {
	path, err := store.ResolveDatabasePath(databaseURL, homeDir)
	if err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, path, store.Options{})
	if err != nil {
		return nil, err
	}
	if err := db.Prepare(ctx, store.PrepareOptions{HashPassword: auth.HashPassword}); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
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
	return httpapi.New(httpapi.Deps{
		Store:       db,
		Tokens:      tokens,
		Box:         box,
		Catalog:     catalog,
		FrontendURL: cfg.FrontendURL,
		Logger:      logger,
		Web:         web,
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

// serve 在 listener 上提供服务，ctx 结束后停止接收新连接、限时等待进行中的请求并关闭数据库。
func serve(ctx context.Context, logger *slog.Logger, srv *http.Server, listener net.Listener, db *store.DB) int {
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

	logger.Info("shutting down", "timeout", shutdownTimeout.String())
	code := exitOK
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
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

// closeDatabase 关闭数据库，失败时记日志并返回失败状态，否则原样返回 code。
func closeDatabase(logger *slog.Logger, db *store.DB, code int) int {
	if err := db.Close(); err != nil {
		logger.Error("close database", "error", err)
		return exitFailure
	}
	return code
}
