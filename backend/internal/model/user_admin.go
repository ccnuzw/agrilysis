package model

// AdminCreateUserReq 是管理员创建用户的请求。
type AdminCreateUserReq struct {
	// Username 是登录名，规则与注册一致。
	Username string `json:"username" binding:"required" label:"用户名"`
	// Nickname 是展示名，可以为空。
	Nickname string `json:"nickname" label:"昵称"`
	// Email 是联系邮箱，必填；本期不做邮件验证。
	Email string `json:"email" binding:"required" label:"邮箱"`
	// Role 是目标角色，空表示 user。
	Role string `json:"role" label:"角色"`
}

// AdminUpdateRoleReq 是管理员修改用户角色的请求。
type AdminUpdateRoleReq struct {
	// Role 是目标角色：super_admin / admin / user。
	Role string `json:"role" binding:"required" label:"角色"`
}

// AdminUpdateStatusReq 是管理员停用/启用用户的请求。
type AdminUpdateStatusReq struct {
	// Status 是目标状态：1 正常，0 停用。用指针区分「没传」与「传了 0」。
	Status *int16 `json:"status" binding:"required" label:"状态"`
}

// AdminResetPasswordReq 是管理员重置用户密码的请求。
//
// 重置密码不再由管理员手填：服务端生成一次性临时密码并强制下次登录改密。
type AdminResetPasswordReq struct{}

// AdminRegistrationSettingReq 是修改注册策略的请求。
type AdminRegistrationSettingReq struct {
	// Mode 取 closed / open / review。
	Mode string `json:"mode" binding:"required" label:"注册策略"`
}

// UserStats 是用户状态计数，用于列表筛选栏。
type UserStats struct {
	// Total 是全部用户数。
	Total int64 `json:"total"`
	// Active 是正常用户数。
	Active int64 `json:"active"`
	// Disabled 是已停用用户数。
	Disabled int64 `json:"disabled"`
	// Pending 是待审核用户数。
	Pending int64 `json:"pending"`
}

// UserListFilter 是管理端用户列表的筛选条件。
type UserListFilter struct {
	// Page 页码，从 1 开始。
	Page int
	// Size 每页条数。
	Size int
	// Query 按用户名或昵称模糊搜索。
	Query string
	// Role 按角色筛选，空表示全部。
	Role string
	// Status 按状态筛选，nil 表示全部。
	Status *int16
}
