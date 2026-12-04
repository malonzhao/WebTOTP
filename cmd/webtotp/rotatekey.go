package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"github.com/malonzhao/WebTOTP/internal/config"
	"github.com/malonzhao/WebTOTP/internal/secretbox"
	"github.com/malonzhao/WebTOTP/internal/store"
)

// rotateKeyCommand 是轮换加密密钥的子命令名。
const rotateKeyCommand = "rotate-key"

// rotateKeyFailed 是轮换失败时错误日志的消息。
const rotateKeyFailed = "cannot rotate the encryption key"

// runRotateKey 执行 rotate-key 子命令，拒绝任何额外参数，返回进程退出状态。
func runRotateKey(ctx context.Context, args []string, lookup config.LookupFunc, workDir string, logger *slog.Logger) int {
	if len(args) > 0 {
		logger.Error("invalid command line", "error", fmt.Errorf("%s takes no arguments, got %q", rotateKeyCommand, args[0]), "usage", usageText)
		return exitUsage
	}
	path, n, err := rotateKey(ctx, lookup, workDir, logger)
	switch {
	case errors.Is(err, store.ErrDatabaseLocked):
		logger.Error(rotateKeyFailed, "error", err, "hint", "stop the WebTOTP server that uses this database first, then run rotate-key again")
		return exitFailure
	case err != nil && n > 0:
		logger.Error("encryption key rotated, but releasing the database failed", "reencrypted", n, "database", path, "error", err)
		return exitFailure
	case err != nil:
		logger.Error(rotateKeyFailed, "error", err)
		return exitFailure
	}
	logger.Info("encryption key rotated",
		"reencrypted", n,
		"database", path,
		"next", "set ENCRYPTION_KEY to the value of NEW_ENCRYPTION_KEY, remove NEW_ENCRYPTION_KEY, and start the server")
	return exitOK
}

// rotateKey 是 rotate-key 子命令的主体，在持有数据库锁时把全部绑定的密文从当前密钥改为新密钥，返回数据库路径与重新加密的条数。
func rotateKey(ctx context.Context, lookup config.LookupFunc, workDir string, logger *slog.Logger) (path string, n int, err error) {
	cfg, err := config.LoadKeyRotation(workDir, lookup)
	if err != nil {
		return "", 0, err
	}
	current, err := secretbox.New(cfg.CurrentKey)
	if err != nil {
		return "", 0, fmt.Errorf("ENCRYPTION_KEY: %w", err)
	}
	next, err := secretbox.New(cfg.NewKey)
	if err != nil {
		return "", 0, fmt.Errorf("NEW_ENCRYPTION_KEY: %w", err)
	}
	path, err = store.ResolveDatabasePath(cfg.DatabaseURL, homeDirFrom(lookup))
	if err != nil {
		return "", 0, err
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", 0, fmt.Errorf("open database %q: %w", path, store.ErrDatabaseNotFound)
	}
	if err := dropPrivileges(path, lookup, logger); err != nil {
		return "", 0, err
	}
	unlock, err := store.LockDatabase(path, logger)
	if err != nil {
		return "", 0, err
	}
	defer func() {
		err = errors.Join(err, unlock())
	}()
	db, err := store.OpenExisting(ctx, path, store.Options{Logger: logger})
	if err != nil {
		return "", 0, err
	}
	defer func() {
		err = errors.Join(err, db.Close())
	}()
	logger.Info("rotating the encryption key", "database", path)
	n, err = db.RewriteBindingSecrets(ctx, func(bindings []store.BindingSecret) ([]string, error) {
		return reencrypt(bindings, current, next)
	})
	if err != nil {
		return "", 0, err
	}
	return path, n, nil
}

// reencrypt 返回把全部密文从 current 换为 next 加密并经过回读校验的新密文，任何一条无法用 current 解密时报出失败条数且不产生结果。
func reencrypt(bindings []store.BindingSecret, current, next *secretbox.Box) ([]string, error) {
	plaintexts := make([]string, len(bindings))
	failed := 0
	for i, b := range bindings {
		plaintext, err := current.Decrypt(b.EncryptedSecret)
		if err != nil {
			failed++
			continue
		}
		plaintexts[i] = plaintext
	}
	if failed > 0 {
		return nil, fmt.Errorf("%d of %d bindings cannot be decrypted with ENCRYPTION_KEY; nothing was changed; check that ENCRYPTION_KEY is the key the server currently uses", failed, len(bindings))
	}
	out := make([]string, len(bindings))
	for i, b := range bindings {
		encrypted, err := next.Encrypt(plaintexts[i])
		if err != nil {
			return nil, fmt.Errorf("encrypt secret of binding %q: %w", b.ID, err)
		}
		decrypted, err := next.Decrypt(encrypted)
		if err != nil {
			return nil, fmt.Errorf("verify re-encrypted secret of binding %q: %w", b.ID, err)
		}
		if decrypted != plaintexts[i] {
			return nil, fmt.Errorf("verify re-encrypted secret of binding %q: decrypted value differs", b.ID)
		}
		out[i] = encrypted
	}
	return out, nil
}
