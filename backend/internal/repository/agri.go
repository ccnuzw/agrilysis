package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// AgriRepo 是农产品切片四张表的数据访问。
//
// 双时间 as-of 查询与按 ID 批量取血缘数据在这里实现；复杂只读查询允许参数化原生 SQL
// （P0-3 的 SQL 边界），简单写走 GORM。
type AgriRepo struct {
	db *DB
}

// NewAgriRepo 构造农产品仓储。
func NewAgriRepo(db *DB) *AgriRepo {
	return &AgriRepo{db: db}
}

// CreateObservation 追加一条观测（事实只追加，不修改）。
func (r *AgriRepo) CreateObservation(ctx context.Context, o *model.AgriObservation) error {
	if err := r.db.Gorm().WithContext(ctx).Create(o).Error; err != nil {
		return fmt.Errorf("写入观测失败: %w", err)
	}
	return nil
}

// ListObservationsAsOf 返回某序列在 [from,to] 内、截至 asOf 知晓时点的最新观测。
//
// 用 DISTINCT ON 取每个 business_time 在 asOf 之前最新 knowledge_time 的版本，
// 这正是 ORM 不擅长、需要原生 SQL 的双时间查询（P0-3）。调用方需保证 to <= asOf，
// 否则会看到当时尚未发生的未来观测。
func (r *AgriRepo) ListObservationsAsOf(
	ctx context.Context,
	seriesKey string,
	from, to, asOf time.Time,
) ([]model.AgriObservation, error) {
	const query = `
SELECT DISTINCT ON (business_time) *
FROM agri_observations
WHERE series_key = ?
  AND business_time >= ?
  AND business_time <= ?
  AND knowledge_time <= ?
ORDER BY business_time ASC, knowledge_time DESC`
	rows := make([]model.AgriObservation, 0)
	if err := r.db.Gorm().WithContext(ctx).
		Raw(query, seriesKey, from, to, asOf).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询观测失败: %w", err)
	}
	return rows, nil
}

// LatestObservationAsOf 返回某序列截至 asOf 知晓时点、发生时间最新的一条观测。
//
// 找不到返回 model.ErrNotFound。
func (r *AgriRepo) LatestObservationAsOf(
	ctx context.Context,
	seriesKey string,
	asOf time.Time,
) (*model.AgriObservation, error) {
	const query = `
SELECT *
FROM agri_observations
WHERE series_key = ?
  AND business_time <= ?
  AND knowledge_time <= ?
ORDER BY business_time DESC, knowledge_time DESC
LIMIT 1`
	rows := make([]model.AgriObservation, 0, 1)
	if err := r.db.Gorm().WithContext(ctx).Raw(query, seriesKey, asOf, asOf).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询最新观测失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, model.ErrNotFound
	}
	return &rows[0], nil
}

// CreateIndicator 追加一条派生指标。
func (r *AgriRepo) CreateIndicator(ctx context.Context, ind *model.AgriIndicator) error {
	if err := r.db.Gorm().WithContext(ctx).Create(ind).Error; err != nil {
		return fmt.Errorf("写入指标失败: %w", err)
	}
	return nil
}

// GetIndicator 按主键取指标，不存在返回 model.ErrNotFound。
func (r *AgriRepo) GetIndicator(ctx context.Context, id uint64) (*model.AgriIndicator, error) {
	var ind model.AgriIndicator
	if err := r.db.Gorm().WithContext(ctx).First(&ind, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("读取指标失败: %w", err)
	}
	return &ind, nil
}

// ListIndicatorsByIDs 按 ID 批量取指标，结果按 ID 升序稳定返回。
func (r *AgriRepo) ListIndicatorsByIDs(ctx context.Context, ids []uint64) ([]model.AgriIndicator, error) {
	if len(ids) == 0 {
		return []model.AgriIndicator{}, nil
	}
	rows := make([]model.AgriIndicator, 0, len(ids))
	if err := r.db.Gorm().WithContext(ctx).
		Where("id IN ?", ids).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("批量读取指标失败: %w", err)
	}
	return rows, nil
}

// CreateView 落库一条观点。
func (r *AgriRepo) CreateView(ctx context.Context, v *model.AgriView) error {
	if err := r.db.Gorm().WithContext(ctx).Create(v).Error; err != nil {
		return fmt.Errorf("写入观点失败: %w", err)
	}
	return nil
}

// GetView 按主键取当前用户创建的观点，不存在返回 model.ErrNotFound。
func (r *AgriRepo) GetView(ctx context.Context, actorID uint64, id uint64) (*model.AgriView, error) {
	var v model.AgriView
	if err := r.db.Gorm().WithContext(ctx).
		Where("created_by = ?", actorID).
		First(&v, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("读取观点失败: %w", err)
	}
	return &v, nil
}

// ListViewsByIDs 按 ID 批量取当前用户创建的观点，结果按 ID 升序稳定返回。
func (r *AgriRepo) ListViewsByIDs(ctx context.Context, actorID uint64, ids []uint64) ([]model.AgriView, error) {
	if len(ids) == 0 {
		return []model.AgriView{}, nil
	}
	rows := make([]model.AgriView, 0, len(ids))
	if err := r.db.Gorm().WithContext(ctx).
		Where("id IN ? AND created_by = ?", ids, actorID).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("批量读取观点失败: %w", err)
	}
	return rows, nil
}

// ListViews 按当前用户取观点，按创建时间倒序；instrument 为空取全部。
func (r *AgriRepo) ListViews(
	ctx context.Context,
	actorID uint64,
	instrument string,
	limit int,
) ([]model.AgriView, error) {
	query := r.db.Gorm().WithContext(ctx).
		Where("created_by = ?", actorID).
		Order("created_at DESC").
		Order("id DESC")
	if instrument != "" {
		query = query.Where("instrument = ?", instrument)
	}
	if limit > 0 {
		query = query.Limit(limit)
	}
	rows := make([]model.AgriView, 0)
	if err := query.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取观点列表失败: %w", err)
	}
	return rows, nil
}

// CreateDecision 落库一条决策。
func (r *AgriRepo) CreateDecision(ctx context.Context, d *model.AgriDecision) error {
	if err := r.db.Gorm().WithContext(ctx).Create(d).Error; err != nil {
		return fmt.Errorf("写入决策失败: %w", err)
	}
	return nil
}

// GetDecision 按主键取当前用户创建的决策，不存在返回 model.ErrNotFound。
func (r *AgriRepo) GetDecision(
	ctx context.Context,
	actorID uint64,
	id uint64,
) (*model.AgriDecision, error) {
	var d model.AgriDecision
	if err := r.db.Gorm().WithContext(ctx).
		Where("created_by = ?", actorID).
		First(&d, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("读取决策失败: %w", err)
	}
	return &d, nil
}

// ListObservationsByIDs 按 ID 批量取原子观测（一页纸回溯用），结果按 ID 升序稳定返回。
func (r *AgriRepo) ListObservationsByIDs(ctx context.Context, ids []uint64) ([]model.AgriObservation, error) {
	if len(ids) == 0 {
		return []model.AgriObservation{}, nil
	}
	rows := make([]model.AgriObservation, 0, len(ids))
	if err := r.db.Gorm().WithContext(ctx).
		Where("id IN ?", ids).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("批量读取观测失败: %w", err)
	}
	return rows, nil
}
