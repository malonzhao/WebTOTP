package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
)

// baselineSQL 是早期版本 init 迁移的原样 DDL。
//
//go:embed baseline.sql
var baselineSQL string

// SeedUsername 是首次初始化时创建的管理员用户名。
const SeedUsername = "admin"

// SeedPassword 是首次初始化时管理员的明文密码。
const SeedPassword = "admin123"

// SeedPlatforms 是首次初始化时按顺序创建的默认平台。
var SeedPlatforms = []string{"GitHub", "Google", "Microsoft", "Facebook"}

// PrepareOptions 是 Prepare 的参数。
type PrepareOptions struct {
	HashPassword func(password string) (string, error)
}

// migration 是一个编号的 schema 步骤。
type migration struct {
	version int
	apply   func(ctx context.Context, db *DB, tx *sql.Tx, opts PrepareOptions) error
}

// migrations 是按版本号升序排列的全部 schema 步骤。
var migrations = []migration{
	{version: 1, apply: applyBaseline},
}

// Prepare 在一个事务里建立 schema_migrations、接管或初始化基线 schema，并执行尚未记录的步骤。
func (db *DB) Prepare(ctx context.Context, opts PrepareOptions) error {
	err := db.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, appliedAt INTEGER NOT NULL)`); err != nil {
			return fmt.Errorf("create schema_migrations: %w", err)
		}
		applied, err := appliedVersions(ctx, tx)
		if err != nil {
			return err
		}
		for _, m := range migrations {
			if applied[m.version] {
				continue
			}
			if err := m.apply(ctx, db, tx, opts); err != nil {
				return fmt.Errorf("migration %d: %w", m.version, err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, appliedAt) VALUES (?, ?)`, m.version, db.now().UnixMilli()); err != nil {
				return fmt.Errorf("record migration %d: %w", m.version, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("prepare database %q: %w", db.path, err)
	}
	return nil
}

// appliedVersions 读取 schema_migrations 中已记录的版本。
func appliedVersions(ctx context.Context, tx *sql.Tx) (map[int]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()
	applied := map[int]bool{}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("read schema_migrations: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	return applied, nil
}

// applyBaseline 是版本 1：已有 users 表时只做接管，否则执行基线 DDL 并写入种子数据。
func applyBaseline(ctx context.Context, db *DB, tx *sql.Tx, opts PrepareOptions) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'users'`).Scan(&n); err != nil {
		return fmt.Errorf("check users table: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, baselineSQL); err != nil {
		return fmt.Errorf("create baseline schema: %w", err)
	}
	return seed(ctx, db, tx, opts)
}

// seed 写入默认管理员与默认平台。
func seed(ctx context.Context, db *DB, tx *sql.Tx, opts PrepareOptions) error {
	if opts.HashPassword == nil {
		return errors.New("seed: HashPassword is required")
	}
	hash, err := opts.HashPassword(SeedPassword)
	if err != nil {
		return fmt.Errorf("seed: hash password: %w", err)
	}
	now := db.now().UnixMilli()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO "users" ("id", "username", "password", "isActive", "refreshToken", "createdAt", "updatedAt") VALUES (?, ?, ?, 1, NULL, ?, ?)`,
		db.newID(), SeedUsername, hash, now, now); err != nil {
		return fmt.Errorf("seed: insert user %q: %w", SeedUsername, err)
	}
	for _, name := range SeedPlatforms {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO "platforms" ("id", "name", "createdAt", "updatedAt") VALUES (?, ?, ?, ?)`,
			db.newID(), name, now, now); err != nil {
			return fmt.Errorf("seed: insert platform %q: %w", name, err)
		}
	}
	return nil
}
