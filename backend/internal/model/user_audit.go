package model

import "time"

// UserAuditLog 是旧类型名，保留为通用 AuditLog 的别名。
//
// 旧代码和测试仍可按 UserAuditLog 使用；表已经由 AuditLog.TableName() 指向 audit_logs。
// 下一版本删除 user_audit_logs 时一并移除这个别名。
type UserAuditLog = AuditLog

// UserAuditView 是用户详情“操作记录”的接口返回结构。
//
// 旧字段保留给前端兼容；新字段从 AuditLog 读取。
type UserAuditView struct {
	// ID 是记录 ID。
	ID uint64 `json:"id"`
	// ActorID 是操作者 ID。
	ActorID uint64 `json:"actor_id"`
	// ActorName 是操作者名称。
	ActorName string `json:"actor_name"`
	// ActorRole 是操作者角色。
	ActorRole string `json:"actor_role,omitempty"`
	// TargetUserID 是目标用户 ID（旧字段）。
	TargetUserID uint64 `json:"target_user_id"`
	// TargetUsername 是目标用户名（旧字段）。
	TargetUsername string `json:"target_username"`
	// Module 是模块。
	Module string `json:"module,omitempty"`
	// Action 是动作。
	Action string `json:"action"`
	// Severity 是严重级。
	Severity string `json:"severity,omitempty"`
	// TargetType 是目标类型。
	TargetType string `json:"target_type,omitempty"`
	// TargetID 是目标 ID。
	TargetID uint64 `json:"target_id,omitempty"`
	// TargetName 是目标名称。
	TargetName string `json:"target_name,omitempty"`
	// Result 是 success / failure。
	Result string `json:"result,omitempty"`
	// ErrorCode 是失败业务码。
	ErrorCode int `json:"error_code,omitempty"`
	// ErrorMsg 是失败提示。
	ErrorMsg string `json:"error_msg,omitempty"`
	// Detail 是变更摘要对象。
	Detail map[string]any `json:"detail"`
	// IP 是来源 IP。
	IP string `json:"ip,omitempty"`
	// UserAgent 是来源 UA。
	UserAgent string `json:"user_agent,omitempty"`
	// RequestID 是请求 ID。
	RequestID string `json:"request_id,omitempty"`
	// CreatedAt 是发生时间。
	CreatedAt time.Time `json:"created_at"`
}
