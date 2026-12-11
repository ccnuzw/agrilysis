package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// ProviderModelRepo 是 模型目录的数据访问。
type ProviderModelRepo struct {
	db *DB
}

// NewProviderModelRepo 构造 模型仓储。
func NewProviderModelRepo(db *DB) *ProviderModelRepo {
	return &ProviderModelRepo{db: db}
}

// Sync 用远端模型列表对齐本地模型：新增、更新并删除远端已不存在的记录。
//
// 已存在模型保留 enabled；新模型一律 enabled=false，必须由管理员显式开放。
// 整个操作在一个事务内完成，并同步刷新供应商的 last_synced_at。
func (r *ProviderModelRepo) Sync(ctx context.Context, providerID uint64, models []model.ProviderModel, syncedAt time.Time, audit *model.AuditLog) (model.SyncModelsResult, error) {
	result := model.SyncModelsResult{}
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		byModelID, err := loadModelIndex(tx.WithContext(ctx), providerID)
		if err != nil {
			return err
		}
		added, updated, remoteIDs, err := applyRemoteModels(tx.WithContext(ctx), providerID, models, syncedAt, byModelID)
		if err != nil {
			return err
		}
		result.Added = added
		result.Updated = updated
		deleted, err := deleteModelsNotIn(tx.WithContext(ctx), providerID, remoteIDs)
		if err != nil {
			return err
		}
		result.Deleted = int(deleted)
		if err := touchProviderSyncedAt(tx.WithContext(ctx), providerID, syncedAt); err != nil {
			return err
		}
		if audit != nil {
			audit.TargetType = model.AuditTargetProvider
			audit.TargetID = providerID
			if raw, err := json.Marshal(map[string]any{
				"added": result.Added, "updated": result.Updated, "deleted": result.Deleted,
			}); err == nil {
				audit.Detail = string(raw)
			}
		}
		return insertAuditTx(tx, audit)
	})
	if err != nil {
		return model.SyncModelsResult{}, err
	}
	result.SyncedAt = syncedAt
	return result, nil
}

// loadModelIndex 读取供应商现有模型并按模型 ID 建索引。
func loadModelIndex(tx *gorm.DB, providerID uint64) (map[string]*model.ProviderModel, error) {
	var existing []model.ProviderModel
	if err := tx.Where("provider_id = ?", providerID).Find(&existing).Error; err != nil {
		return nil, fmt.Errorf("查询本地模型失败: %w", err)
	}
	index := make(map[string]*model.ProviderModel, len(existing))
	for i := range existing {
		index[existing[i].ModelID] = &existing[i]
	}
	return index, nil
}

// applyRemoteModels 新增或更新远端模型，返回新增数、更新数与远端 ID 列表。
func applyRemoteModels(tx *gorm.DB, providerID uint64, models []model.ProviderModel, syncedAt time.Time, byModelID map[string]*model.ProviderModel) (int, int, []string, error) {
	remoteIDs := make([]string, 0, len(models))
	added, updated := 0, 0
	for i := range models {
		item := models[i]
		item.ProviderID = providerID
		item.SyncedAt = syncedAt
		remoteIDs = append(remoteIDs, item.ModelID)
		current, ok := byModelID[item.ModelID]
		if !ok {
			item.Enabled = false
			if err := tx.Create(&item).Error; err != nil {
				return 0, 0, nil, fmt.Errorf("新增模型失败: %w", err)
			}
			added++
			continue
		}
		if err := updateModelMetadata(tx, current.ID, item); err != nil {
			return 0, 0, nil, err
		}
		updated++
	}
	return added, updated, remoteIDs, nil
}

// touchProviderSyncedAt 刷新供应商最近同步时间。
func touchProviderSyncedAt(tx *gorm.DB, providerID uint64, syncedAt time.Time) error {
	if err := tx.Model(&model.Provider{}).
		Where("id = ?", providerID).Update("last_synced_at", syncedAt).Error; err != nil {
		return fmt.Errorf("更新供应商同步时间失败: %w", err)
	}
	return nil
}

// updateModelMetadata 更新模型元数据，保留 enabled。
func updateModelMetadata(tx *gorm.DB, id uint64, item model.ProviderModel) error {
	err := tx.Model(&model.ProviderModel{}).Where("id = ?", id).
		Select("display_name", "model_type", "input_modalities", "output_modalities",
			"supports_vision", "supports_tools", "supports_reasoning", "supports_streaming",
			"supports_json_mode", "context_window", "max_output_tokens",
			"input_price_per_mtok", "output_price_per_mtok", "metadata_source", "metadata", "synced_at").
		Updates(&item).Error
	if err != nil {
		return fmt.Errorf("更新模型元数据失败: %w", err)
	}
	return nil
}

// deleteModelsNotIn 删除供应商下不在远端列表中的模型。
func deleteModelsNotIn(tx *gorm.DB, providerID uint64, remoteIDs []string) (int64, error) {
	query := tx.Where("provider_id = ?", providerID)
	if len(remoteIDs) > 0 {
		query = query.Where("model_id NOT IN ?", remoteIDs)
	}
	res := query.Delete(&model.ProviderModel{})
	if res.Error != nil {
		return 0, fmt.Errorf("删除已下架模型失败: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// List 按筛选条件分页返回模型。
func (r *ProviderModelRepo) List(ctx context.Context, providerID uint64, filter model.ProviderModelListFilter) ([]model.ProviderModel, int64, error) {
	query := r.db.Gorm().WithContext(ctx).Model(&model.ProviderModel{}).Where("provider_id = ?", providerID)
	if filter.Query != "" {
		like := "%" + filter.Query + "%"
		query = query.Where("model_id ILIKE ? OR display_name ILIKE ?", like, like)
	}
	if filter.ModelType != "" {
		query = query.Where("model_type = ?", filter.ModelType)
	}
	switch filter.Capability {
	case model.CapabilityVision:
		query = query.Where("supports_vision = TRUE")
	case model.CapabilityTools:
		query = query.Where("supports_tools = TRUE")
	case model.CapabilityReasoning:
		query = query.Where("supports_reasoning = TRUE")
	case model.CapabilityStreaming:
		query = query.Where("supports_streaming = TRUE")
	case model.CapabilityJSONMode:
		query = query.Where("supports_json_mode = TRUE")
	}
	switch filter.Enabled {
	case "true":
		query = query.Where("enabled = TRUE")
	case "false":
		query = query.Where("enabled = FALSE")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计模型数失败: %w", err)
	}
	var items []model.ProviderModel
	err := query.Order("enabled DESC, model_type ASC, model_id ASC").
		Offset((filter.Page - 1) * filter.Size).Limit(filter.Size).Find(&items).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询模型列表失败: %w", err)
	}
	return items, total, nil
}

// GetByID 按供应商与主键查询模型。
func (r *ProviderModelRepo) GetByID(ctx context.Context, providerID, id uint64) (*model.ProviderModel, error) {
	var item model.ProviderModel
	err := r.db.Gorm().WithContext(ctx).
		Where("provider_id = ? AND id = ?", providerID, id).Take(&item).Error
	if err == nil {
		return &item, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("查询模型失败: %w", err)
}

// GetByProviderAndModelID 按供应商与模型 ID 查询模型。
func (r *ProviderModelRepo) GetByProviderAndModelID(ctx context.Context, providerID uint64, modelID string) (*model.ProviderModel, error) {
	var item model.ProviderModel
	err := r.db.Gorm().WithContext(ctx).
		Where("provider_id = ? AND model_id = ?", providerID, modelID).Take(&item).Error
	if err == nil {
		return &item, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("查询模型失败: %w", err)
}

// SetEnabled 修改单个模型的开放状态；audit 不为空时与更新同事务写入。
func (r *ProviderModelRepo) SetEnabled(ctx context.Context, providerID, id uint64, enabled bool, audit *model.AuditLog) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		res := tx.Model(&model.ProviderModel{}).
			Where("provider_id = ? AND id = ?", providerID, id).Update("enabled", enabled)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return model.ErrNotFound
		}
		if audit != nil {
			audit.TargetType = model.AuditTargetModel
			audit.TargetID = id
		}
		return insertAuditTx(tx, audit)
	})
	if err != nil {
		return fmt.Errorf("更新模型状态失败: %w", err)
	}
	return nil
}

// CountByProvider 返回供应商下的模型总数与已开放数。
func (r *ProviderModelRepo) CountByProvider(ctx context.Context, providerID uint64) (int64, int64, error) {
	var total int64
	if err := r.db.Gorm().WithContext(ctx).Model(&model.ProviderModel{}).
		Where("provider_id = ?", providerID).Count(&total).Error; err != nil {
		return 0, 0, fmt.Errorf("统计模型数失败: %w", err)
	}
	var enabled int64
	if err := r.db.Gorm().WithContext(ctx).Model(&model.ProviderModel{}).
		Where("provider_id = ? AND enabled = TRUE", providerID).Count(&enabled).Error; err != nil {
		return 0, 0, fmt.Errorf("统计已开放模型数失败: %w", err)
	}
	return total, enabled, nil
}

// ListOptions 返回某分类下用户可选的模型：供应商启用且模型启用。
func (r *ProviderModelRepo) ListOptions(ctx context.Context, category string) ([]model.ProviderModelOption, error) {
	types := model.CategoryTypes(category)
	if len(types) == 0 {
		return nil, nil
	}
	var items []model.ProviderModelOption
	err := r.db.Gorm().WithContext(ctx).
		Table("provider_models AS m").
		Select("m.provider_id, p.name AS provider_name, m.model_id, m.display_name, m.model_type, "+
			"m.supports_vision, m.supports_tools, m.supports_reasoning, m.supports_streaming, "+
			"m.supports_json_mode, m.context_window").
		Joins("JOIN model_providers AS p ON p.id = m.provider_id").
		Where("p.enabled = TRUE AND m.enabled = TRUE AND m.model_type IN ?", types).
		Order("p.name ASC, m.model_type ASC, m.model_id ASC").
		Scan(&items).Error
	if err != nil {
		return nil, fmt.Errorf("查询可用模型失败: %w", err)
	}
	return items, nil
}
