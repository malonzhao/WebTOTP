package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
)

// refreshTokenHashPrefix 是存储的 refreshToken 哈希值的前缀。
const refreshTokenHashPrefix = "sha256:"

// userColumns 是读取 User 时的列清单。
const userColumns = `"id", "username", "password", "isActive", "refreshToken", "tokenVersion", "secondaryPassword", "createdAt", "updatedAt"`

// HashRefreshToken 返回刷新令牌在 users.refreshToken 中的存储形式，即 sha256: 加上令牌 SHA-256 的小写十六进制。
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return refreshTokenHashPrefix + hex.EncodeToString(sum[:])
}

// scanUser 按 userColumns 的顺序读取一个 User。
func scanUser(row rowScanner) (User, error) {
	var (
		u                 User
		active            int64
		refreshToken      sql.NullString
		secondaryPassword sql.NullString
		created           Timestamp
		updated           Timestamp
	)
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &active, &refreshToken, &u.TokenVersion, &secondaryPassword, &created, &updated); err != nil {
		return User{}, err
	}
	u.IsActive = active != 0
	if refreshToken.Valid {
		u.RefreshToken = &refreshToken.String
	}
	u.SecondaryPasswordHash = secondaryPassword.String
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

// SetRefreshTokenIfVersion 仅当用户的 tokenVersion 等于 version 时把 refreshToken 设为 token 的哈希并更新 updatedAt，返回是否命中。
func (db *DB) SetRefreshTokenIfVersion(ctx context.Context, id string, version int64, token string) (bool, error) {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "refreshToken" = ?, "updatedAt" = ? WHERE "id" = ? AND "tokenVersion" = ?`,
		HashRefreshToken(token), db.now().UnixMilli(), id, version)
	return affectedAny(res, err, "set refresh token of user %q", id)
}

// ReplaceRefreshToken 仅当用户存储的 refreshToken 等于 current 的哈希且 tokenVersion 等于 version 时把它换成 next 的哈希并更新 updatedAt，返回是否发生了替换。
func (db *DB) ReplaceRefreshToken(ctx context.Context, id string, version int64, current, next string) (bool, error) {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "refreshToken" = ?, "updatedAt" = ? WHERE "id" = ? AND "refreshToken" = ? AND "tokenVersion" = ?`,
		HashRefreshToken(next), db.now().UnixMilli(), id, HashRefreshToken(current), version)
	return affectedAny(res, err, "replace refresh token of user %q", id)
}

// RevokeRefreshToken 仅当用户存储的 refreshToken 等于 token 的哈希时清空它、令 tokenVersion 加一并更新 updatedAt，返回是否命中。
func (db *DB) RevokeRefreshToken(ctx context.Context, id, token string) (bool, error) {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "refreshToken" = NULL, "tokenVersion" = "tokenVersion" + 1, "updatedAt" = ? WHERE "id" = ? AND "refreshToken" = ?`,
		db.now().UnixMilli(), id, HashRefreshToken(token))
	return affectedAny(res, err, "revoke refresh token of user %q", id)
}

// ChangePassword 仅当用户的 tokenVersion 等于 expectedVersion 时写入新密码哈希与 refreshToken 的哈希、令 tokenVersion 加一并更新 updatedAt，返回是否命中。
func (db *DB) ChangePassword(ctx context.Context, id string, expectedVersion int64, passwordHash, refreshToken string) (bool, error) {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "password" = ?, "refreshToken" = ?, "tokenVersion" = "tokenVersion" + 1, "updatedAt" = ? WHERE "id" = ? AND "tokenVersion" = ?`,
		passwordHash, HashRefreshToken(refreshToken), db.now().UnixMilli(), id, expectedVersion)
	return affectedAny(res, err, "change password of user %q", id)
}

// ReplacePasswordHash 仅当用户存储的密码哈希仍等于 current 时把它换成 next 并更新 updatedAt，不改变 tokenVersion，返回是否发生了替换。
func (db *DB) ReplacePasswordHash(ctx context.Context, id, current, next string) (bool, error) {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "password" = ?, "updatedAt" = ? WHERE "id" = ? AND "password" = ?`,
		next, db.now().UnixMilli(), id, current)
	return affectedAny(res, err, "replace password hash of user %q", id)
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

// SetSecondaryPassword 把用户的 secondaryPassword 设为调用方给出的哈希并更新 updatedAt，用户不存在时返回 ErrNotFound。
func (db *DB) SetSecondaryPassword(ctx context.Context, id, hash string) error {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "secondaryPassword" = ?, "updatedAt" = ? WHERE "id" = ?`,
		hash, db.now().UnixMilli(), id)
	return checkAffected(res, err, "set secondary password of user %q", id)
}

// ClearSecondaryPassword 把用户的 secondaryPassword 置为 NULL 并更新 updatedAt，用户不存在时返回 ErrNotFound。
func (db *DB) ClearSecondaryPassword(ctx context.Context, id string) error {
	res, err := db.sql.ExecContext(ctx,
		`UPDATE "users" SET "secondaryPassword" = NULL, "updatedAt" = ? WHERE "id" = ?`,
		db.now().UnixMilli(), id)
	return checkAffected(res, err, "clear secondary password of user %q", id)
}
