package model

import "time"

// 审计模块。前端按 key 映射中文名；新增模块只追加，不改旧值。
const (
	// AuditModuleAuth 是登录与安全。
	AuditModuleAuth = "auth"
	// AuditModuleUser 是用户管理。
	AuditModuleUser = "user"
	// AuditModuleProvider 是模型管理。
	AuditModuleProvider = "provider"
	// AuditModuleSettings 是系统设置。
	AuditModuleSettings = "settings"
	// AuditModuleAudit 是操作审计自身。
	AuditModuleAudit = "audit"
)

// 审计严重级。只用于展示与筛选，不影响业务。
const (
	// AuditSeverityInfo 是普通。
	AuditSeverityInfo = "info"
	// AuditSeverityWarning 是敏感。
	AuditSeverityWarning = "warning"
	// AuditSeverityCritical 是高危。
	AuditSeverityCritical = "critical"
)

// MaxAuditPage 是审计分页允许的最大页码，避免 offset 乘法溢出。
const MaxAuditPage = 1 << 20

// 审计结果。
const (
	// AuditResultSuccess 表示动作已生效。
	AuditResultSuccess = "success"
	// AuditResultFailure 表示动作失败或被拒绝。
	AuditResultFailure = "failure"
)

// 审计目标类型。失败中间件在无法解析具体 ID 时也会用动作注册表里的类型。
const (
	// AuditTargetUser 是用户。
	AuditTargetUser = "user"
	// AuditTargetProvider 是模型供应商。
	AuditTargetProvider = "provider"
	// AuditTargetModel 是单个模型。
	AuditTargetModel = "model"
	// AuditTargetSetting 是系统设置。
	AuditTargetSetting = "setting"
	// AuditTargetAudit 是审计自身。
	AuditTargetAudit = "audit"
)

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
	// AuditAuthLogin 是登录成功。
	AuditAuthLogin = "auth.login"
	// AuditAuthLoginFailed 是登录失败。
	AuditAuthLoginFailed = "auth.login_failed"
	// AuditAuthLogoutAll 是退出所有设备。
	AuditAuthLogoutAll = "auth.logout_all"
	// AuditProviderCreate 是新增供应商。
	AuditProviderCreate = "provider.create"
	// AuditProviderUpdate 是修改供应商。
	AuditProviderUpdate = "provider.update"
	// AuditProviderDelete 是删除供应商。
	AuditProviderDelete = "provider.delete"
	// AuditProviderReorder 是调整供应商顺序。
	AuditProviderReorder = "provider.reorder"
	// AuditProviderSync 是同步模型目录。
	AuditProviderSync = "provider.sync"
	// AuditProviderModelToggle 是启用/停用模型。
	AuditProviderModelToggle = "provider.model_toggle"
	// AuditAuditExport 是导出审计日志。
	AuditAuditExport = "audit.export"
)

// AuditModule 是模块的展示信息。
type AuditModule struct {
	// Key 是模块值。
	Key string `json:"key"`
	// Label 是中文名。
	Label string `json:"label"`
}

// AuditActionSpec 是一个动作的元数据。
type AuditActionSpec struct {
	// Action 是动作值，如 user.role_change。
	Action string `json:"action"`
	// Module 是所属模块。
	Module string `json:"module"`
	// Label 是中文名。
	Label string `json:"label"`
	// Severity 是严重级。
	Severity string `json:"severity"`
	// TargetType 是目标类型。
	TargetType string `json:"target_type"`
}

// AuditLog 是操作审计事件。
//
// 只追加：不存密码、令牌、临时密码或 API Key 明文；不设外键，目标用多态字段。
type AuditLog struct {
	// ID 是主键。
	ID uint64 `gorm:"primaryKey;comment:主键" json:"id"`
	// CreatedAt 是事件发生时间。
	CreatedAt time.Time `gorm:"comment:发生时间" json:"created_at"`
	// ActorID 是操作者用户 ID；系统/未知为 0。
	ActorID uint64 `gorm:"index;comment:操作者用户 ID" json:"actor_id"`
	// ActorName 是操作者名称快照。
	ActorName string `gorm:"size:64;comment:操作者名称快照" json:"actor_name"`
	// ActorRole 是操作者角色快照。
	ActorRole string `gorm:"size:16;comment:操作者角色快照" json:"actor_role"`
	// Module 是模块：auth / user / provider / settings / audit。
	Module string `gorm:"size:16;index;comment:模块" json:"module"`
	// Action 是动作注册表里的值。
	Action string `gorm:"size:40;index;comment:动作" json:"action"`
	// Severity 是 info / warning / critical。
	Severity string `gorm:"size:16;comment:严重级" json:"severity"`
	// TargetType 是 user / provider / model / setting / audit。
	TargetType string `gorm:"size:16;index;comment:目标类型" json:"target_type"`
	// TargetID 是目标 ID；设置类为 0。
	TargetID uint64 `gorm:"index;comment:目标 ID" json:"target_id"`
	// TargetName 是目标名称快照。
	TargetName string `gorm:"size:128;comment:目标名称快照" json:"target_name"`
	// Result 是 success / failure。
	Result string `gorm:"size:16;comment:结果" json:"result"`
	// ErrorCode 是失败时的业务码；成功为 0。
	ErrorCode int `gorm:"default:0;comment:失败业务码" json:"error_code"`
	// ErrorMsg 是失败时的用户可读提示；内部错误固定「服务器内部错误」。
	ErrorMsg string `gorm:"size:255;comment:失败提示" json:"error_msg"`
	// IP 是操作来源 IP。
	IP string `gorm:"size:64;comment:操作来源 IP" json:"ip"`
	// UserAgent 是来源 UA，截断到 512 字符。
	UserAgent string `gorm:"size:512;comment:来源 UA" json:"user_agent"`
	// RequestID 与应用/访问日志对账。
	RequestID string `gorm:"size:64;comment:请求 ID" json:"request_id"`
	// Detail 是额外信息 JSON，不存敏感值。
	Detail string `gorm:"type:jsonb;comment:额外信息" json:"-"`
	// Before 是变更前字段快照 JSON。
	Before string `gorm:"type:jsonb;comment:变更前" json:"-"`
	// After 是变更后字段快照 JSON。
	After string `gorm:"type:jsonb;comment:变更后" json:"-"`

	// TargetUserID 是旧用户审计字段，不落库，只给旧接口映射。
	TargetUserID uint64 `gorm:"-" json:"target_user_id,omitempty"`
	// TargetUsername 是旧用户审计字段，不落库，只给旧接口映射。
	TargetUsername string `gorm:"-" json:"target_username,omitempty"`
}

// TableName 固定表名。
func (AuditLog) TableName() string { return "audit_logs" }

// AuditFilter 是审计查询条件，由 service 归一化后传给仓储。
type AuditFilter struct {
	// From 是开始时间（含）。
	From time.Time
	// To 是结束时间（含）。
	To time.Time
	// Actor 是操作者名称模糊匹配。
	Actor string
	// ActorID 是操作者 ID 精确匹配。
	ActorID uint64
	// Module 是模块筛选。
	Module string
	// Action 是动作筛选。
	Action string
	// TargetType 是目标类型筛选。
	TargetType string
	// TargetID 是目标 ID 筛选。
	TargetID uint64
	// Result 是结果筛选。
	Result string
	// Severity 是严重级筛选。
	Severity string
	// Query 是关键词：操作者/目标/ IP / request_id。
	Query string
	// Page 是页码，从 1 开始。
	Page int
	// Size 是每页条数。
	Size int
}

// AuditModuleList 返回模块目录。
func AuditModuleList() []AuditModule {
	return []AuditModule{
		{Key: AuditModuleAuth, Label: "登录与安全"},
		{Key: AuditModuleUser, Label: "用户管理"},
		{Key: AuditModuleProvider, Label: "模型管理"},
		{Key: AuditModuleSettings, Label: "系统设置"},
		{Key: AuditModuleAudit, Label: "操作审计"},
	}
}

// auditActionSpecs 返回动作注册表；顺序固定，供前端下拉与测试使用。
func auditActionSpecs() []AuditActionSpec {
	return []AuditActionSpec{
		{Action: AuditAuthLogin, Module: AuditModuleAuth, Label: "登录成功", Severity: AuditSeverityInfo, TargetType: AuditTargetUser},
		{Action: AuditAuthLoginFailed, Module: AuditModuleAuth, Label: "登录失败", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditAuthLogoutAll, Module: AuditModuleAuth, Label: "退出所有设备", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditUserRegister, Module: AuditModuleUser, Label: "自助注册", Severity: AuditSeverityInfo, TargetType: AuditTargetUser},
		{Action: AuditUserCreate, Module: AuditModuleUser, Label: "管理员建号", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditUserApprove, Module: AuditModuleUser, Label: "审核通过", Severity: AuditSeverityInfo, TargetType: AuditTargetUser},
		{Action: AuditUserReject, Module: AuditModuleUser, Label: "审核拒绝", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditUserRoleChange, Module: AuditModuleUser, Label: "修改角色", Severity: AuditSeverityCritical, TargetType: AuditTargetUser},
		{Action: AuditUserStatusChange, Module: AuditModuleUser, Label: "修改状态", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditUserPasswordReset, Module: AuditModuleUser, Label: "重置密码", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditUserForceLogout, Module: AuditModuleUser, Label: "强制下线", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditUserPasswordChange, Module: AuditModuleUser, Label: "用户修改密码", Severity: AuditSeverityWarning, TargetType: AuditTargetUser},
		{Action: AuditRegistrationSetting, Module: AuditModuleSettings, Label: "修改注册策略", Severity: AuditSeverityCritical, TargetType: AuditTargetSetting},
		{Action: AuditProviderCreate, Module: AuditModuleProvider, Label: "新增供应商", Severity: AuditSeverityWarning, TargetType: AuditTargetProvider},
		{Action: AuditProviderUpdate, Module: AuditModuleProvider, Label: "修改供应商", Severity: AuditSeverityWarning, TargetType: AuditTargetProvider},
		{Action: AuditProviderDelete, Module: AuditModuleProvider, Label: "删除供应商", Severity: AuditSeverityCritical, TargetType: AuditTargetProvider},
		{Action: AuditProviderReorder, Module: AuditModuleProvider, Label: "调整供应商顺序", Severity: AuditSeverityInfo, TargetType: AuditTargetProvider},
		{Action: AuditProviderSync, Module: AuditModuleProvider, Label: "同步模型目录", Severity: AuditSeverityInfo, TargetType: AuditTargetProvider},
		{Action: AuditProviderModelToggle, Module: AuditModuleProvider, Label: "启用/停用模型", Severity: AuditSeverityWarning, TargetType: AuditTargetModel},
		{Action: AuditAuditExport, Module: AuditModuleAudit, Label: "导出审计日志", Severity: AuditSeverityWarning, TargetType: AuditTargetAudit},
	}
}

// AuditActions 返回全部动作元数据。
func AuditActions() []AuditActionSpec {
	return auditActionSpecs()
}

// AuditSpec 按 action 查元数据。
func AuditSpec(action string) (AuditActionSpec, bool) {
	for _, spec := range auditActionSpecs() {
		if spec.Action == action {
			return spec, true
		}
	}
	return AuditActionSpec{}, false
}

// AuditActionForRoute 把 HTTP 方法与完整路由映射到动作；只覆盖需要审计的写/敏感路由。
func AuditActionForRoute(method, fullPath string) (string, bool) {
	switch method + " " + fullPath {
	case "POST /api/v1/auth/password":
		return AuditUserPasswordChange, true
	case "POST /api/v1/auth/logout-all":
		return AuditAuthLogoutAll, true
	case "POST /api/v1/admin/users":
		return AuditUserCreate, true
	case "PATCH /api/v1/admin/users/:id/role":
		return AuditUserRoleChange, true
	case "PATCH /api/v1/admin/users/:id/status":
		return AuditUserStatusChange, true
	case "POST /api/v1/admin/users/:id/approve":
		return AuditUserApprove, true
	case "POST /api/v1/admin/users/:id/reject":
		return AuditUserReject, true
	case "POST /api/v1/admin/users/:id/reset-password":
		return AuditUserPasswordReset, true
	case "POST /api/v1/admin/users/:id/logout":
		return AuditUserForceLogout, true
	case "PUT /api/v1/admin/settings/registration":
		return AuditRegistrationSetting, true
	case "POST /api/v1/admin/model-providers":
		return AuditProviderCreate, true
	case "PUT /api/v1/admin/model-providers/order":
		return AuditProviderReorder, true
	case "PATCH /api/v1/admin/model-providers/:id":
		return AuditProviderUpdate, true
	case "DELETE /api/v1/admin/model-providers/:id":
		return AuditProviderDelete, true
	case "POST /api/v1/admin/model-providers/:id/sync":
		return AuditProviderSync, true
	case "PATCH /api/v1/admin/model-providers/:id/models/:modelID":
		return AuditProviderModelToggle, true
	case "POST /api/v1/admin/audit-logs/export":
		return AuditAuditExport, true
	default:
		return "", false
	}
}

// AuditView 是审计列表项；列表不返回 before/after/detail。
type AuditView struct {
	// ID 是记录 ID。
	ID uint64 `json:"id"`
	// CreatedAt 是发生时间。
	CreatedAt time.Time `json:"created_at"`
	// ActorID 是操作者 ID。
	ActorID uint64 `json:"actor_id"`
	// ActorName 是操作者名称。
	ActorName string `json:"actor_name"`
	// ActorRole 是操作者角色。
	ActorRole string `json:"actor_role"`
	// Module 是模块。
	Module string `json:"module"`
	// Action 是动作。
	Action string `json:"action"`
	// Severity 是严重级。
	Severity string `json:"severity"`
	// TargetType 是目标类型。
	TargetType string `json:"target_type"`
	// TargetID 是目标 ID。
	TargetID uint64 `json:"target_id"`
	// TargetName 是目标名称。
	TargetName string `json:"target_name"`
	// Result 是 success / failure。
	Result string `json:"result"`
	// ErrorCode 是失败业务码。
	ErrorCode int `json:"error_code"`
	// IP 是来源 IP。
	IP string `json:"ip"`
	// RequestID 是请求 ID。
	RequestID string `json:"request_id"`
}

// AuditDetailView 是审计详情；包含来源 UA、错误文案与变更 JSON。
type AuditDetailView struct {
	AuditView
	// UserAgent 是来源 UA。
	UserAgent string `json:"user_agent"`
	// ErrorMsg 是失败提示。
	ErrorMsg string `json:"error_msg"`
	// Detail 是额外信息。
	Detail map[string]any `json:"detail"`
	// Before 是变更前字段。
	Before map[string]any `json:"before"`
	// After 是变更后字段。
	After map[string]any `json:"after"`
}

// AuditMeta 是模块与动作目录。
type AuditMeta struct {
	// Modules 是模块目录。
	Modules []AuditModule `json:"modules"`
	// Actions 是动作目录。
	Actions []AuditActionSpec `json:"actions"`
}
