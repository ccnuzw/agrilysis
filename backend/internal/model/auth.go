package model

// RegisterReq 是注册请求。
//
// binding 只做「必填」这种零歧义的检查；长度、字符集、密码强度都是业务规则，
// 统一放 service，避免同一件事两处标准不一致。
type RegisterReq struct {
	// Username 是登录名，3-32 位小写字母、数字或下划线。
	Username string `json:"username" binding:"required" label:"用户名"`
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
