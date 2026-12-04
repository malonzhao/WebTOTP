package main

import (
	"strings"
	"testing"

	"github.com/malonzhao/WebTOTP/internal/secretbox"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// testNewEncryptionKey 是测试用的 32 字节 NEW_ENCRYPTION_KEY。
const testNewEncryptionKey = "new-enc-key-9876543210zyxwvutsrq"

// mustBox 用 key 构造 secretbox.Box，失败时终止测试。
func mustBox(t *testing.T, key string) *secretbox.Box {
	t.Helper()
	box, err := secretbox.New([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	return box
}

// TestReencrypt 验证 reencrypt 逐条换用新密钥与新 nonce，且有任何一条无法用当前密钥解密时报出失败条数而不产生结果。
func TestReencrypt(t *testing.T) {
	current := mustBox(t, testEncryptionKey)
	next := mustBox(t, testNewEncryptionKey)
	plaintexts := []string{"JBSWY3DPEHPK3PXP", "", "JBSWY3DPEHPK3PXP"}
	bindings := make([]store.BindingSecret, len(plaintexts))
	for i, p := range plaintexts {
		c, err := current.Encrypt(p)
		if err != nil {
			t.Fatal(err)
		}
		bindings[i] = store.BindingSecret{ID: string(rune('a' + i)), EncryptedSecret: c}
	}

	out, err := reencrypt(bindings, current, next)
	if err != nil {
		t.Fatalf("reencrypt: %v", err)
	}
	if len(out) != len(bindings) {
		t.Fatalf("got %d results, want %d", len(out), len(bindings))
	}
	if out[0][:2*secretbox.NonceSize] == out[2][:2*secretbox.NonceSize] {
		t.Errorf("two re-encrypted values share a nonce")
	}
	for i, c := range out {
		if c == bindings[i].EncryptedSecret {
			t.Errorf("binding %d kept its ciphertext", i)
		}
		if got, err := next.Decrypt(c); err != nil || got != plaintexts[i] {
			t.Errorf("binding %d decrypts to %q, %v under the new key", i, got, err)
		}
		if _, err := current.Decrypt(c); err == nil {
			t.Errorf("binding %d still decrypts under the current key", i)
		}
	}

	bindings[1].EncryptedSecret = "not-a-ciphertext"
	bindings[2].EncryptedSecret = out[2]
	out, err = reencrypt(bindings, current, next)
	if err == nil || out != nil {
		t.Fatalf("reencrypt with undecryptable bindings = %v, %v; want an error", out, err)
	}
	if !strings.Contains(err.Error(), "2 of 3 bindings cannot be decrypted with ENCRYPTION_KEY") {
		t.Errorf("error %q does not name the failure count", err)
	}
}

// TestRotateKeyRejectsArguments 验证 rotate-key 之后的任何参数都以用法错误退出且不改动数据库。
func TestRotateKeyRejectsArguments(t *testing.T) {
	root := t.TempDir()
	env := baseEnv(t, root, freePort(t))
	env["NEW_ENCRYPTION_KEY"] = testNewEncryptionKey
	for _, args := range [][]string{{"rotate-key", "extra"}, {"rotate-key", "--web-dir", "x"}} {
		p := start(t, env, emptyWorkDir(t), args...)
		if code := p.waitExit(t); code != exitUsage {
			t.Fatalf("%v: exit status = %d, want %d\n%s", args, code, exitUsage, p.stderr.String())
		}
		out := p.stderr.String()
		if !strings.Contains(out, "invalid command line") || !strings.Contains(out, "rotate-key takes no arguments") {
			t.Errorf("%v: unexpected output\n%s", args, out)
		}
		assertNotContains(t, out, testEncryptionKey, testNewEncryptionKey)
	}
}

// TestHelpListsAllUsages 验证 --help 以状态 0 退出并列出服务器、rotate-key、healthcheck 与 --version 四种用法。
func TestHelpListsAllUsages(t *testing.T) {
	for _, arg := range []string{"--help", "-h"} {
		p := start(t, testEnv{}, emptyWorkDir(t), arg)
		if code := p.waitExit(t); code != exitOK {
			t.Fatalf("%s: exit status = %d, want 0\n%s", arg, code, p.stderr.String())
		}
		out := p.stderr.String()
		for _, want := range []string{"webtotp [--web-dir DIR]", "webtotp rotate-key", "NEW_ENCRYPTION_KEY", "webtotp healthcheck", "3 seconds", "webtotp --version"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: output does not contain %q\n%s", arg, want, out)
			}
		}
	}
}
