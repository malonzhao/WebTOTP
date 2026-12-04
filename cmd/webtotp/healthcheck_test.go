package main

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// healthcheckResult 是一次 healthcheck 运行的退出状态、输出与耗时。
type healthcheckResult struct {
	code    int
	out     string
	elapsed time.Duration
}

// runHealthcheckCommand 以给定环境与工作目录运行 healthcheck 并等待其退出。
func runHealthcheckCommand(t *testing.T, env testEnv, workDir string, args ...string) healthcheckResult {
	t.Helper()
	begin := time.Now()
	p := start(t, env, workDir, append([]string{healthcheckCommand}, args...)...)
	code := p.waitExit(t)
	return healthcheckResult{code: code, out: p.stderr.String(), elapsed: time.Since(begin)}
}

// assertHealthcheckFails 断言 healthcheck 以非零状态退出并记录一条点名原因的错误。
func assertHealthcheckFails(t *testing.T, r healthcheckResult, wantInOutput ...string) {
	t.Helper()
	if r.code == exitOK {
		t.Fatalf("exit status = 0, want non-zero\n%s", r.out)
	}
	for _, want := range append([]string{"level=ERROR", "health check failed"}, wantInOutput...) {
		if !strings.Contains(r.out, want) {
			t.Errorf("output does not contain %q\n%s", want, r.out)
		}
	}
}

// listenerPort 返回 listener 所监听的 TCP 端口。
func listenerPort(t *testing.T, ln net.Listener) int {
	t.Helper()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address %v is not TCP", ln.Addr())
	}
	return addr.Port
}

// TestHealthcheckRunningServer 验证对运行中的服务器探测成功且不输出任何内容，PORT 可来自进程环境或工作目录的 .env，且不需要任何密钥变量。
func TestHealthcheckRunningServer(t *testing.T) {
	port := freePort(t)
	server := start(t, baseEnv(t, t.TempDir(), port), emptyWorkDir(t))
	server.waitReady(t, port)

	t.Run("process environment", func(t *testing.T) {
		r := runHealthcheckCommand(t, testEnv{"PORT": strconv.Itoa(port)}, emptyWorkDir(t))
		if r.code != exitOK || r.out != "" {
			t.Fatalf("exit status = %d, output %q; want 0 and no output", r.code, r.out)
		}
	})
	t.Run("dotenv", func(t *testing.T) {
		workDir := emptyWorkDir(t)
		writeFile(t, workDir, ".env", "PORT="+strconv.Itoa(port)+"\n")
		r := runHealthcheckCommand(t, testEnv{}, workDir)
		if r.code != exitOK || r.out != "" {
			t.Fatalf("exit status = %d, output %q; want 0 and no output", r.code, r.out)
		}
	})
	t.Run("process environment wins over dotenv", func(t *testing.T) {
		workDir := emptyWorkDir(t)
		writeFile(t, workDir, ".env", "PORT="+strconv.Itoa(freePort(t))+"\n")
		r := runHealthcheckCommand(t, testEnv{"PORT": strconv.Itoa(port)}, workDir)
		if r.code != exitOK || r.out != "" {
			t.Fatalf("exit status = %d, output %q; want 0 and no output", r.code, r.out)
		}
	})
}

// TestHealthcheckNotListening 对应场景 “Server not listening”：端口无人监听时在 3 秒内以非零状态退出。
func TestHealthcheckNotListening(t *testing.T) {
	port := freePort(t)
	r := runHealthcheckCommand(t, testEnv{"PORT": strconv.Itoa(port)}, emptyWorkDir(t))
	assertHealthcheckFails(t, r, strconv.Itoa(port))
	if r.elapsed >= healthcheckTimeout {
		t.Errorf("healthcheck took %s, want less than %s", r.elapsed, healthcheckTimeout)
	}
}

// TestHealthcheckNonJSONResponse 验证端口上的服务以非 JSON 内容响应时探测失败并报出实际的 Content-Type。
func TestHealthcheckNonJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<p>not the WebTOTP API</p>"))
	}))
	t.Cleanup(srv.Close)
	port := listenerPort(t, srv.Listener)
	r := runHealthcheckCommand(t, testEnv{"PORT": strconv.Itoa(port)}, emptyWorkDir(t))
	assertHealthcheckFails(t, r, "text/html")
}

// TestHealthcheckUnresponsiveServer 验证端口接受连接却始终不响应时，探测在约 3 秒的超时后以非零状态退出。
func TestHealthcheckUnresponsiveServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var (
		mu    sync.Mutex
		conns []net.Conn
		wg    sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				if !errors.Is(err, net.ErrClosed) {
					t.Errorf("accept: %v", err)
				}
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
		wg.Wait()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})

	r := runHealthcheckCommand(t, testEnv{"PORT": strconv.Itoa(listenerPort(t, ln))}, emptyWorkDir(t))
	assertHealthcheckFails(t, r, "Client.Timeout")
	if r.elapsed < 2500*time.Millisecond || r.elapsed >= 4500*time.Millisecond {
		t.Errorf("healthcheck took %s, want about %s", r.elapsed, healthcheckTimeout)
	}
}

// TestHealthcheckInvalidPort 验证非法的 PORT 让探测以状态 1 退出并点名 PORT。
func TestHealthcheckInvalidPort(t *testing.T) {
	r := runHealthcheckCommand(t, testEnv{"PORT": "eighty"}, emptyWorkDir(t))
	assertHealthcheckFails(t, r, "PORT")
	if r.code != exitFailure {
		t.Errorf("exit status = %d, want %d", r.code, exitFailure)
	}
}

// TestHealthcheckRejectsArguments 验证 healthcheck 之后的任何参数都以用法错误退出。
func TestHealthcheckRejectsArguments(t *testing.T) {
	for _, args := range [][]string{{"extra"}, {"--web-dir", "x"}} {
		r := runHealthcheckCommand(t, testEnv{"PORT": strconv.Itoa(freePort(t))}, emptyWorkDir(t), args...)
		if r.code != exitUsage {
			t.Fatalf("%v: exit status = %d, want %d\n%s", args, r.code, exitUsage, r.out)
		}
		if !strings.Contains(r.out, "invalid command line") || !strings.Contains(r.out, "healthcheck takes no arguments") {
			t.Errorf("%v: unexpected output\n%s", args, r.out)
		}
	}
}
