// Package service_test 用内存仓储覆盖农产品决策切片的业务规则。
package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// fakeAgriRepo 用内存实现 service.AgriRepository，只服务单测。
type fakeAgriRepo struct {
	observations []model.AgriObservation
	latest       map[string]model.AgriObservation
	indicators   []model.AgriIndicator
	views        []model.AgriView
	decisions    []model.AgriDecision
	listLimit    int
	listTo       time.Time
	nextObs      uint64
	nextInd      uint64
	nextView     uint64
	nextDec      uint64
}

func newFakeAgriRepo() *fakeAgriRepo {
	return &fakeAgriRepo{latest: map[string]model.AgriObservation{}}
}

func (r *fakeAgriRepo) CreateObservation(_ context.Context, o *model.AgriObservation) error {
	r.nextObs++
	o.ID = r.nextObs
	r.observations = append(r.observations, *o)
	r.latest[o.SeriesKey] = *o
	return nil
}

func (r *fakeAgriRepo) LatestObservationAsOf(_ context.Context, seriesKey string, asOf time.Time) (*model.AgriObservation, error) {
	obs, ok := r.latest[seriesKey]
	if !ok || obs.KnowledgeTime.After(asOf) {
		return nil, model.ErrNotFound
	}
	return &obs, nil
}

func (r *fakeAgriRepo) ListObservationsAsOf(_ context.Context, seriesKey string, _, to, _ time.Time) ([]model.AgriObservation, error) {
	r.listTo = to
	var rows []model.AgriObservation
	for _, o := range r.observations {
		if o.SeriesKey == seriesKey {
			rows = append(rows, o)
		}
	}
	return rows, nil
}

func (r *fakeAgriRepo) ListObservationsByIDs(_ context.Context, ids []uint64) ([]model.AgriObservation, error) {
	var rows []model.AgriObservation
	for _, o := range r.observations {
		for _, id := range ids {
			if o.ID == id {
				rows = append(rows, o)
			}
		}
	}
	return rows, nil
}

func (r *fakeAgriRepo) CreateIndicator(_ context.Context, ind *model.AgriIndicator) error {
	r.nextInd++
	ind.ID = r.nextInd
	r.indicators = append(r.indicators, *ind)
	return nil
}

func (r *fakeAgriRepo) GetIndicator(_ context.Context, id uint64) (*model.AgriIndicator, error) {
	for i := range r.indicators {
		if r.indicators[i].ID == id {
			ind := r.indicators[i]
			return &ind, nil
		}
	}
	return nil, model.ErrNotFound
}

func (r *fakeAgriRepo) ListIndicatorsByIDs(_ context.Context, ids []uint64) ([]model.AgriIndicator, error) {
	var rows []model.AgriIndicator
	for _, ind := range r.indicators {
		for _, id := range ids {
			if ind.ID == id {
				rows = append(rows, ind)
			}
		}
	}
	return rows, nil
}

func (r *fakeAgriRepo) CreateView(_ context.Context, v *model.AgriView) error {
	r.nextView++
	v.ID = r.nextView
	r.views = append(r.views, *v)
	return nil
}

func (r *fakeAgriRepo) GetView(_ context.Context, actorID uint64, id uint64) (*model.AgriView, error) {
	for i := range r.views {
		if r.views[i].ID == id && r.views[i].CreatedBy == actorID {
			v := r.views[i]
			return &v, nil
		}
	}
	return nil, model.ErrNotFound
}

func (r *fakeAgriRepo) ListViewsByIDs(_ context.Context, actorID uint64, ids []uint64) ([]model.AgriView, error) {
	var rows []model.AgriView
	for _, v := range r.views {
		if v.CreatedBy != actorID {
			continue
		}
		for _, id := range ids {
			if v.ID == id {
				rows = append(rows, v)
			}
		}
	}
	return rows, nil
}

func (r *fakeAgriRepo) ListViews(_ context.Context, actorID uint64, _ string, limit int) ([]model.AgriView, error) {
	r.listLimit = limit
	var rows []model.AgriView
	for _, v := range r.views {
		if v.CreatedBy == actorID {
			rows = append(rows, v)
		}
	}
	return rows, nil
}

func (r *fakeAgriRepo) CreateDecision(_ context.Context, d *model.AgriDecision) error {
	r.nextDec++
	d.ID = r.nextDec
	r.decisions = append(r.decisions, *d)
	return nil
}

func (r *fakeAgriRepo) GetDecision(_ context.Context, actorID uint64, id uint64) (*model.AgriDecision, error) {
	for i := range r.decisions {
		if r.decisions[i].ID == id && r.decisions[i].CreatedBy == actorID {
			d := r.decisions[i]
			return &d, nil
		}
	}
	return nil, model.ErrNotFound
}

func errCode(err error) int {
	var e *errcode.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

func TestIngestObservation(t *testing.T) {
	ctx := context.Background()
	svc := service.NewAgriService(newFakeAgriRepo())

	_, err := svc.IngestObservation(ctx, model.AgriIngestReq{Instrument: "corn"}, 7)
	if errCode(err) != errcode.ErrAgriInvalidInput.Code {
		t.Fatalf("缺字段应报参数错误，实际 %v", err)
	}

	_, err = svc.IngestObservation(ctx, model.AgriIngestReq{
		SeriesKey: "corn:shandong", Instrument: "corn", Region: "shandong", Unit: "元/吨", Value: new(3000.0),
	}, 7)
	if errCode(err) != errcode.ErrAgriInvalidInput.Code {
		t.Fatalf("缺业务时间应报参数错误，实际 %v", err)
	}

	_, err = svc.IngestObservation(ctx, model.AgriIngestReq{
		SeriesKey: "corn:shandong", Instrument: "corn", Region: "shandong", Unit: "元/吨",
		Value: new(3000.0), BusinessTime: time.Now().Add(48 * time.Hour),
	}, 7)
	if errCode(err) != errcode.ErrAgriInvalidInput.Code {
		t.Fatalf("明显未来的业务时间应报参数错误，实际 %v", err)
	}

	obs, err := svc.IngestObservation(ctx, model.AgriIngestReq{
		SeriesKey: "corn:shandong", Instrument: "corn", Region: "shandong", Unit: "元/吨",
		Value: new(3000.0), BusinessTime: time.Now(),
	}, 7)
	if err != nil {
		t.Fatalf("录入失败: %v", err)
	}
	if obs.DataMode != model.AgriDataModeImported {
		t.Errorf("空来源态应默认 imported，实际 %q", obs.DataMode)
	}
	if obs.KnowledgeTime.IsZero() || obs.CreatedBy != 7 {
		t.Errorf("knowledge_time 或 created_by 未设置: %+v", obs)
	}
}

func spreadObservation(id uint64, series, instrument, unit, mode string, businessTime time.Time, value float64) model.AgriObservation {
	return model.AgriObservation{
		ID: id, SeriesKey: series, Instrument: instrument, Unit: unit,
		DataMode: mode, Value: value, BusinessTime: businessTime, KnowledgeTime: businessTime,
	}
}

func TestComputeRegionSpread(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	newRepo := func() *fakeAgriRepo {
		repo := newFakeAgriRepo()
		repo.latest["corn:A"] = spreadObservation(1, "corn:A", "corn", "元/吨", model.AgriDataModeImported, now, 3000)
		repo.latest["corn:B"] = spreadObservation(2, "corn:B", "corn", "元/吨", model.AgriDataModeImported, now, 2800)
		return repo
	}
	repo := newRepo()
	svc := service.NewAgriService(repo)

	ind, err := svc.ComputeRegionSpread(ctx, model.AgriSpreadReq{SeriesA: "corn:A", SeriesB: "corn:B"}, 7)
	if err != nil {
		t.Fatalf("计算价差失败: %v", err)
	}
	if ind.Value != 200 {
		t.Errorf("价差应为 200，实际 %v", ind.Value)
	}
	if len(ind.InputObservationIDs) != 2 {
		t.Errorf("应带 2 个输入观测，实际 %v", ind.InputObservationIDs)
	}
	if ind.DataMode != model.AgriDataModeImported || ind.CreatedBy != 7 {
		t.Errorf("指标应记录来源态与发起者，实际 %+v", ind)
	}

	cases := []struct {
		name   string
		mutate func(*fakeAgriRepo)
		want   int
	}{
		{
			name: "缺数据",
			mutate: func(r *fakeAgriRepo) {
				delete(r.latest, "corn:B")
			},
			want: errcode.ErrAgriDataInsufficient.Code,
		},
		{
			name: "品种不一致",
			mutate: func(r *fakeAgriRepo) {
				r.latest["corn:B"] = spreadObservation(2, "corn:B", "wheat", "元/吨", model.AgriDataModeImported, now, 2800)
			},
			want: errcode.ErrAgriInvalidInput.Code,
		},
		{
			name: "单位不一致",
			mutate: func(r *fakeAgriRepo) {
				r.latest["corn:B"] = spreadObservation(2, "corn:B", "corn", "元/斤", model.AgriDataModeImported, now, 2800)
			},
			want: errcode.ErrAgriInvalidInput.Code,
		},
		{
			name: "来源态混算",
			mutate: func(r *fakeAgriRepo) {
				r.latest["corn:B"] = spreadObservation(2, "corn:B", "corn", "元/吨", model.AgriDataModeSimulated, now, 2800)
			},
			want: errcode.ErrAgriInvalidInput.Code,
		},
		{
			name: "不在同一交易日",
			mutate: func(r *fakeAgriRepo) {
				r.latest["corn:B"] = spreadObservation(2, "corn:B", "corn", "元/吨", model.AgriDataModeImported, now.AddDate(0, 0, -1), 2800)
			},
			want: errcode.ErrAgriDataInsufficient.Code,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo()
			tc.mutate(r)
			_, err := service.NewAgriService(r).ComputeRegionSpread(ctx, model.AgriSpreadReq{
				SeriesA: "corn:A", SeriesB: "corn:B",
			}, 7)
			if errCode(err) != tc.want {
				t.Errorf("期望错误码 %d，实际 %v", tc.want, err)
			}
		})
	}
}

func TestDraftViewAssemblesGrounding(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	repo.indicators = []model.AgriIndicator{{
		ID: 1, Instrument: "corn", BusinessTime: time.Now().UTC(), InputObservationIDs: []uint64{10, 11},
	}}
	svc := service.NewAgriService(repo)

	view, err := svc.DraftView(ctx, model.AgriDraftReq{IndicatorID: 1, Direction: model.AgriDirectionLong})
	if err != nil {
		t.Fatalf("起草失败: %v", err)
	}
	if view.AuthorType != model.AgriAuthorAI || view.Status != model.AgriViewStatusDraft {
		t.Errorf("起草应为 ai/draft，实际 %s/%s", view.AuthorType, view.Status)
	}
	want := []string{"indicator:1", "observation:10", "observation:11"}
	if len(view.Grounding) != len(want) {
		t.Fatalf("grounding 数量不对: %v", view.Grounding)
	}
	for i, ref := range want {
		if view.Grounding[i] != ref {
			t.Errorf("grounding[%d] = %q，期望 %q", i, view.Grounding[i], ref)
		}
	}
	if view.Confidence != defaultDraftConfidenceForTest() {
		t.Errorf("默认置信度不对: %v", view.Confidence)
	}
	if view.ID != 0 {
		t.Errorf("草稿不应落库（ID 应为 0），实际 %d", view.ID)
	}

	_, err = svc.DraftView(ctx, model.AgriDraftReq{IndicatorID: 999, Direction: model.AgriDirectionLong})
	if errCode(err) != errcode.ErrAgriIndicatorNotFound.Code {
		t.Errorf("指标不存在应报 31003，实际 %v", err)
	}
}

// defaultDraftConfidenceForTest 与 service 内部默认值保持一致（0.6）。
func defaultDraftConfidenceForTest() float64 { return 0.6 }

func TestCreateViewRejectsMissingElements(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	repo.indicators = []model.AgriIndicator{{ID: 1, Instrument: "corn"}}
	svc := service.NewAgriService(repo)

	_, err := svc.CreateView(ctx, model.AgriCreateViewReq{
		Instrument: "corn", Dimension: "region_spread", Direction: model.AgriDirectionLong,
		Confidence: new(0.7), Grounding: nil, InvalidationCondition: "x",
	}, 7)
	if errCode(err) != errcode.ErrAgriClaimInvalid.Code {
		t.Errorf("缺依据应报观点要素不全 31006，实际 %v", err)
	}

	badGroundings := []string{"indicator-1", "indicator:0", "position:1", "indicator:999", "observation:999"}
	for _, ref := range badGroundings {
		_, err := svc.CreateView(ctx, model.AgriCreateViewReq{
			Instrument: "corn", Dimension: "region_spread", Direction: model.AgriDirectionLong,
			Confidence: new(0.7), Grounding: []string{ref}, InvalidationCondition: "价差回落",
		}, 7)
		if errCode(err) != errcode.ErrAgriClaimInvalid.Code {
			t.Errorf("依据 %q 应报 31006，实际 %v", ref, err)
		}
	}

	ok, err := svc.CreateView(ctx, model.AgriCreateViewReq{
		Instrument: "corn", Dimension: "region_spread", Direction: model.AgriDirectionLong,
		Confidence: new(0.7), Grounding: []string{"indicator:1"}, InvalidationCondition: "价差回落",
	}, 7)
	if err != nil {
		t.Fatalf("合规观点应落库成功: %v", err)
	}
	if ok.Status != model.AgriViewStatusActive || ok.ID == 0 {
		t.Errorf("落库观点应为 active 且有 ID，实际 %+v", ok)
	}
	if ok.CreatedBy != 7 {
		t.Errorf("观点应记录创建者，实际 %d", ok.CreatedBy)
	}
}

func TestCreateDecisionRequiresActiveView(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	repo.views = []model.AgriView{
		{ID: 1, Status: model.AgriViewStatusActive, Instrument: "corn", CreatedBy: 7},
		{ID: 2, Status: model.AgriViewStatusExpired, Instrument: "corn", CreatedBy: 7},
		{ID: 3, Status: model.AgriViewStatusActive, Instrument: "corn", CreatedBy: 8},
	}
	svc := service.NewAgriService(repo)

	cases := []struct {
		name string
		ids  []uint64
	}{
		{name: "观点不存在", ids: []uint64{99}},
		{name: "只有过期观点", ids: []uint64{2}},
		{name: "他人观点不可用", ids: []uint64{3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateDecision(ctx, model.AgriCreateDecisionReq{
				DecisionType: model.AgriDecisionPurchase, Action: model.AgriActionBuy, LinkedViewIDs: tc.ids,
			}, 7)
			if errCode(err) != errcode.ErrAgriDecisionViewMissing.Code {
				t.Errorf("应报 31007，实际 %v", err)
			}
		})
	}

	decision, err := svc.CreateDecision(ctx, model.AgriCreateDecisionReq{
		DecisionType: model.AgriDecisionPurchase, Action: model.AgriActionBuy, LinkedViewIDs: []uint64{1}, Size: 100, Unit: "吨",
	}, 7)
	if err != nil {
		t.Fatalf("创建决策失败: %v", err)
	}
	if decision.Status != model.AgriDecisionProposed || decision.ID == 0 || decision.CreatedBy != 7 {
		t.Errorf("决策应为 proposed、有 ID 且记录创建者，实际 %+v", decision)
	}
}

func TestOnePagerLineage(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	repo.observations = []model.AgriObservation{{ID: 10, SeriesKey: "corn:A", Value: 3000}, {ID: 11, SeriesKey: "corn:B", Value: 2800}}
	repo.indicators = []model.AgriIndicator{{ID: 1, InputObservationIDs: []uint64{10, 11}, Value: 200}}
	repo.views = []model.AgriView{{
		ID: 1, Status: model.AgriViewStatusActive, CreatedBy: 7,
		Grounding: []string{"indicator:1", "observation:10", "observation:11"},
	}}
	repo.decisions = []model.AgriDecision{{
		ID: 1, LinkedViewIDs: []uint64{1}, DecisionType: model.AgriDecisionPurchase, CreatedBy: 7,
	}}
	svc := service.NewAgriService(repo)

	pager, err := svc.OnePager(ctx, 7, 1)
	if err != nil {
		t.Fatalf("生成一页纸失败: %v", err)
	}
	if pager.Decision.ID != 1 || len(pager.Views) != 1 {
		t.Fatalf("一页纸结构不对: %+v", pager)
	}
	lineage := pager.Views[0]
	if len(lineage.Indicators) != 1 || lineage.Indicators[0].ID != 1 {
		t.Errorf("观点应回溯到 1 个指标，实际 %+v", lineage.Indicators)
	}
	if len(lineage.Observations) != 2 {
		t.Errorf("观点应回溯到 2 个原子观测，实际 %+v", lineage.Observations)
	}

	_, err = svc.OnePager(ctx, 7, 999)
	if errCode(err) != errcode.ErrAgriDecisionNotFound.Code {
		t.Errorf("决策不存在应报 31005，实际 %v", err)
	}
	_, err = svc.OnePager(ctx, 8, 1)
	if errCode(err) != errcode.ErrAgriDecisionNotFound.Code {
		t.Errorf("他人决策应报 31005，实际 %v", err)
	}
}

func TestCreateViewRejectsInvalidFields(t *testing.T) {
	ctx := context.Background()
	svc := service.NewAgriService(newFakeAgriRepo())
	base := model.AgriCreateViewReq{
		Instrument: "corn", Dimension: "region_spread", Direction: model.AgriDirectionLong,
		Confidence: new(0.7), Grounding: []string{"indicator:1"}, InvalidationCondition: "价差回落",
	}
	now := time.Now().UTC()
	cases := []struct {
		name   string
		mutate func(*model.AgriCreateViewReq)
	}{
		{name: "方向非法", mutate: func(r *model.AgriCreateViewReq) { r.Direction = "up" }},
		{name: "置信度上界", mutate: func(r *model.AgriCreateViewReq) { r.Confidence = new(1.1) }},
		{name: "置信度为负", mutate: func(r *model.AgriCreateViewReq) { r.Confidence = new(-0.1) }},
		{name: "作者非法", mutate: func(r *model.AgriCreateViewReq) { r.AuthorType = "robot" }},
		{
			name: "时间窗倒置",
			mutate: func(r *model.AgriCreateViewReq) {
				r.WindowStart = now.Add(time.Hour)
				r.WindowEnd = now
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base
			tc.mutate(&req)
			_, err := svc.CreateView(ctx, req, 7)
			if errCode(err) != errcode.ErrAgriInvalidInput.Code {
				t.Errorf("应报 31001，实际 %v", err)
			}
		})
	}
}

func TestCreateDecisionValidatesAndDedupes(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	repo.views = []model.AgriView{{ID: 1, Status: model.AgriViewStatusActive, CreatedBy: 7}}
	svc := service.NewAgriService(repo)
	base := model.AgriCreateDecisionReq{
		DecisionType: model.AgriDecisionPurchase, Action: model.AgriActionBuy,
		LinkedViewIDs: []uint64{1}, Size: 100, Unit: "吨",
	}
	cases := []struct {
		name   string
		mutate func(*model.AgriCreateDecisionReq)
	}{
		{name: "决策类型非法", mutate: func(r *model.AgriCreateDecisionReq) { r.DecisionType = "lease" }},
		{name: "动作非法", mutate: func(r *model.AgriCreateDecisionReq) { r.Action = "fly" }},
		{name: "数量为负", mutate: func(r *model.AgriCreateDecisionReq) { r.Size = -1 }},
		{name: "数量大于零但无单位", mutate: func(r *model.AgriCreateDecisionReq) { r.Unit = " " }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base
			tc.mutate(&req)
			_, err := svc.CreateDecision(ctx, req, 7)
			if errCode(err) != errcode.ErrAgriInvalidInput.Code {
				t.Errorf("应报 31001，实际 %v", err)
			}
		})
	}

	dup := base
	dup.LinkedViewIDs = []uint64{1, 1}
	decision, err := svc.CreateDecision(ctx, dup, 7)
	if err != nil {
		t.Fatalf("重复关联观点应去重后成功: %v", err)
	}
	if len(decision.LinkedViewIDs) != 1 || decision.LinkedViewIDs[0] != 1 {
		t.Errorf("关联观点应去重为 [1]，实际 %v", decision.LinkedViewIDs)
	}
}

func TestListViewsNormalizesLimitAndEmpty(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	svc := service.NewAgriService(repo)

	rows, err := svc.ListViews(ctx, 7, "", 0)
	if err != nil {
		t.Fatalf("空列表查询失败: %v", err)
	}
	if rows == nil || len(rows) != 0 {
		t.Errorf("空列表应返回非 nil 的空切片，实际 %#v", rows)
	}
	if repo.listLimit != 50 {
		t.Errorf("limit 0 应归一为 50，实际 %d", repo.listLimit)
	}
	if _, err := svc.ListViews(ctx, 7, "", 500); err != nil {
		t.Fatalf("limit 越界查询失败: %v", err)
	}
	if repo.listLimit != 50 {
		t.Errorf("limit > 200 应归一为 50，实际 %d", repo.listLimit)
	}
	if _, err := svc.ListViews(ctx, 7, "", 10); err != nil {
		t.Fatalf("limit 正常查询失败: %v", err)
	}
	if repo.listLimit != 10 {
		t.Errorf("正常 limit 应透传 10，实际 %d", repo.listLimit)
	}
}

func TestListObservationsClampsWindowToAsOf(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	svc := service.NewAgriService(repo)
	asOf := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)

	if _, err := svc.ListObservations(ctx, "corn:A", time.Time{}, asOf.Add(24*time.Hour), asOf); err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if !repo.listTo.Equal(asOf) {
		t.Errorf("to 应被收敛到 asOf，实际 %s", repo.listTo)
	}
}

func TestGetViewOwnership(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	repo.views = []model.AgriView{{ID: 1, Status: model.AgriViewStatusActive, CreatedBy: 7}}
	svc := service.NewAgriService(repo)

	if view, err := svc.GetView(ctx, 7, 1); err != nil || view.ID != 1 {
		t.Fatalf("本人观点应可读: view=%+v err=%v", view, err)
	}
	if _, err := svc.GetView(ctx, 8, 1); errCode(err) != errcode.ErrAgriViewNotFound.Code {
		t.Errorf("他人观点应报 31004，实际 %v", err)
	}
	if _, err := svc.GetView(ctx, 7, 999); errCode(err) != errcode.ErrAgriViewNotFound.Code {
		t.Errorf("不存在观点应报 31004，实际 %v", err)
	}
}

func TestOnePagerPreservesLinkedViewOrder(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAgriRepo()
	repo.views = []model.AgriView{
		{ID: 1, Status: model.AgriViewStatusActive, CreatedBy: 7},
		{ID: 2, Status: model.AgriViewStatusActive, CreatedBy: 7},
	}
	repo.decisions = []model.AgriDecision{{
		ID: 1, LinkedViewIDs: []uint64{2, 1}, DecisionType: model.AgriDecisionPurchase, CreatedBy: 7,
	}}
	svc := service.NewAgriService(repo)

	pager, err := svc.OnePager(ctx, 7, 1)
	if err != nil {
		t.Fatalf("生成一页纸失败: %v", err)
	}
	if len(pager.Views) != 2 || pager.Views[0].View.ID != 2 || pager.Views[1].View.ID != 1 {
		t.Errorf("观点应按 linked_view_ids 顺序 [2,1] 返回，实际 %+v", pager.Views)
	}
}
