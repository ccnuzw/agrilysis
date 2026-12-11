package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// AuditRepo 是操作审计的数据访问。
type AuditRepo struct {
	db *DB
}

// NewAuditRepo 构造审计仓储。
func NewAuditRepo(db *DB) *AuditRepo {
	return &AuditRepo{db: db}
}

// Create 插入一条审计记录；由审计服务或登录等非事务路径调用。
func (r *AuditRepo) Create(ctx context.Context, entry *model.AuditLog) error {
	return insertAuditTx(r.db.Gorm().WithContext(ctx), entry)
}

// List 按条件分页查询审计记录，按时间倒序。
func (r *AuditRepo) List(ctx context.Context, filter model.AuditFilter) ([]model.AuditLog, int64, error) {
	page, size := normalizeAuditPage(filter.Page, filter.Size)
	query := applyAuditFilter(r.db.Gorm().WithContext(ctx).Model(&model.AuditLog{}), filter)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计审计记录失败: %w", err)
	}

	var items []model.AuditLog
	if err := query.Order("created_at DESC, id DESC").
		Offset((page - 1) * size).Limit(size).Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("查询审计记录失败: %w", err)
	}
	return items, total, nil
}

// ListForExport 按条件取导出数据；limit 由调用方控制在 5001 以内。
func (r *AuditRepo) ListForExport(ctx context.Context, filter model.AuditFilter, limit int) ([]model.AuditLog, error) {
	if limit <= 0 {
		limit = 5001
	}
	query := applyAuditFilter(r.db.Gorm().WithContext(ctx).Model(&model.AuditLog{}), filter)
	var items []model.AuditLog
	if err := query.Order("created_at DESC, id DESC").Limit(limit).Find(&items).Error; err != nil {
		return nil, fmt.Errorf("查询导出审计记录失败: %w", err)
	}
	return items, nil
}

// GetByID 按主键查询审计记录。
func (r *AuditRepo) GetByID(ctx context.Context, id uint64) (*model.AuditLog, error) {
	var entry model.AuditLog
	err := r.db.Gorm().WithContext(ctx).Where("id = ?", id).Take(&entry).Error
	if err == nil {
		return &entry, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("查询审计记录失败: %w", err)
}

// ListByTarget 按用户目标分页查询；保留给用户详情“操作记录”。
func (r *AuditRepo) ListByTarget(ctx context.Context, userID uint64, page, size int) ([]model.AuditLog, int64, error) {
	page, size = normalizeAuditPage(page, size)
	query := r.db.Gorm().WithContext(ctx).Model(&model.AuditLog{}).
		Where("target_type = ? AND target_id = ?", model.AuditTargetUser, userID)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计审计记录失败: %w", err)
	}

	var items []model.AuditLog
	if err := query.Order("created_at DESC, id DESC").
		Offset((page - 1) * size).Limit(size).Find(&items).Error; err != nil {
		return nil, 0, fmt.Errorf("查询审计记录失败: %w", err)
	}
	return items, total, nil
}

// applyAuditFilter 把筛选条件拼到查询上；只做固定维度，不做全文检索。
func applyAuditFilter(query *gorm.DB, filter model.AuditFilter) *gorm.DB {
	if !filter.From.IsZero() {
		query = query.Where("created_at >= ?", filter.From)
	}
	if !filter.To.IsZero() {
		query = query.Where("created_at <= ?", filter.To)
	}
	if filter.Actor != "" {
		query = query.Where("actor_name ILIKE ?", "%"+filter.Actor+"%")
	}
	if filter.ActorID != 0 {
		query = query.Where("actor_id = ?", filter.ActorID)
	}
	if filter.Module != "" {
		query = query.Where("module = ?", filter.Module)
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.TargetType != "" {
		query = query.Where("target_type = ?", filter.TargetType)
	}
	if filter.TargetID != 0 {
		query = query.Where("target_id = ?", filter.TargetID)
	}
	if filter.Result != "" {
		query = query.Where("result = ?", filter.Result)
	}
	if filter.Severity != "" {
		query = query.Where("severity = ?", filter.Severity)
	}
	if filter.Query != "" {
		like := "%" + filter.Query + "%"
		query = query.Where(
			"(actor_name ILIKE ? OR target_name ILIKE ? OR ip ILIKE ? OR request_id ILIKE ?)",
			like, like, like, like,
		)
	}
	return query
}

// normalizeAuditPage 约束页码与页大小，避免异常参数打穿数据库。
func normalizeAuditPage(page, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if page > model.MaxAuditPage {
		page = model.MaxAuditPage
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

// insertAuditTx 在给定事务或连接上插入审计记录。
func insertAuditTx(tx *gorm.DB, entry *model.AuditLog) error {
	if entry == nil {
		return nil
	}
	normalizeAuditEntry(entry)
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(entry).Error
}

// normalizeAuditEntry 补默认值与动作注册表元数据，避免调用方漏字段时写坏数据。
func normalizeAuditEntry(entry *model.AuditLog) {
	if spec, ok := model.AuditSpec(entry.Action); ok {
		if entry.Module == "" {
			entry.Module = spec.Module
		}
		if entry.Severity == "" {
			entry.Severity = spec.Severity
		}
		if entry.TargetType == "" {
			entry.TargetType = spec.TargetType
		}
	}
	if entry.Severity == "" {
		entry.Severity = model.AuditSeverityInfo
	}
	if entry.Result == "" {
		entry.Result = model.AuditResultSuccess
	}
	if len([]rune(entry.UserAgent)) > 512 {
		entry.UserAgent = string([]rune(entry.UserAgent)[:512])
	}
	if entry.Detail == "" {
		entry.Detail = "{}"
	}
	if entry.Before == "" {
		entry.Before = "null"
	}
	if entry.After == "" {
		entry.After = "null"
	}
}
