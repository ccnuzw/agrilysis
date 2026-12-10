package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// UserAuditRepo 是用户审计记录的数据访问。
type UserAuditRepo struct {
	db *DB
}

// NewUserAuditRepo 构造审计仓储。
func NewUserAuditRepo(db *DB) *UserAuditRepo {
	return &UserAuditRepo{db: db}
}

// ListByTarget 按目标用户分页查询审计记录，按时间倒序。
func (r *UserAuditRepo) ListByTarget(ctx context.Context, userID uint64, page, size int) ([]model.UserAuditLog, int64, error) {
	query := r.db.Gorm().WithContext(ctx).Model(&model.UserAuditLog{}).Where("target_user_id = ?", userID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计审计记录失败: %w", err)
	}
	var items []model.UserAuditLog
	err := query.Order("created_at DESC, id DESC").
		Offset((page - 1) * size).Limit(size).Find(&items).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询审计记录失败: %w", err)
	}
	return items, total, nil
}

// insertTx 在给定事务里插入一条审计记录。
func insertAuditTx(tx *gorm.DB, entry *model.UserAuditLog) error {
	if entry == nil {
		return nil
	}
	if entry.Detail == "" {
		entry.Detail = "{}"
	}
	return tx.Create(entry).Error
}
