//go:build unix

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/malonzhao/WebTOTP/internal/store"
)

// inProcessTimeout 是进程内生命周期测试等待任何一步的上限。
const inProcessTimeout = 30 * time.Second

// inFlightShutdownTimeout 是请求应在关闭期间完成的测试注入的关闭超时。
const inFlightShutdownTimeout = 20 * time.Second

// errListenerBroken 是 brokenListener 的 Accept 返回的永久错误。
var errListenerBroken = errors.New("listener broken by test")

// watchedListener 是测试持有的监听器，在被关闭时与服务器读完请求头后再次读取连接时各关闭一次对应的通道。
type watchedListener struct {
	net.Listener
	headerLen int64
	closeOnce sync.Once
	closed    chan struct{}
	bodyOnce  sync.Once
	bodyRead  chan struct{}
}

// newWatchedListener 在 127.0.0.1 的随机端口上监听，headerLen 是客户端请求头的字节数，测试结束时关闭监听器。
func newWatchedListener(t *testing.T, headerLen int) *watchedListener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &watchedListener{Listener: ln, headerLen: int64(headerLen), closed: make(chan struct{}), bodyRead: make(chan struct{})}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Errorf("close test listener: %v", err)
		}
	})
	return l
}

// Accept 接受连接并包装为会报告读取进度的 watchedConn。
func (l *watchedListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &watchedConn{Conn: conn, listener: l}, nil
}

// Close 关闭 closed 通道与底层监听器，重复调用时返回 nil。
func (l *watchedListener) Close() error {
	var err error
	l.closeOnce.Do(func() {
		close(l.closed)
		err = l.Listener.Close()
	})
	return err
}

// watchedConn 是服务器端连接，读完 headerLen 字节后的下一次读取会关闭监听器的 bodyRead 通道。
type watchedConn struct {
	net.Conn
	listener *watchedListener
	read     atomic.Int64
}

// Read 从底层连接读取，并在请求头已全部读入后的首次读取前发出信号。
func (c *watchedConn) Read(p []byte) (int, error) {
	if c.read.Load() >= c.listener.headerLen {
		c.listener.bodyOnce.Do(func() { close(c.listener.bodyRead) })
	}
	n, err := c.Conn.Read(p)
	c.read.Add(int64(n))
	return n, err
}

// brokenListener 是 Accept 总是返回永久错误的监听器。
type brokenListener struct {
	net.Listener
}

// Accept 返回 errListenerBroken。
func (brokenListener) Accept() (net.Conn, error) {
	return nil, errListenerBroken
}

// inProcessServer 是在测试进程内以 runWithHooks 运行的一次服务器。
type inProcessServer struct {
	dbPath string
	log    *syncBuffer
	cancel context.CancelFunc
	exited chan struct{}
	code   int
}

// startInProcess 在测试进程内以 listener 与关闭超时 timeout 启动服务器，测试结束时取消其 ctx 并等待 run 返回。
func startInProcess(t *testing.T, listener net.Listener, timeout time.Duration) *inProcessServer {
	t.Helper()
	root := t.TempDir()
	env := baseEnv(t, root, 0)
	delete(env, "PORT")
	lookup := func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
	workDir := emptyWorkDir(t)
	ctx, cancel := context.WithCancel(context.Background())
	s := &inProcessServer{dbPath: filepath.Join(root, "data", "data.db"), log: &syncBuffer{}, cancel: cancel, exited: make(chan struct{})}
	hooks := serverHooks{listener: listener, shutdownTimeout: timeout}
	go func() {
		s.code = runWithHooks(ctx, nil, lookup, workDir, s.log, s.log, hooks)
		close(s.exited)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-s.exited:
		case <-time.After(inProcessTimeout):
			t.Errorf("run did not return within %s", inProcessTimeout)
		}
		if t.Failed() {
			t.Logf("webtotp output:\n%s", s.log.String())
		}
	})
	return s
}

// await 等待 ch 关闭，run 先返回或超时时以 what 说明终止测试。
func (s *inProcessServer) await(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-s.exited:
		t.Fatalf("run returned %d before %s", s.code, what)
	case <-time.After(inProcessTimeout):
		t.Fatalf("%s did not happen within %s", what, inProcessTimeout)
	}
}

// wait 等待 run 返回并给出其退出状态，超时时终止测试。
func (s *inProcessServer) wait(t *testing.T) int {
	t.Helper()
	select {
	case <-s.exited:
		return s.code
	case <-time.After(inProcessTimeout):
		t.Fatalf("run did not return within %s", inProcessTimeout)
		return 0
	}
}

// loginRequest 返回种子账号登录请求的请求头与请求体，请求头以 Content-Length 声明请求体长度。
func loginRequest(t *testing.T) (header, body []byte) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"username": store.SeedUsername, "password": testAdminPassword})
	if err != nil {
		t.Fatal(err)
	}
	header = fmt.Appendf(nil, "POST /api/auth/login HTTP/1.1\r\nHost: 127.0.0.1\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n", len(body))
	return header, body
}

// dialAndSend 连接 listener 并写入 data，返回设有 inProcessTimeout 截止时间的连接，测试结束时关闭它。
func dialAndSend(t *testing.T, listener net.Listener, data []byte) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("close client connection: %v", err)
		}
	})
	if err := conn.SetDeadline(time.Now().Add(inProcessTimeout)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(data); err != nil {
		t.Fatal(err)
	}
	return conn
}

// assertDatabaseReopens 断言 run 返回后数据库是完整的单个文件、锁已释放，且能作为已初始化的数据库再次打开。
func assertDatabaseReopens(t *testing.T, path string) {
	t.Helper()
	assertSingleFileDatabase(t, path)
	unlock, err := store.LockDatabase(path, nil)
	if err != nil {
		t.Fatalf("lock database after run: %v", err)
	}
	defer func() {
		if err := unlock(); err != nil {
			t.Errorf("unlock database: %v", err)
		}
	}()
	ctx := context.Background()
	db, err := store.OpenExisting(ctx, path, store.Options{})
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close reopened database: %v", err)
		}
	}()
	initialized, err := db.Initialized(ctx)
	if err != nil {
		t.Fatalf("inspect reopened database: %v", err)
	}
	if !initialized {
		t.Fatal("reopened database is not initialized")
	}
}

// assertLogLine 断言 out 中有一行同时包含 level 与 parts 中的每一项。
func assertLogLine(t *testing.T, out, level string, parts ...string) {
	t.Helper()
	for line := range strings.Lines(out) {
		if !strings.Contains(line, "level="+level) {
			continue
		}
		matched := true
		for _, p := range parts {
			if !strings.Contains(line, p) {
				matched = false
				break
			}
		}
		if matched {
			return
		}
	}
	t.Fatalf("no level=%s log line contains %q\n%s", level, parts, out)
}

// TestShutdownWaitsForInFlightRequest 验证关闭开始后进行中的请求仍能完成，run 返回 0 且数据库可再次打开。
func TestShutdownWaitsForInFlightRequest(t *testing.T) {
	t.Parallel()
	header, body := loginRequest(t)
	listener := newWatchedListener(t, len(header))
	s := startInProcess(t, listener, inFlightShutdownTimeout)

	conn := dialAndSend(t, listener, header)
	s.await(t, listener.bodyRead, "the handler started reading the request body")
	s.cancel()
	s.await(t, listener.closed, "shutdown closed the listener")
	if _, err := conn.Write(body); err != nil {
		t.Fatalf("send request body during shutdown: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("read response during shutdown: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read response body during shutdown: %v", err)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "accessToken") {
		t.Fatalf("login during shutdown: status %d, body %s", resp.StatusCode, raw)
	}

	if code := s.wait(t); code != exitOK {
		t.Fatalf("exit status = %d, want %d", code, exitOK)
	}
	out := s.log.String()
	if strings.Contains(out, "level=ERROR") {
		t.Fatalf("log contains an error\n%s", out)
	}
	assertLogLine(t, out, "INFO", `msg="server stopped"`)
	assertDatabaseReopens(t, s.dbPath)
}

// TestShutdownTimeoutExitsWithFailure 验证进行中的请求超过关闭超时时 run 关闭其连接、记录错误并返回 1，数据库可再次打开。
func TestShutdownTimeoutExitsWithFailure(t *testing.T) {
	t.Parallel()
	header, _ := loginRequest(t)
	listener := newWatchedListener(t, len(header))
	s := startInProcess(t, listener, 100*time.Millisecond)

	conn := dialAndSend(t, listener, header)
	s.await(t, listener.bodyRead, "the handler started reading the request body")
	s.cancel()

	if code := s.wait(t); code != exitFailure {
		t.Fatalf("exit status = %d, want %d", code, exitFailure)
	}
	assertLogLine(t, s.log.String(), "ERROR", `msg="in-flight requests did not finish in time"`)
	if _, err := io.ReadAll(conn); err != nil {
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			t.Fatalf("server kept the in-flight connection open after the shutdown timeout: %v", err)
		}
	}
	assertDatabaseReopens(t, s.dbPath)
}

// TestUnexpectedServerStopExitsWithFailure 验证服务在 ctx 结束前意外停止时 run 记录错误并返回 1，数据库可再次打开。
func TestUnexpectedServerStopExitsWithFailure(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("close test listener: %v", err)
		}
	})
	s := startInProcess(t, brokenListener{Listener: ln}, shutdownTimeout)

	if code := s.wait(t); code != exitFailure {
		t.Fatalf("exit status = %d, want %d", code, exitFailure)
	}
	assertLogLine(t, s.log.String(), "ERROR", `msg="server stopped unexpectedly"`, errListenerBroken.Error())
	assertDatabaseReopens(t, s.dbPath)
}
