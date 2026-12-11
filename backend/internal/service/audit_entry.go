package service

import (
	"encoding/json"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// auditEntryBuilder 统一构造审计事件，避免各 service 手写字段。
type auditEntryBuilder struct {
	entry *model.AuditLog
}

// newAudit 按动作注册表创建一条成功事件。
func newAudit(actor Actor, action string) *auditEntryBuilder {
	spec, _ := model.AuditSpec(action)
	return &auditEntryBuilder{entry: &model.AuditLog{
		ActorID:    actor.ID,
		ActorName:  actor.Name,
		ActorRole:  actor.Role,
		Module:     spec.Module,
		Action:     action,
		Severity:   spec.Severity,
		TargetType: spec.TargetType,
		Result:     model.AuditResultSuccess,
		IP:         actor.IP,
		RequestID:  actor.RequestID,
		UserAgent:  actor.UserAgent,
		Detail:     "{}",
		Before:     "null",
		After:      "null",
	}}
}

// Target 设置目标类型、ID 与名称快照。
func (b *auditEntryBuilder) Target(targetType string, targetID uint64, targetName string) *auditEntryBuilder {
	b.entry.TargetType = targetType
	b.entry.TargetID = targetID
	b.entry.TargetName = targetName
	return b
}

// WithDetail 写入额外信息。
func (b *auditEntryBuilder) WithDetail(detail map[string]any) *auditEntryBuilder {
	b.entry.Detail = auditJSON(detail)
	return b
}

// WithBefore 写入变更前字段。
func (b *auditEntryBuilder) WithBefore(before map[string]any) *auditEntryBuilder {
	b.entry.Before = auditJSON(before)
	return b
}

// WithAfter 写入变更后字段。
func (b *auditEntryBuilder) WithAfter(after map[string]any) *auditEntryBuilder {
	b.entry.After = auditJSON(after)
	return b
}

// Build 返回最终事件。
func (b *auditEntryBuilder) Build() *model.AuditLog {
	return b.entry
}

// auditJSON 把 map 序列化成 JSONB 文本；失败时退化为空对象，不让审计拖垮业务。
func auditJSON(values map[string]any) string {
	raw, err := json.Marshal(values)
	if err != nil {
		return "{}"
	}
	return string(raw)
}
