package model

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
type AdminResetPasswordReq struct {
	// Password 是新密码，规则与注册一致。
	Password string `json:"password" binding:"required" label:"新密码"`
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
