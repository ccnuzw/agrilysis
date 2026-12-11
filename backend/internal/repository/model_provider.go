package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// ModelProviderRepo 是 模型供应商配置的数据访问。
type ModelProviderRepo struct {
	db *DB
}

// NewModelProviderRepo 构造 模型供应商仓储。
func NewModelProviderRepo(db *DB) *ModelProviderRepo {
	return &ModelProviderRepo{db: db}
}

// Create 插入供应商配置；名称重复返回 ErrConflict。audit 不为空时与创建同事务写入。
func (r *ModelProviderRepo) Create(ctx context.Context, p *model.Provider, audit *model.AuditLog) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		if audit != nil {
			audit.TargetType = model.AuditTargetProvider
			audit.TargetID = p.ID
			audit.TargetName = p.Name
		}
		return insertAuditTx(tx, audit)
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.ErrConflict
	}
	return fmt.Errorf("创建 模型供应商失败: %w", err)
}

// List 返回全部供应商配置，按展示顺序升序；顺序相同的按 ID 兜底。
func (r *ModelProviderRepo) List(ctx context.Context) ([]model.Provider, error) {
	var items []model.Provider
	err := r.db.Gorm().WithContext(ctx).Order("sort_order ASC, id ASC").Find(&items).Error
	if err != nil {
		return nil, fmt.Errorf("查询 模型供应商失败: %w", err)
	}
	return items, nil
}

// NextSortOrder 返回下一个展示顺序：当前最大 sort_order + 1。
func (r *ModelProviderRepo) NextSortOrder(ctx context.Context) (int, error) {
	var maxOrder int
	err := r.db.Gorm().WithContext(ctx).Model(&model.Provider{}).
		Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder).Error
	if err != nil {
		return 0, fmt.Errorf("查询 模型供应商排序失败: %w", err)
	}
	return maxOrder + 1, nil
}

// Reorder 按传入顺序把 sort_order 写成 1..n。audit 不为空时与排序同事务写入。
//
// 在一个事务里逐条更新，任何一条失败都整体回滚，不留半套顺序。
func (r *ModelProviderRepo) Reorder(ctx context.Context, ids []uint64, audit *model.AuditLog) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		for i, id := range ids {
			if err := tx.Model(&model.Provider{}).Where("id = ?", id).
				Update("sort_order", i+1).Error; err != nil {
				return err
			}
		}
		return insertAuditTx(tx, audit)
	})
	if err != nil {
		return fmt.Errorf("更新 模型供应商排序失败: %w", err)
	}
	return nil
}

// GetByID 按主键查询供应商配置。
func (r *ModelProviderRepo) GetByID(ctx context.Context, id uint64) (*model.Provider, error) {
	var p model.Provider
	err := r.db.Gorm().WithContext(ctx).Where("id = ?", id).Take(&p).Error
	if err == nil {
		return &p, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("查询 模型供应商失败: %w", err)
}

// Update 按字段更新供应商配置；调用方保证 map 里只放需要修改的字段。audit 不为空时与更新同事务写入。
func (r *ModelProviderRepo) Update(ctx context.Context, id uint64, fields map[string]any, audit *model.AuditLog) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.Provider{}).
			Where("id = ?", id).Updates(fields).Error; err != nil {
			return err
		}
		return insertAuditTx(tx, audit)
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.ErrConflict
	}
	return fmt.Errorf("更新 模型供应商失败: %w", err)
}

// Delete 删除供应商配置；audit 不为空时与删除同事务写入。
func (r *ModelProviderRepo) Delete(ctx context.Context, id uint64, audit *model.AuditLog) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).Delete(&model.Provider{}).Error; err != nil {
			return err
		}
		return insertAuditTx(tx, audit)
	})
	if err != nil {
		return fmt.Errorf("删除 模型供应商失败: %w", err)
	}
	return nil
}
