package model

// RegisterReq 是注册请求。
//
// binding 只做「必填」这种零歧义的检查；长度、字符集、密码强度都是业务规则，
// 统一放 service，避免同一件事两处标准不一致。
type RegisterReq struct {
	// Username 是登录名，3-32 位小写字母、数字或下划线。
	Username string `json:"username" binding:"required" label:"用户名"`
	// Email 是联系与识别用邮箱，必填；本期不做邮件验证。
	Email string `json:"email" binding:"required" label:"邮箱"`
	// Password 是明文密码，只在这次请求里存在，不落库、不记日志。
	Password string `json:"password" binding:"required" label:"密码"`
	// Nickname 是展示名，可以为空，空时前端回落到用户名。
	Nickname string `json:"nickname" label:"昵称"`
}

// LoginReq 是登录请求。
type LoginReq struct {
	// Username 是登录名，不区分大小写。
	Username string `json:"username" binding:"required" label:"用户名"`
	// Password 是明文密码。
	Password string `json:"password" binding:"required" label:"密码"`
}

// UpdateProfileReq 是修改个人资料的请求。
type UpdateProfileReq struct {
	// Nickname 是新的展示名，最长 32 个字符。
	Nickname string `json:"nickname" binding:"max=32" label:"昵称"`
	// Email 是新的邮箱，必填；本期不做邮件验证。
	Email string `json:"email" binding:"required" label:"邮箱"`
}

// ChangePasswordReq 是修改密码的请求。
type ChangePasswordReq struct {
	// OldPassword 是当前密码，用于证明本人操作。
	OldPassword string `json:"old_password" binding:"required" label:"原密码"`
	// NewPassword 是新密码，规则与注册一致。
	NewPassword string `json:"new_password" binding:"required" label:"新密码"`
}
