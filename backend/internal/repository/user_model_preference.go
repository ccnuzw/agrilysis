package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// UserModelPreferenceRepo 是用户模型偏好的数据访问。
type UserModelPreferenceRepo struct {
	db *DB
}

// NewUserModelPreferenceRepo 构造用户模型偏好仓储。
func NewUserModelPreferenceRepo(db *DB) *UserModelPreferenceRepo {
	return &UserModelPreferenceRepo{db: db}
}

// Get 读取用户在某个分类下的偏好；不存在返回 model.ErrNotFound。
func (r *UserModelPreferenceRepo) Get(ctx context.Context, userID uint64, category string) (*model.UserModelPreference, error) {
	var pref model.UserModelPreference
	err := r.db.Gorm().WithContext(ctx).
		Where("user_id = ? AND category = ?", userID, category).Take(&pref).Error
	if err == nil {
		return &pref, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("查询模型偏好失败: %w", err)
}

// Upsert 保存用户偏好；同一用户同一分类只保留一条。
func (r *UserModelPreferenceRepo) Upsert(ctx context.Context, pref *model.UserModelPreference) error {
	err := r.db.Gorm().WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "category"}},
		DoUpdates: clause.AssignmentColumns([]string{"provider_id", "model_id", "updated_at"}),
	}).Create(pref).Error
	if err != nil {
		return fmt.Errorf("保存模型偏好失败: %w", err)
	}
	return nil
}

// Delete 删除用户在某个分类下的偏好；不存在时不报错。
func (r *UserModelPreferenceRepo) Delete(ctx context.Context, userID uint64, category string) error {
	err := r.db.Gorm().WithContext(ctx).
		Where("user_id = ? AND category = ?", userID, category).
		Delete(&model.UserModelPreference{}).Error
	if err != nil {
		return fmt.Errorf("删除模型偏好失败: %w", err)
	}
	return nil
}
