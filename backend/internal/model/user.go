package model

import "time"

// 用户状态取值。
const (
	// UserStatusActive 表示账号正常可用。
	UserStatusActive int16 = 1
	// UserStatusDisabled 表示账号被停用，登录会被拒绝。
	UserStatusDisabled int16 = 0
	// UserStatusPending 表示自助注册后等待管理员审核，审核通过前不能登录。
	UserStatusPending int16 = 2
)

// 用户角色取值。
const (
	// RoleSuperAdmin 是超级管理员：可管理所有用户与角色。
	RoleSuperAdmin = "super_admin"
	// RoleAdmin 是管理员：可管理普通用户，不能管理管理员或超级管理员。
	RoleAdmin = "admin"
	// RoleUser 是普通用户。
	RoleUser = "user"
)

// IsValidRole 判断角色是否在允许的枚举内。
func IsValidRole(role string) bool {
	return role == RoleSuperAdmin || role == RoleAdmin || role == RoleUser
}

// IsAdminRole 判断角色是否具备管理端访问资格。
func IsAdminRole(role string) bool {
	return role == RoleSuperAdmin || role == RoleAdmin
}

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
	// Email 是联系与识别用邮箱，注册与管理员建号必填；非空时唯一。
	//
	// 本期不做邮件验证，只做格式与唯一性校验。
	Email string `gorm:"size:254;comment:邮箱" json:"email"`
	// Status 是状态：1 正常，0 停用，2 待审核。
	Status int16 `gorm:"default:1;comment:状态：1 正常，0 停用，2 待审核" json:"status"`
	// Role 是角色：super_admin / admin / user。
	Role string `gorm:"size:16;default:user;comment:角色：super_admin / admin / user" json:"role"`
	// TokenVersion 是令牌版本，改密码、停用与退出所有设备时递增；不对外返回。
	TokenVersion int64 `gorm:"default:1;comment:令牌版本，用于吊销旧令牌" json:"-"`
	// PasswordChangedAt 是最近一次修改密码时间，供账号页展示。
	PasswordChangedAt *time.Time `gorm:"comment:最近一次修改密码时间" json:"password_changed_at,omitempty"`
	// MustChangePassword 为 true 时，鉴权中间件只放行查看资料、改密与退出所有设备。
	MustChangePassword bool `gorm:"column:must_change_password;comment:是否必须先修改密码" json:"must_change_password"`
	// LastLoginAt 是最后登录时间，登录成功后刷新。
	LastLoginAt *time.Time `gorm:"comment:最后登录时间" json:"last_login_at,omitempty"`
}

// TableName 固定表名。
//
// 不写它，GORM 会按复数化规则猜成 users；表名一旦被猜出来，
// 迁移文件与代码就对不上，所以显式写死。
func (User) TableName() string { return "users" }
