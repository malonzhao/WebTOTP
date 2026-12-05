package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// testEncryptionKey 是测试用的 32 字节 ENCRYPTION_KEY。
const testEncryptionKey = "enc-key-0123456789abcdefghijklmn"

// testJWTSecret 是测试用、不构成弱点的 JWT_SECRET。
const testJWTSecret = "jwt-access-secret-9f8e7d6c5b4a-0123456789"

// testRefreshSecret 是测试用、不构成弱点的 JWT_REFRESH_SECRET。
const testRefreshSecret = "jwt-refresh-secret-1a2b3c4d5e6f-0123456789"

// testAdminPassword 是测试用、满足长度要求的 ADMIN_PASSWORD。
const testAdminPassword = "cmd-test-admin-password-42"

// readyTimeout 是等待子进程开始监听的上限。
const readyTimeout = 20 * time.Second

// exitTimeout 是等待子进程退出的上限。
const exitTimeout = 15 * time.Second

// buildDir 是 TestMain 创建、存放被测可执行文件的临时目录。
var buildDir string

// buildOnce 保证可执行文件只构建一次。
var buildOnce sync.Once

// buildErr 是构建可执行文件的结果。
var buildErr error

// TestMain 为整个测试准备并清理存放可执行文件的临时目录。
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "webtotp-cmd-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create build directory:", err)
		os.Exit(1)
	}
	buildDir = dir
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, "remove build directory:", err)
	}
	os.Exit(code)
}

// binaryPath 构建当前包为可执行文件并返回其路径，构建失败时终止测试。
func binaryPath(t *testing.T) string {
	t.Helper()
	name := "webtotp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(buildDir, name)
	buildOnce.Do(func() {
		cmd := exec.Command("go", "build", "-o", bin, ".")
		out, err := cmd.CombinedOutput()
		if err != nil {
			buildErr = fmt.Errorf("go build: %w\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return bin
}

// syncBuffer 是可被子进程写入、被测试并发读取的缓冲区。
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write 追加写入的数据。
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String 返回目前写入的全部内容。
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// process 是一次运行中的被测子进程。
type process struct {
	cmd    *exec.Cmd
	stderr *syncBuffer
	done   chan struct{}
	err    error
}

// testEnv 是传给子进程的完整环境变量集合。
type testEnv map[string]string

// list 把环境变量集合转为 exec.Cmd 需要的有序列表。
func (e testEnv) list() []string {
	out := make([]string, 0, len(e))
	for k, v := range e {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

// baseEnv 返回在 root 下放置 HOME、临时目录与数据库、并给全必需变量的环境。
func baseEnv(t *testing.T, root string, port int) testEnv {
	t.Helper()
	home := filepath.Join(root, "home")
	tmp := filepath.Join(root, "tmp")
	for _, dir := range []string{home, tmp} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return testEnv{
		"HOME":               home,
		"TMPDIR":             tmp,
		"PORT":               strconv.Itoa(port),
		"DATABASE_URL":       "file:" + filepath.Join(root, "data", "data.db"),
		"ENCRYPTION_KEY":     testEncryptionKey,
		"JWT_SECRET":         testJWTSecret,
		"JWT_REFRESH_SECRET": testRefreshSecret,
		"ADMIN_PASSWORD":     testAdminPassword,
	}
}

// emptyWorkDir 返回一个空的临时工作目录，避免子进程读到其他 .env。
func emptyWorkDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// testPortBase 与 testPortSpan 限定 freePort 挑选的端口区间，它低于 Linux、macOS 与 Windows 的临时端口范围，出站连接不会占用其中的端口。
const (
	testPortBase = 20000
	testPortSpan = 12000
)

// nextTestPort 是 freePort 下一次尝试的端口相对 testPortBase 的偏移，从随机位置开始以免并发运行的测试进程互相撞车。
var nextTestPort atomic.Int64

// init 为 nextTestPort 设置随机起点。
func init() {
	nextTestPort.Store(rand.Int64N(testPortSpan))
}

// freePort 在临时端口范围之外按序挑选一个能在通配地址上监听的端口并返回其端口号。
func freePort(t *testing.T) int {
	t.Helper()
	for range testPortSpan {
		port := testPortBase + int(nextTestPort.Add(1)%testPortSpan)
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
		if err != nil {
			continue
		}
		if err := ln.Close(); err != nil {
			t.Fatal(err)
		}
		return port
	}
	t.Fatalf("no free port in [%d, %d)", testPortBase, testPortBase+testPortSpan)
	return 0
}

// start 以给定环境、工作目录与参数启动被测可执行文件，测试结束时确保其已退出。
func start(t *testing.T, env testEnv, workDir string, args ...string) *process {
	t.Helper()
	return startBinary(t, binaryPath(t), env, workDir, args...)
}

// startBinary 以给定环境、工作目录与参数启动 bin 处的可执行文件，测试结束时确保其已退出。
func startBinary(t *testing.T, bin string, env testEnv, workDir string, args ...string) *process {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env.list()
	cmd.Dir = workDir
	p := &process{cmd: cmd, stderr: &syncBuffer{}, done: make(chan struct{})}
	cmd.Stdout = p.stderr
	cmd.Stderr = p.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	t.Cleanup(func() {
		select {
		case <-p.done:
		default:
			_ = cmd.Process.Kill()
			<-p.done
		}
		if t.Failed() {
			t.Logf("webtotp output:\n%s", p.stderr.String())
		}
	})
	return p
}

// exited 判断子进程是否已经退出。
func (p *process) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// waitReady 等到子进程记录开始监听且端口能应答 HTTP，超时或提前退出时终止测试。
func (p *process) waitReady(t *testing.T, port int) {
	t.Helper()
	deadline := time.After(readyTimeout)
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	client := &http.Client{Timeout: time.Second}
	for {
		if strings.Contains(p.stderr.String(), "server started") {
			resp, err := client.Get(baseURL(port) + "/api/ready-probe")
			if err == nil {
				resp.Body.Close()
				return
			}
		}
		select {
		case <-p.done:
			t.Fatalf("webtotp exited before becoming ready: %v\n%s", p.err, p.stderr.String())
		case <-deadline:
			t.Fatalf("webtotp did not become ready within %s\n%s", readyTimeout, p.stderr.String())
		case <-tick.C:
		}
	}
}

// waitExit 等待子进程退出并返回其退出状态，超时时终止测试。
func (p *process) waitExit(t *testing.T) int {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(exitTimeout):
		t.Fatalf("webtotp did not exit within %s\n%s", exitTimeout, p.stderr.String())
	}
	return p.cmd.ProcessState.ExitCode()
}

// expectStartupFailure 运行一次预期在监听前失败的启动，断言非零退出、端口未被监听且输出包含 want 中的每一项。
func expectStartupFailure(t *testing.T, env testEnv, workDir string, port int, want []string, args ...string) string {
	t.Helper()
	p := start(t, env, workDir, args...)
	code := p.waitExit(t)
	out := p.stderr.String()
	if code == 0 {
		t.Fatalf("exit status = 0, want non-zero\n%s", out)
	}
	if strings.Contains(out, "server started") {
		t.Fatalf("server reported listening before failing\n%s", out)
	}
	for _, s := range want {
		if !strings.Contains(out, s) {
			t.Errorf("output does not contain %q\n%s", s, out)
		}
	}
	if port > 0 {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Errorf("port %d accepts connections after a failed startup", port)
		}
	}
	return out
}

// assertNotContains 断言 out 中不出现任何一个给定的敏感值。
func assertNotContains(t *testing.T, out string, values ...string) {
	t.Helper()
	for _, v := range values {
		if v != "" && strings.Contains(out, v) {
			t.Errorf("output contains sensitive value %q\n%s", v, out)
		}
	}
}

// baseURL 返回本机指定端口的 HTTP 根地址。
func baseURL(port int) string {
	return "http://127.0.0.1:" + strconv.Itoa(port)
}

// tokenPair 是登录接口返回的令牌对。
type tokenPair struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// postLogin 用给定账号请求登录并返回状态码与响应体。
func postLogin(t *testing.T, base, username, password string) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(base+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, raw
}

// login 用给定账号登录并返回令牌对，状态码不是 200 时终止测试。
func login(t *testing.T, base, username, password string) tokenPair {
	t.Helper()
	status, raw := postLogin(t, base, username, password)
	if status != http.StatusOK {
		t.Fatalf("login status = %d, body %s", status, raw)
	}
	var tokens tokenPair
	if err := json.Unmarshal(raw, &tokens); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("login response lacks tokens: %s", raw)
	}
	return tokens
}

// platformNames 用访问令牌列出全部平台并返回其名称。
func platformNames(t *testing.T, base, accessToken string) []string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+"/api/platforms", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list platforms status = %d, body %s", resp.StatusCode, raw)
	}
	var view struct {
		Platforms []struct {
			Name string `json:"name"`
		} `json:"platforms"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatalf("decode platforms: %v", err)
	}
	names := make([]string, 0, len(view.Platforms))
	for _, p := range view.Platforms {
		names = append(names, p.Name)
	}
	return names
}

// get 发送 GET 请求并返回状态码、响应头与响应体。
func get(t *testing.T, url string) (int, http.Header, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, string(raw)
}

// writeFile 在 dir 下写入文件，必要时创建目录。
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
