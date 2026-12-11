package repository

// UserAuditRepo 是旧类型名，保留为通用 AuditRepo 的别名。
//
// 旧代码仍可按 UserAuditRepo 使用；实际读写的是 audit_logs。
// 下一版本删除 user_audit_logs 时一并移除这个别名。
type UserAuditRepo = AuditRepo

// NewUserAuditRepo 是旧构造器，转发到 NewAuditRepo。
func NewUserAuditRepo(db *DB) *AuditRepo {
	return NewAuditRepo(db)
}
