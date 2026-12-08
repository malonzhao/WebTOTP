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

// SeedPlatforms 是首次初始化时按顺序创建的默认平台。
var SeedPlatforms = []string{"GitHub", "Google", "Microsoft", "Facebook"}

// PrepareOptions 是 Prepare 的参数。
type PrepareOptions struct {
	HashPassword func(password string) (string, error)
	// AdminPassword 是首次初始化时管理员的密码，空串表示生成随机密码，已初始化的库忽略它。
	AdminPassword string
	// OnAdminPasswordGenerated 在首次初始化生成管理员密码且事务提交后被调用一次。
	OnAdminPasswordGenerated func(password string)
}

// prepareRun 是一次 Prepare 的参数与执行中产生的状态。
type prepareRun struct {
	opts              PrepareOptions
	generatedPassword string
}

// migration 是一个编号的 schema 步骤。
type migration struct {
	version int
	apply   func(ctx context.Context, db *DB, tx *sql.Tx, run *prepareRun) error
}

// rowQuerier 是可以执行单行查询的连接或事务。
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// migrations 是按版本号升序排列的全部 schema 步骤。
var migrations = []migration{
	{version: 1, apply: applyBaseline},
	{version: 2, apply: applyTokenVersion},
	{version: 3, apply: applySecondaryPassword},
}

// Prepare 在一个事务里建立 schema_migrations、接管或初始化基线 schema，并执行尚未记录的步骤，生成的管理员密码在提交后交给 OnAdminPasswordGenerated。
func (db *DB) Prepare(ctx context.Context, opts PrepareOptions) error {
	run := &prepareRun{opts: opts}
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
			if err := m.apply(ctx, db, tx, run); err != nil {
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
	if run.generatedPassword != "" && opts.OnAdminPasswordGenerated != nil {
		opts.OnAdminPasswordGenerated(run.generatedPassword)
	}
	return nil
}

// Initialized 报告数据库是否已有 users 表，即是否已完成首次初始化或来自早期版本。
func (db *DB) Initialized(ctx context.Context) (bool, error) {
	ok, err := hasUsersTable(ctx, db.sql)
	if err != nil {
		return false, fmt.Errorf("inspect database %q: %w", db.path, err)
	}
	return ok, nil
}

// hasUsersTable 查询 sqlite_master 中是否存在 users 表。
func hasUsersTable(ctx context.Context, q rowQuerier) (bool, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'users'`).Scan(&n); err != nil {
		return false, fmt.Errorf("check users table: %w", err)
	}
	return n > 0, nil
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

// applyBaseline 是版本 1：已有 users 表时只做接管，否则在建表前校验种子参数，再执行基线 DDL 并写入种子数据。
func applyBaseline(ctx context.Context, db *DB, tx *sql.Tx, run *prepareRun) error {
	exists, err := hasUsersTable(ctx, tx)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if run.opts.HashPassword == nil {
		return errors.New("seed: HashPassword is required")
	}
	if run.opts.AdminPassword != "" {
		if err := CheckAdminPassword(run.opts.AdminPassword); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, baselineSQL); err != nil {
		return fmt.Errorf("create baseline schema: %w", err)
	}
	return seed(ctx, db, tx, run)
}

// applyTokenVersion 是版本 2：为 users 增加 tokenVersion 列并清空所有存储的 refreshToken，不改 updatedAt。
func applyTokenVersion(ctx context.Context, _ *DB, tx *sql.Tx, _ *prepareRun) error {
	if _, err := tx.ExecContext(ctx, `ALTER TABLE "users" ADD COLUMN "tokenVersion" INTEGER NOT NULL DEFAULT 0`); err != nil {
		return fmt.Errorf("add users.tokenVersion: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE "users" SET "refreshToken" = NULL`); err != nil {
		return fmt.Errorf("clear users.refreshToken: %w", err)
	}
	return nil
}

// applySecondaryPassword 是版本 3：为 users 增加可空的 secondaryPassword 列，不改动任何已有数据。
func applySecondaryPassword(ctx context.Context, _ *DB, tx *sql.Tx, _ *prepareRun) error {
	if _, err := tx.ExecContext(ctx, `ALTER TABLE "users" ADD COLUMN "secondaryPassword" TEXT`); err != nil {
		return fmt.Errorf("add users.secondaryPassword: %w", err)
	}
	return nil
}

// seed 写入默认管理员与默认平台，未提供管理员密码时生成一个并记在 run 中。
func seed(ctx context.Context, db *DB, tx *sql.Tx, run *prepareRun) error {
	password := run.opts.AdminPassword
	generated := password == ""
	if generated {
		var err error
		if password, err = GenerateAdminPassword(); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
	}
	hash, err := run.opts.HashPassword(password)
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
	if generated {
		run.generatedPassword = password
	}
	return nil
}
