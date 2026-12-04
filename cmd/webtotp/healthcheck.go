package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/malonzhao/WebTOTP/internal/config"
)

// healthcheckCommand 是探测本机服务器是否在提供 API 的子命令名。
const healthcheckCommand = "healthcheck"

// healthcheckTimeout 是健康探测等待服务器响应的上限。
const healthcheckTimeout = 3 * time.Second

// runHealthcheck 执行 healthcheck 子命令，拒绝任何额外参数，服务器在 healthcheckTimeout 内以 JSON 响应 API 请求时返回 0。
func runHealthcheck(ctx context.Context, args []string, lookup config.LookupFunc, workDir string, logger *slog.Logger) int {
	if len(args) > 0 {
		logger.Error("invalid command line", "error", fmt.Errorf("%s takes no arguments, got %q", healthcheckCommand, args[0]), "usage", usageText)
		return exitUsage
	}
	port, err := config.LoadPort(workDir, lookup)
	if err != nil {
		logger.Error("health check failed", "error", err)
		return exitFailure
	}
	if err := probeAPI(ctx, port); err != nil {
		logger.Error("health check failed", "error", err)
		return exitFailure
	}
	return exitOK
}

// probeAPI 向本机 port 上的 /api/ 发送 GET 请求，收到 Content-Type 为 application/json 的任意状态码响应时返回 nil。
func probeAPI(ctx context.Context, port int) error {
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/api/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request for %s: %w", url, err)
	}
	client := &http.Client{Timeout: healthcheckTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	contentType := resp.Header.Get("Content-Type")
	closeErr := resp.Body.Close()
	mediaType, _, parseErr := mime.ParseMediaType(contentType)
	var errs []error
	if parseErr != nil || mediaType != "application/json" {
		errs = append(errs, fmt.Errorf("GET %s: got status %d with Content-Type %q, want an application/json response from the WebTOTP API", url, resp.StatusCode, contentType))
	}
	if closeErr != nil {
		errs = append(errs, fmt.Errorf("GET %s: close response body: %w", url, closeErr))
	}
	return errors.Join(errs...)
}
