package model

import "time"

// 用户状态取值。
const (
	// UserStatusActive 表示账号正常可用。
	UserStatusActive int16 = 1
	// UserStatusDisabled 表示账号被停用，登录会被拒绝。
	UserStatusDisabled int16 = 0
)

// User 是登录账号。
//
// 只存密码哈希，任何场景都不存、不返回明文；JSON 里也不带 password_hash（json:"-"）。
// 不给 User 加软删除：账号「删了」应视为停用，需要保留审计线索时用 status，而不是把它藏起来。
type User struct {
	BaseModel
	// Username 是登录名，全局唯一。
	Username string `gorm:"size:64;uniqueIndex:uniq_users_username;comment:登录名" json:"username"`
	// PasswordHash 是 bcrypt 哈希，永不对外返回。
	PasswordHash string `gorm:"size:255;comment:密码哈希（bcrypt）" json:"-"`
	// Nickname 是展示名，可以为空，空时前端回落到用户名。
	Nickname string `gorm:"size:64;comment:昵称" json:"nickname"`
	// Status 是状态：1 正常，0 停用。
	Status int16 `gorm:"default:1;comment:状态：1 正常，0 停用" json:"status"`
	// LastLoginAt 是最后登录时间，登录成功后刷新。
	LastLoginAt *time.Time `gorm:"comment:最后登录时间" json:"last_login_at,omitempty"`
}

// TableName 固定表名。
//
// 不写它，GORM 会按复数化规则猜成 users；表名一旦被猜出来，
// 迁移文件与代码就对不上，所以显式写死。
func (User) TableName() string { return "users" }
