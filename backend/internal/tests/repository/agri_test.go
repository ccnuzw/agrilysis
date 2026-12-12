// Package repository_test 用真实 PostgreSQL 覆盖农产品观测的双时间 as-of 查询语义。
package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/repository"
)

// newAgriRepo 连测试库；未配置 TEST_DATABASE_DSN 时跳过。清空四张切片表。
func newAgriRepo(t *testing.T) *repository.AgriRepo {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("未配置测试库")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	if err := db.Exec("TRUNCATE agri_observations, agri_indicators, agri_views, agri_decisions RESTART IDENTITY CASCADE").Error; err != nil {
		t.Fatalf("清空切片表失败: %v", err)
	}
	return repository.NewAgriRepo(repository.NewDB(db))
}

// TestAgriObservationAsOf 校验：同一 business_time 的修正版本按 knowledge_time 区分，as-of 只看到当时已知的版本。
func TestAgriObservationAsOf(t *testing.T) {
	repo := newAgriRepo(t)
	ctx := context.Background()

	businessTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	firstKnown := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	revisedKnown := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)

	// 同一天先报 3000，第二天修正为 3050。
	original := &model.AgriObservation{
		SeriesKey: "corn:A", Instrument: "corn", Region: "A", Unit: "元/吨", Value: 3000,
		BusinessTime: businessTime, KnowledgeTime: firstKnown, DataMode: model.AgriDataModeImported,
	}
	revised := &model.AgriObservation{
		SeriesKey: "corn:A", Instrument: "corn", Region: "A", Unit: "元/吨", Value: 3050,
		BusinessTime: businessTime, KnowledgeTime: revisedKnown, DataMode: model.AgriDataModeImported,
	}
	if err := repo.CreateObservation(ctx, original); err != nil {
		t.Fatalf("写入原始观测失败: %v", err)
	}
	if err := repo.CreateObservation(ctx, revised); err != nil {
		t.Fatalf("写入修正观测失败: %v", err)
	}

	// 截至 12-01 晚：只应知道 3000。
	before, err := repo.LatestObservationAsOf(ctx, "corn:A", firstKnown.Add(time.Hour))
	if err != nil {
		t.Fatalf("as-of 查询失败: %v", err)
	}
	if before.Value != 3000 {
		t.Errorf("修正前应看到 3000，实际 %v", before.Value)
	}

	// 截至 12-02 之后：应看到修正后的 3050。
	after, err := repo.LatestObservationAsOf(ctx, "corn:A", revisedKnown.Add(time.Hour))
	if err != nil {
		t.Fatalf("as-of 查询失败: %v", err)
	}
	if after.Value != 3050 {
		t.Errorf("修正后应看到 3050，实际 %v", after.Value)
	}

	// 列表 as-of 也应去重到每个 business_time 的最新已知版本。
	rows, err := repo.ListObservationsAsOf(ctx, "corn:A",
		businessTime.Add(-time.Hour), businessTime.Add(time.Hour), revisedKnown.Add(time.Hour))
	if err != nil {
		t.Fatalf("列表 as-of 查询失败: %v", err)
	}
	if len(rows) != 1 || rows[0].Value != 3050 {
		t.Errorf("列表 as-of 应只剩 1 条修正值 3050，实际 %+v", rows)
	}
}

// TestLatestObservationAsOfRejectsFutureBusinessTime 校验：即使未来业务时间的数据提前被系统知晓，as-of 也不能前视读取。
func TestLatestObservationAsOfRejectsFutureBusinessTime(t *testing.T) {
	repo := newAgriRepo(t)
	ctx := context.Background()
	asOf := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	current := &model.AgriObservation{
		SeriesKey: "corn:forward", Instrument: "corn", Region: "A", Unit: "元/吨", Value: 3000,
		BusinessTime: asOf.Add(-24 * time.Hour), KnowledgeTime: asOf.Add(-2 * time.Hour), DataMode: model.AgriDataModeImported,
	}
	future := &model.AgriObservation{
		SeriesKey: "corn:forward", Instrument: "corn", Region: "A", Unit: "元/吨", Value: 9999,
		BusinessTime: asOf.Add(24 * time.Hour), KnowledgeTime: asOf.Add(-time.Hour), DataMode: model.AgriDataModeImported,
	}
	if err := repo.CreateObservation(ctx, current); err != nil {
		t.Fatalf("写入当前观测失败: %v", err)
	}
	if err := repo.CreateObservation(ctx, future); err != nil {
		t.Fatalf("写入未来观测失败: %v", err)
	}

	got, err := repo.LatestObservationAsOf(ctx, "corn:forward", asOf)
	if err != nil {
		t.Fatalf("as-of 查询失败: %v", err)
	}
	if got.ID != current.ID || got.Value != current.Value {
		t.Fatalf("as-of 不得读取未来 business_time，实际 %+v", got)
	}
}
