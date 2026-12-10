package model

import "time"

// 审计动作。写库前统一转成这些值，前端按值做中文映射。
const (
	// AuditUserRegister 是自助注册。
	AuditUserRegister = "user.register"
	// AuditUserCreate 是管理员建号。
	AuditUserCreate = "user.create"
	// AuditUserApprove 是审核通过。
	AuditUserApprove = "user.approve"
	// AuditUserReject 是审核拒绝。
	AuditUserReject = "user.reject"
	// AuditUserRoleChange 是修改角色。
	AuditUserRoleChange = "user.role_change"
	// AuditUserStatusChange 是停用或启用。
	AuditUserStatusChange = "user.status_change"
	// AuditUserPasswordReset 是管理员重置密码。
	AuditUserPasswordReset = "user.password_reset"
	// AuditUserForceLogout 是强制下线。
	AuditUserForceLogout = "user.force_logout"
	// AuditUserPasswordChange 是用户自行改密（含首次改密）。
	AuditUserPasswordChange = "user.password_change"
	// AuditRegistrationSetting 是修改注册策略。
	AuditRegistrationSetting = "settings.registration_change"
)

// UserAuditLog 是用户管理的操作记录。
//
// 与业务变更同事务写入；只记录操作者/目标快照与变更摘要，不存密码、令牌或临时密码。
// 不设外键：用户不会被删除，审计要长期保留。
type UserAuditLog struct {
	// ID 是主键。
	ID uint64 `gorm:"primaryKey;comment:主键" json:"id"`
	// ActorID 是操作者用户 ID；系统操作为 0。
	ActorID uint64 `gorm:"index;comment:操作者用户 ID" json:"actor_id"`
	// ActorName 是操作者名称快照，避免改名后历史失真。
	ActorName string `gorm:"size:64;comment:操作者名称快照" json:"actor_name"`
	// TargetUserID 是被操作用户 ID；修改系统设置时为 0。
	TargetUserID uint64 `gorm:"index;comment:目标用户 ID" json:"target_user_id"`
	// TargetUsername 是被操作用户名快照。
	TargetUsername string `gorm:"size:64;comment:目标用户名快照" json:"target_username"`
	// Action 是动作枚举，取值见本文件常量。
	Action string `gorm:"size:40;index;comment:动作" json:"action"`
	// Detail 是变更摘要 JSON；不存敏感信息。
	Detail string `gorm:"type:jsonb;comment:变更摘要" json:"-"`
	// IP 是操作来源 IP。
	IP string `gorm:"size:64;comment:操作来源 IP" json:"ip,omitempty"`
	// CreatedAt 是发生时间。
	CreatedAt time.Time `gorm:"comment:发生时间" json:"created_at"`
}

// TableName 固定表名。
func (UserAuditLog) TableName() string { return "user_audit_logs" }

// UserAuditView 是审计记录的接口返回结构；Detail 解析成对象给前端。
type UserAuditView struct {
	// ID 是记录 ID。
	ID uint64 `json:"id"`
	// ActorID 是操作者 ID。
	ActorID uint64 `json:"actor_id"`
	// ActorName 是操作者名称。
	ActorName string `json:"actor_name"`
	// TargetUserID 是目标用户 ID。
	TargetUserID uint64 `json:"target_user_id"`
	// TargetUsername 是目标用户名。
	TargetUsername string `json:"target_username"`
	// Action 是动作。
	Action string `json:"action"`
	// Detail 是变更摘要对象。
	Detail map[string]any `json:"detail"`
	// IP 是来源 IP。
	IP string `json:"ip,omitempty"`
	// CreatedAt 是发生时间。
	CreatedAt time.Time `json:"created_at"`
}
