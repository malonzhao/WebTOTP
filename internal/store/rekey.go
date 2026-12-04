package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrNotInitialized 表示数据库缺少 users 或 user_platforms 表，尚未完成首次初始化。
var ErrNotInitialized = errors.New("the database is not initialized")

// BindingSecret 是一个绑定的 id 与存储的密文。
type BindingSecret struct {
	ID              string
	EncryptedSecret string
}

// RewriteBindingSecrets 在一个事务里按 rowid 顺序读出全部绑定的密文交给 rewrite，再把其返回的等长新密文逐条写回并把 updatedAt 设为当前时间，rewrite 或写入出错时回滚而不改任何记录，返回写回的条数。
func (db *DB) RewriteBindingSecrets(ctx context.Context, rewrite func([]BindingSecret) ([]string, error)) (int, error) {
	var n int
	err := db.inTx(ctx, func(tx *sql.Tx) error {
		if err := requireTables(ctx, tx, "users", "user_platforms"); err != nil {
			return err
		}
		current, err := bindingSecrets(ctx, tx)
		if err != nil {
			return err
		}
		replaced, err := rewrite(current)
		if err != nil {
			return err
		}
		if len(replaced) != len(current) {
			return fmt.Errorf("rewrite returned %d secrets for %d bindings", len(replaced), len(current))
		}
		now := db.now().UnixMilli()
		for i, b := range current {
			res, err := tx.ExecContext(ctx, `UPDATE "user_platforms" SET "encryptedSecret" = ?, "updatedAt" = ? WHERE "id" = ?`, replaced[i], now, b.ID)
			if err := checkAffected(res, err, "update secret of binding %q", b.ID); err != nil {
				return err
			}
		}
		n = len(current)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("rewrite binding secrets in %q: %w", db.path, err)
	}
	return n, nil
}

// requireTables 在任何一张给定的表不存在时返回包装 ErrNotInitialized 的错误。
func requireTables(ctx context.Context, q rowQuerier, names ...string) error {
	for _, name := range names {
		var n int
		if err := q.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&n); err != nil {
			return fmt.Errorf("check %s table: %w", name, err)
		}
		if n == 0 {
			return fmt.Errorf("%w: table %s is missing", ErrNotInitialized, name)
		}
	}
	return nil
}

// bindingSecrets 按 rowid 顺序读出全部绑定的 id 与密文。
func bindingSecrets(ctx context.Context, tx *sql.Tx) ([]BindingSecret, error) {
	rows, err := tx.QueryContext(ctx, `SELECT "id", "encryptedSecret" FROM "user_platforms" ORDER BY rowid`)
	if err != nil {
		return nil, fmt.Errorf("read binding secrets: %w", err)
	}
	defer rows.Close()
	var out []BindingSecret
	for rows.Next() {
		var b BindingSecret
		if err := rows.Scan(&b.ID, &b.EncryptedSecret); err != nil {
			return nil, fmt.Errorf("read binding secrets: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read binding secrets: %w", err)
	}
	return out, nil
}
