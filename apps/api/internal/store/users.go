package store

import (
	"context"
	"database/sql"
)

// userColumns 是读取 User 时的列清单。
const userColumns = `"id", "username", "password", "isActive", "refreshToken", "createdAt", "updatedAt"`

// scanUser 按 userColumns 的顺序读取一个 User。
func scanUser(row rowScanner) (User, error) {
	var (
		u            User
		active       int64
		refreshToken sql.NullString
		created      Timestamp
		updated      Timestamp
	)
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &active, &refreshToken, &created, &updated); err != nil {
		return User{}, err
	}
	u.IsActive = active != 0
	if refreshToken.Valid {
		u.RefreshToken = &refreshToken.String
	}
	u.CreatedAt = created.Time
	u.UpdatedAt = updated.Time
	return u, nil
}

// UserByID 按 id 查询用户，不存在时返回 ErrNotFound。
func (db *DB) UserByID(ctx context.Context, id string) (User, error) {
	u, err := scanUser(db.sql.QueryRowContext(ctx, `SELECT `+userColumns+` FROM "users" WHERE "id" = ?`, id))
	if err != nil {
		return User{}, wrapRowError(err, "find user by id %q", id)
	}
	return u, nil
}

// UserByUsername 按用户名查询用户，不存在时返回 ErrNotFound。
func (db *DB) UserByUsername(ctx context.Context, username string) (User, error) {
	u, err := scanUser(db.sql.QueryRowContext(ctx, `SELECT `+userColumns+` FROM "users" WHERE "username" = ?`, username))
	if err != nil {
		return User{}, wrapRowError(err, "find user by username")
	}
	return u, nil
}

// SetRefreshToken 设置或以 nil 清空用户的 refreshToken，并更新 updatedAt。
func (db *DB) SetRefreshToken(ctx context.Context, id string, token *string) error {
	res, err := db.sql.ExecContext(ctx, `UPDATE "users" SET "refreshToken" = ?, "updatedAt" = ? WHERE "id" = ?`, token, db.now().UnixMilli(), id)
	return checkAffected(res, err, "set refresh token of user %q", id)
}

// ReplaceRefreshToken 仅当用户当前的 refreshToken 等于 current 时把它换成 next 并更新 updatedAt，返回是否发生了替换。
func (db *DB) ReplaceRefreshToken(ctx context.Context, id, current, next string) (bool, error) {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "refreshToken" = ?, "updatedAt" = ? WHERE "id" = ? AND "refreshToken" = ?`,
		next, db.now().UnixMilli(), id, current)
	if err != nil {
		return false, wrapRowError(err, "replace refresh token of user %q", id)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, wrapRowError(err, "replace refresh token of user %q", id)
	}
	return n > 0, nil
}

// UpdatePassword 更新用户的密码哈希与 updatedAt。
func (db *DB) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	res, err := db.sql.ExecContext(ctx, `UPDATE "users" SET "password" = ?, "updatedAt" = ? WHERE "id" = ?`, passwordHash, db.now().UnixMilli(), id)
	return checkAffected(res, err, "update password of user %q", id)
}

// UpdateUsername 更新用户名与 updatedAt 并返回更新后的用户，重名时返回 ErrConflict。
func (db *DB) UpdateUsername(ctx context.Context, id, username string) (User, error) {
	u, err := scanUser(db.sql.QueryRowContext(ctx,
		`UPDATE "users" SET "username" = ?, "updatedAt" = ? WHERE "id" = ? RETURNING `+userColumns,
		username, db.now().UnixMilli(), id))
	if err != nil {
		return User{}, wrapRowError(err, "update username of user %q", id)
	}
	return u, nil
}
