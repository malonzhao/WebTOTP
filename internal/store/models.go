package store

import "time"

// User 是 users 表中的一个账户。
type User struct {
	ID           string
	Username     string
	PasswordHash string
	IsActive     bool
	RefreshToken *string
	TokenVersion int64
	// SecondaryPasswordHash 是二级密码的 bcrypt 哈希，未设置时为空串。
	SecondaryPasswordHash string
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// Platform 是 platforms 表中所有用户共享的一个平台。
type Platform struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Binding 是 user_platforms 表中某用户在某平台上的一个 TOTP 绑定，附带其平台。
type Binding struct {
	ID              string
	UserID          string
	PlatformID      string
	AccountName     string
	EncryptedSecret string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Platform        Platform
}

// NewBinding 是创建绑定所需的字段。
type NewBinding struct {
	UserID          string
	PlatformID      string
	AccountName     string
	EncryptedSecret string
}
