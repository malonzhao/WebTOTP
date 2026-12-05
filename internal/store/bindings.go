package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// bindingSelect 是读取带平台的 Binding 时的 SELECT 与 FROM 子句。
const bindingSelect = `SELECT b."id", b."userId", b."platformId", b."accountName", b."encryptedSecret", b."createdAt", b."updatedAt",
	p."id", p."name", p."createdAt", p."updatedAt"
FROM "user_platforms" AS b JOIN "platforms" AS p ON p."id" = b."platformId"`

// bindingSearchFilter 是按账号名或平台名做字面子串匹配的条件，ASCII 字母不区分大小写。
const bindingSearchFilter = ` AND (b."accountName" LIKE ? ESCAPE '\' OR p."name" LIKE ? ESCAPE '\')`

// likeEscaper 用反斜杠转义 LIKE 模式中的 \、% 与 _。
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// scanBinding 按 bindingSelect 的列顺序读取一个 Binding。
func scanBinding(row rowScanner) (Binding, error) {
	var (
		b                                    Binding
		created, updated, pCreated, pUpdated Timestamp
	)
	if err := row.Scan(&b.ID, &b.UserID, &b.PlatformID, &b.AccountName, &b.EncryptedSecret, &created, &updated,
		&b.Platform.ID, &b.Platform.Name, &pCreated, &pUpdated); err != nil {
		return Binding{}, err
	}
	b.CreatedAt = created.Time
	b.UpdatedAt = updated.Time
	b.Platform.CreatedAt = pCreated.Time
	b.Platform.UpdatedAt = pUpdated.Time
	return b, nil
}

// ListBindings 返回某用户按创建时间从新到旧（并列时后插入者在前）的一页绑定及过滤后的总数，search 非空时只保留账号名或平台名包含它的绑定。
func (db *DB) ListBindings(ctx context.Context, userID, search string, limit, offset int) ([]Binding, int, error) {
	where := ` WHERE b."userId" = ?`
	args := []any{userID}
	if search != "" {
		pattern := "%" + likeEscaper.Replace(search) + "%"
		where += bindingSearchFilter
		args = append(args, pattern, pattern)
	}
	var (
		bindings = []Binding{}
		total    int
	)
	err := db.inTx(ctx, func(tx *sql.Tx) error {
		pageArgs := append(append([]any{}, args...), limit, offset)
		rows, err := tx.QueryContext(ctx,
			bindingSelect+where+orderByInstant("b", "DESC")+` LIMIT ? OFFSET ?`,
			pageArgs...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			b, err := scanBinding(rows)
			if err != nil {
				return err
			}
			bindings = append(bindings, b)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx,
			`SELECT count(*) FROM "user_platforms" AS b JOIN "platforms" AS p ON p."id" = b."platformId"`+where,
			args...).Scan(&total)
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list bindings of user %q: %w", userID, err)
	}
	return bindings, total, nil
}

// BindingByID 按 id 查询带平台的绑定，不存在时返回 ErrNotFound。
func (db *DB) BindingByID(ctx context.Context, id string) (Binding, error) {
	b, err := scanBinding(db.sql.QueryRowContext(ctx, bindingSelect+` WHERE b."id" = ?`, id))
	if err != nil {
		return Binding{}, wrapRowError(err, "find binding by id")
	}
	return b, nil
}

// BindingsByIDs 用一条查询读取 ids 中属于该用户的带平台绑定并按 id 索引，不存在或属于他人的 id 不出现在结果中。
func (db *DB) BindingsByIDs(ctx context.Context, userID string, ids []string) (map[string]Binding, error) {
	found := make(map[string]Binding, len(ids))
	if len(ids) == 0 {
		return found, nil
	}
	args := make([]any, 0, len(ids)+1)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, userID)
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")
	rows, err := db.sql.QueryContext(ctx,
		bindingSelect+` WHERE b."id" IN (`+placeholders+`) AND b."userId" = ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("find bindings of user %q by ids: %w", userID, err)
	}
	defer rows.Close()
	for rows.Next() {
		b, err := scanBinding(rows)
		if err != nil {
			return nil, fmt.Errorf("find bindings of user %q by ids: %w", userID, err)
		}
		found[b.ID] = b
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("find bindings of user %q by ids: %w", userID, err)
	}
	return found, nil
}

// BindingByAccount 按用户、平台与账号名查询带平台的绑定，不存在时返回 ErrNotFound。
func (db *DB) BindingByAccount(ctx context.Context, userID, platformID, accountName string) (Binding, error) {
	b, err := scanBinding(db.sql.QueryRowContext(ctx,
		bindingSelect+` WHERE b."userId" = ? AND b."platformId" = ? AND b."accountName" = ?`,
		userID, platformID, accountName))
	if err != nil {
		return Binding{}, wrapRowError(err, "find binding of user %q by account", userID)
	}
	return b, nil
}

// CreateBinding 创建绑定并返回带平台的完整记录，三元组重复时返回 ErrConflict，用户或平台不存在时返回 ErrNotFound。
func (db *DB) CreateBinding(ctx context.Context, nb NewBinding) (Binding, error) {
	var b Binding
	err := db.inTx(ctx, func(tx *sql.Tx) error {
		id := db.newID()
		now := db.now().UnixMilli()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO "user_platforms" ("id", "userId", "platformId", "accountName", "encryptedSecret", "createdAt", "updatedAt") VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, nb.UserID, nb.PlatformID, nb.AccountName, nb.EncryptedSecret, now, now); err != nil {
			return err
		}
		var err error
		b, err = scanBinding(tx.QueryRowContext(ctx, bindingSelect+` WHERE b."id" = ?`, id))
		return err
	})
	if err != nil {
		return Binding{}, wrapRowError(err, "create binding of user %q", nb.UserID)
	}
	return b, nil
}

// UpdateBinding 修改绑定的平台、账号名与 updatedAt 并返回带平台的完整记录，三元组重复时返回 ErrConflict，绑定或平台不存在时返回 ErrNotFound。
func (db *DB) UpdateBinding(ctx context.Context, id, platformID, accountName string) (Binding, error) {
	var b Binding
	err := db.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE "user_platforms" SET "platformId" = ?, "accountName" = ?, "updatedAt" = ? WHERE "id" = ?`,
			platformID, accountName, db.now().UnixMilli(), id)
		if err := checkAffected(res, err, "update binding %q", id); err != nil {
			return err
		}
		b, err = scanBinding(tx.QueryRowContext(ctx, bindingSelect+` WHERE b."id" = ?`, id))
		if err != nil {
			return wrapRowError(err, "read updated binding %q", id)
		}
		return nil
	})
	if err != nil {
		return Binding{}, err
	}
	return b, nil
}

// DeleteBinding 删除绑定，不存在时返回 ErrNotFound。
func (db *DB) DeleteBinding(ctx context.Context, id string) error {
	res, err := db.sql.ExecContext(ctx, `DELETE FROM "user_platforms" WHERE "id" = ?`, id)
	return checkAffected(res, err, "delete binding")
}
