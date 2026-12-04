package store

import (
	"context"
	"database/sql"
	"fmt"
)

// platformColumns 是读取 Platform 时的列清单。
const platformColumns = `"id", "name", "createdAt", "updatedAt"`

// scanPlatform 按 platformColumns 的顺序读取一个 Platform。
func scanPlatform(row rowScanner) (Platform, error) {
	var (
		p       Platform
		created Timestamp
		updated Timestamp
	)
	if err := row.Scan(&p.ID, &p.Name, &created, &updated); err != nil {
		return Platform{}, err
	}
	p.CreatedAt = created.Time
	p.UpdatedAt = updated.Time
	return p, nil
}

// ListPlatforms 按创建时间从新到旧（并列时按插入顺序）返回一页平台及平台总数。
func (db *DB) ListPlatforms(ctx context.Context, limit, offset int) ([]Platform, int, error) {
	var (
		platforms = []Platform{}
		total     int
	)
	err := db.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`SELECT `+platformColumns+` FROM "platforms" AS p`+orderByInstant("p", "ASC")+` LIMIT ? OFFSET ?`,
			limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPlatform(rows)
			if err != nil {
				return err
			}
			platforms = append(platforms, p)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT count(*) FROM "platforms"`).Scan(&total)
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list platforms: %w", err)
	}
	return platforms, total, nil
}

// PlatformByID 按 id 查询平台，不存在时返回 ErrNotFound。
func (db *DB) PlatformByID(ctx context.Context, id string) (Platform, error) {
	p, err := scanPlatform(db.sql.QueryRowContext(ctx, `SELECT `+platformColumns+` FROM "platforms" WHERE "id" = ?`, id))
	if err != nil {
		return Platform{}, wrapRowError(err, "find platform by id")
	}
	return p, nil
}

// PlatformByName 按名称精确查询平台，不存在时返回 ErrNotFound。
func (db *DB) PlatformByName(ctx context.Context, name string) (Platform, error) {
	p, err := scanPlatform(db.sql.QueryRowContext(ctx, `SELECT `+platformColumns+` FROM "platforms" WHERE "name" = ?`, name))
	if err != nil {
		return Platform{}, wrapRowError(err, "find platform by name")
	}
	return p, nil
}

// CreatePlatform 创建平台并返回它，重名时返回 ErrConflict。
func (db *DB) CreatePlatform(ctx context.Context, name string) (Platform, error) {
	now := db.now().UnixMilli()
	p, err := scanPlatform(db.sql.QueryRowContext(ctx,
		`INSERT INTO "platforms" ("id", "name", "createdAt", "updatedAt") VALUES (?, ?, ?, ?) RETURNING `+platformColumns,
		db.newID(), name, now, now))
	if err != nil {
		return Platform{}, wrapRowError(err, "create platform")
	}
	return p, nil
}

// RenamePlatform 修改平台名称与 updatedAt 并返回更新后的平台，重名时返回 ErrConflict，不存在时返回 ErrNotFound。
func (db *DB) RenamePlatform(ctx context.Context, id, name string) (Platform, error) {
	p, err := scanPlatform(db.sql.QueryRowContext(ctx,
		`UPDATE "platforms" SET "name" = ?, "updatedAt" = ? WHERE "id" = ? RETURNING `+platformColumns,
		name, db.now().UnixMilli(), id))
	if err != nil {
		return Platform{}, wrapRowError(err, "rename platform")
	}
	return p, nil
}

// DeletePlatform 在同一事务中确认没有任何用户的绑定引用该平台后删除它，仍被引用时返回 ErrInUse，不存在时返回 ErrNotFound。
func (db *DB) DeletePlatform(ctx context.Context, id string) error {
	return db.inTx(ctx, func(tx *sql.Tx) error {
		var inUse bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM "user_platforms" WHERE "platformId" = ?)`, id).Scan(&inUse); err != nil {
			return wrapRowError(err, "check bindings of platform")
		}
		if inUse {
			return fmt.Errorf("delete platform: %w", ErrInUse)
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM "platforms" WHERE "id" = ?`, id)
		return checkAffected(res, err, "delete platform")
	})
}
