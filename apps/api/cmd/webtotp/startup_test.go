package main

import (
	"path/filepath"
	"testing"
)

// TestShortEncryptionKeyFailsBeforeListening 验证 31 字节的密钥让进程在监听前以非零状态退出并点名变量而不泄露其值。
func TestShortEncryptionKeyFailsBeforeListening(t *testing.T) {
	root := t.TempDir()
	port := freePort(t)
	env := baseEnv(t, root, port)
	shortKey := testEncryptionKey[:31]
	env["ENCRYPTION_KEY"] = shortKey
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{"ENCRYPTION_KEY"})
	assertNotContains(t, out, shortKey, testJWTSecret, testRefreshSecret)
}

// TestMissingJWTSecretFails 验证缺少 JWT_SECRET 时以非零状态退出并点名变量。
func TestMissingJWTSecretFails(t *testing.T) {
	port := freePort(t)
	env := baseEnv(t, t.TempDir(), port)
	delete(env, "JWT_SECRET")
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{"JWT_SECRET"})
	assertNotContains(t, out, testEncryptionKey, testRefreshSecret)
}

// TestInvalidJWTExpiresInFails 验证非法的 JWT_EXPIRES_IN 让进程以非零状态退出并点名变量。
func TestInvalidJWTExpiresInFails(t *testing.T) {
	port := freePort(t)
	env := baseEnv(t, t.TempDir(), port)
	env["JWT_EXPIRES_IN"] = "soon"
	out := expectStartupFailure(t, env, emptyWorkDir(t), port, []string{"JWT_EXPIRES_IN"})
	assertNotContains(t, out, testEncryptionKey, testJWTSecret, testRefreshSecret)
}

// TestWebDirWithoutIndexFails 验证 --web-dir 或 WEB_DIR 指向没有 index.html 的目录时以非零状态退出并点名该目录。
func TestWebDirWithoutIndexFails(t *testing.T) {
	t.Run("flag", func(t *testing.T) {
		root := t.TempDir()
		port := freePort(t)
		webDir := filepath.Join(root, "web-without-index")
		writeFile(t, webDir, "app.js", "console.log('x')")
		expectStartupFailure(t, baseEnv(t, root, port), emptyWorkDir(t), port, []string{webDir}, "--web-dir", webDir)
	})
	t.Run("environment", func(t *testing.T) {
		root := t.TempDir()
		port := freePort(t)
		webDir := filepath.Join(root, "env-web-without-index")
		writeFile(t, webDir, "app.js", "console.log('x')")
		env := baseEnv(t, root, port)
		env["WEB_DIR"] = webDir
		expectStartupFailure(t, env, emptyWorkDir(t), port, []string{webDir})
	})
}

// TestUnknownArgumentFails 验证未知参数与多余的位置参数让进程以非零状态退出。
func TestUnknownArgumentFails(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{args: []string{"--version"}, want: "version"},
		{args: []string{"serve"}, want: "serve"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			port := freePort(t)
			expectStartupFailure(t, baseEnv(t, t.TempDir(), port), emptyWorkDir(t), port, []string{"invalid command line", c.want}, c.args...)
		})
	}
}
