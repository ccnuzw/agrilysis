package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// SystemSettingRepo 是运行时设置的数据访问。
type SystemSettingRepo struct {
	db *DB
}

// NewSystemSettingRepo 构造设置仓储。
func NewSystemSettingRepo(db *DB) *SystemSettingRepo {
	return &SystemSettingRepo{db: db}
}

// GetRegistrationMode 读取注册策略；未配置时按关闭处理。
func (r *SystemSettingRepo) GetRegistrationMode(ctx context.Context) (string, error) {
	var setting model.SystemSetting
	err := r.db.Gorm().WithContext(ctx).
		Where("key = ?", model.RegistrationSettingKey).Take(&setting).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.RegistrationClosed, nil
		}
		return "", fmt.Errorf("读取注册策略失败: %w", err)
	}
	var value struct {
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal([]byte(setting.Value), &value); err != nil {
		return "", fmt.Errorf("解析注册策略失败: %w", err)
	}
	if !model.IsValidRegistrationMode(value.Mode) {
		return model.RegistrationClosed, nil
	}
	return value.Mode, nil
}

// SetRegistrationMode 在事务里写入注册策略并记录审计。
func (r *SystemSettingRepo) SetRegistrationMode(ctx context.Context, mode string, actorID uint64, audit *model.UserAuditLog) error {
	payload, err := json.Marshal(map[string]string{"mode": mode})
	if err != nil {
		return fmt.Errorf("序列化注册策略失败: %w", err)
	}
	err = r.db.WithTx(ctx, func(tx *gorm.DB) error {
		setting := model.SystemSetting{
			Key:       model.RegistrationSettingKey,
			Value:     string(payload),
			UpdatedAt: time.Now(),
			UpdatedBy: actorID,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "key"}},
			DoUpdates: clause.Assignments(map[string]any{
				"value":      string(payload),
				"updated_by": actorID,
				"updated_at": time.Now(),
			}),
		}).Create(&setting).Error; err != nil {
			return err
		}
		return insertAuditTx(tx, audit)
	})
	if err != nil {
		return fmt.Errorf("写入注册策略失败: %w", err)
	}
	return nil
}
