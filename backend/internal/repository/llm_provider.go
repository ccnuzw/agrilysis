package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// LLMProviderRepo 是 LLM 供应商配置的数据访问。
type LLMProviderRepo struct {
	db *DB
}

// NewLLMProviderRepo 构造 LLM 供应商仓储。
func NewLLMProviderRepo(db *DB) *LLMProviderRepo {
	return &LLMProviderRepo{db: db}
}

// Create 插入供应商配置；名称重复返回 ErrConflict。
func (r *LLMProviderRepo) Create(ctx context.Context, p *model.LLMProvider) error {
	err := r.db.Gorm().WithContext(ctx).Create(p).Error
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.ErrConflict
	}
	return fmt.Errorf("创建 LLM 供应商失败: %w", err)
}

// List 返回全部供应商配置，按 ID 升序。
func (r *LLMProviderRepo) List(ctx context.Context) ([]model.LLMProvider, error) {
	var items []model.LLMProvider
	err := r.db.Gorm().WithContext(ctx).Order("id ASC").Find(&items).Error
	if err != nil {
		return nil, fmt.Errorf("查询 LLM 供应商失败: %w", err)
	}
	return items, nil
}

// GetByID 按主键查询供应商配置。
func (r *LLMProviderRepo) GetByID(ctx context.Context, id uint64) (*model.LLMProvider, error) {
	var p model.LLMProvider
	err := r.db.Gorm().WithContext(ctx).Where("id = ?", id).Take(&p).Error
	if err == nil {
		return &p, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("查询 LLM 供应商失败: %w", err)
}

// Update 按字段更新供应商配置；调用方保证 map 里只放需要修改的字段。
func (r *LLMProviderRepo) Update(ctx context.Context, id uint64, fields map[string]any) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.LLMProvider{}).
		Where("id = ?", id).Updates(fields).Error
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.ErrConflict
	}
	return fmt.Errorf("更新 LLM 供应商失败: %w", err)
}

// Delete 删除供应商配置。
func (r *LLMProviderRepo) Delete(ctx context.Context, id uint64) error {
	err := r.db.Gorm().WithContext(ctx).Where("id = ?", id).Delete(&model.LLMProvider{}).Error
	if err != nil {
		return fmt.Errorf("删除 LLM 供应商失败: %w", err)
	}
	return nil
}
