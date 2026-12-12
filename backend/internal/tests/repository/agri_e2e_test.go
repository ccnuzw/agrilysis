// Package repository_test 的端到端用例：用真实 PostgreSQL 跑通切片并把血缘回溯到原子观测。
package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// TestAgriSliceEndToEnd 覆盖 Observation → Indicator → View → Decision → 一页纸，
// 断言一页纸能把观点回溯到指标与两条原子观测（可复现、可回溯）。
func TestAgriSliceEndToEnd(t *testing.T) {
	repo := newAgriRepo(t)
	svc := service.NewAgriService(repo)
	ctx := context.Background()
	now := time.Now().UTC()

	if _, err := svc.IngestObservation(ctx, model.AgriIngestReq{
		SeriesKey: "corn:A", Instrument: "corn", Region: "A", Unit: "元/吨", Value: new(3000.0), BusinessTime: now,
	}, 7); err != nil {
		t.Fatalf("录入 A 失败: %v", err)
	}
	if _, err := svc.IngestObservation(ctx, model.AgriIngestReq{
		SeriesKey: "corn:B", Instrument: "corn", Region: "B", Unit: "元/吨", Value: new(2800.0), BusinessTime: now,
	}, 7); err != nil {
		t.Fatalf("录入 B 失败: %v", err)
	}

	ind, err := svc.ComputeRegionSpread(ctx, model.AgriSpreadReq{SeriesA: "corn:A", SeriesB: "corn:B"}, 7)
	if err != nil {
		t.Fatalf("计算价差失败: %v", err)
	}
	if ind.Value != 200 {
		t.Fatalf("价差应为 200，实际 %v", ind.Value)
	}

	view, err := svc.DraftView(ctx, model.AgriDraftReq{IndicatorID: ind.ID, Direction: model.AgriDirectionLong})
	if err != nil {
		t.Fatalf("起草失败: %v", err)
	}
	persisted, err := svc.CreateView(ctx, model.AgriCreateViewReq{
		Instrument: view.Instrument, Dimension: view.Dimension, Direction: view.Direction,
		WindowStart: view.WindowStart, WindowEnd: view.WindowEnd, Confidence: &view.Confidence,
		Grounding: view.Grounding, InvalidationCondition: view.InvalidationCondition, AuthorType: model.AgriAuthorAI,
	}, 7)
	if err != nil {
		t.Fatalf("落库观点失败: %v", err)
	}

	decision, err := svc.CreateDecision(ctx, model.AgriCreateDecisionReq{
		DecisionType: model.AgriDecisionPurchase, Action: model.AgriActionBuy, LinkedViewIDs: []uint64{persisted.ID},
		Size: 100, Unit: "吨",
	}, 7)
	if err != nil {
		t.Fatalf("创建决策失败: %v", err)
	}

	pager, err := svc.OnePager(ctx, 7, decision.ID)
	if err != nil {
		t.Fatalf("生成一页纸失败: %v", err)
	}
	if len(pager.Views) != 1 {
		t.Fatalf("一页纸应含 1 条观点，实际 %d", len(pager.Views))
	}
	lineage := pager.Views[0]
	if len(lineage.Indicators) != 1 || lineage.Indicators[0].ID != ind.ID {
		t.Fatalf("观点应回溯到指标 %d，实际 %+v", ind.ID, lineage.Indicators)
	}
	if len(lineage.Observations) != 2 {
		t.Fatalf("观点应回溯到 2 条原子观测，实际 %+v", lineage.Observations)
	}
	values := map[float64]bool{}
	for _, obs := range lineage.Observations {
		values[obs.Value] = true
	}
	if !values[3000] || !values[2800] {
		t.Errorf("原子观测值应为 3000 与 2800，实际 %+v", lineage.Observations)
	}

	// 归属隔离：观点/决策是用户数据，另一个用户既看不到也引用不到。
	assertAgriOwnership(t, ctx, svc, view, *persisted, decision.ID)
}

// assertAgriOwnership 校验 created_by 过滤在真实 SQL 上生效。
func assertAgriOwnership(
	t *testing.T,
	ctx context.Context,
	svc *service.AgriService,
	template *model.AgriView,
	own model.AgriView,
	decisionID uint64,
) {
	t.Helper()
	other, err := svc.CreateView(ctx, model.AgriCreateViewReq{
		Instrument: template.Instrument, Dimension: template.Dimension, Direction: template.Direction,
		WindowStart: template.WindowStart, WindowEnd: template.WindowEnd, Confidence: &template.Confidence,
		Grounding: template.Grounding, InvalidationCondition: template.InvalidationCondition, AuthorType: model.AgriAuthorHuman,
	}, 8)
	if err != nil {
		t.Fatalf("另一用户落库观点失败: %v", err)
	}
	ownViews, err := svc.ListViews(ctx, 7, "", 50)
	if err != nil {
		t.Fatalf("读取观点列表失败: %v", err)
	}
	if len(ownViews) != 1 || ownViews[0].ID != own.ID {
		t.Errorf("用户 7 只应看到自己的 1 条观点，实际 %+v", ownViews)
	}
	if _, err := svc.GetView(ctx, 7, own.ID); err != nil {
		t.Errorf("本人观点应可读: %v", err)
	}
	if _, err := svc.GetView(ctx, 8, own.ID); errCode(err) != errcode.ErrAgriViewNotFound.Code {
		t.Errorf("读取他人观点应报 31004，实际 %v", err)
	}
	if _, err := svc.CreateDecision(ctx, model.AgriCreateDecisionReq{
		DecisionType: model.AgriDecisionPurchase, Action: model.AgriActionBuy, LinkedViewIDs: []uint64{other.ID},
	}, 7); errCode(err) != errcode.ErrAgriDecisionViewMissing.Code {
		t.Errorf("引用他人观点应报 31007，实际 %v", err)
	}
	if _, err := svc.OnePager(ctx, 8, decisionID); errCode(err) != errcode.ErrAgriDecisionNotFound.Code {
		t.Errorf("读取他人决策应报 31005，实际 %v", err)
	}
}

// errCode 取业务错误码，非业务错误返回 0。
func errCode(err error) int {
	var e *errcode.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}
