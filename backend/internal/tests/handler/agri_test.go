// Package handler_test 用 HTTP 接口覆盖农产品决策切片：成功、参数错误与业务错误。
package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/handler"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// memAgriRepo 是 handler 测试用的内存仓储。
type memAgriRepo struct {
	latest     map[string]model.AgriObservation
	indicators []model.AgriIndicator
	views      []model.AgriView
	decisions  []model.AgriDecision
	nextObs    uint64
	nextInd    uint64
	nextView   uint64
	nextDec    uint64
}

func newMemAgriRepo() *memAgriRepo {
	return &memAgriRepo{latest: map[string]model.AgriObservation{}}
}

func (r *memAgriRepo) CreateObservation(_ context.Context, o *model.AgriObservation) error {
	r.nextObs++
	o.ID = r.nextObs
	r.latest[o.SeriesKey] = *o
	return nil
}

func (r *memAgriRepo) LatestObservationAsOf(_ context.Context, key string, asOf time.Time) (*model.AgriObservation, error) {
	o, ok := r.latest[key]
	if !ok || o.KnowledgeTime.After(asOf) {
		return nil, model.ErrNotFound
	}
	return &o, nil
}

func (r *memAgriRepo) ListObservationsAsOf(context.Context, string, time.Time, time.Time, time.Time) ([]model.AgriObservation, error) {
	return nil, nil
}

func (r *memAgriRepo) ListObservationsByIDs(_ context.Context, ids []uint64) ([]model.AgriObservation, error) {
	var rows []model.AgriObservation
	for _, obs := range r.latest {
		for _, id := range ids {
			if obs.ID == id {
				rows = append(rows, obs)
			}
		}
	}
	return rows, nil
}

func (r *memAgriRepo) CreateIndicator(_ context.Context, ind *model.AgriIndicator) error {
	r.nextInd++
	ind.ID = r.nextInd
	r.indicators = append(r.indicators, *ind)
	return nil
}

func (r *memAgriRepo) GetIndicator(_ context.Context, id uint64) (*model.AgriIndicator, error) {
	for i := range r.indicators {
		if r.indicators[i].ID == id {
			ind := r.indicators[i]
			return &ind, nil
		}
	}
	return nil, model.ErrNotFound
}

func (r *memAgriRepo) ListIndicatorsByIDs(_ context.Context, ids []uint64) ([]model.AgriIndicator, error) {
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

func (r *memAgriRepo) CreateView(_ context.Context, v *model.AgriView) error {
	r.nextView++
	v.ID = r.nextView
	r.views = append(r.views, *v)
	return nil
}

func (r *memAgriRepo) GetView(_ context.Context, actorID uint64, id uint64) (*model.AgriView, error) {
	for i := range r.views {
		if r.views[i].ID == id && r.views[i].CreatedBy == actorID {
			v := r.views[i]
			return &v, nil
		}
	}
	return nil, model.ErrNotFound
}

func (r *memAgriRepo) ListViewsByIDs(_ context.Context, actorID uint64, ids []uint64) ([]model.AgriView, error) {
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

func (r *memAgriRepo) ListViews(_ context.Context, actorID uint64, _ string, _ int) ([]model.AgriView, error) {
	var rows []model.AgriView
	for _, v := range r.views {
		if v.CreatedBy == actorID {
			rows = append(rows, v)
		}
	}
	return rows, nil
}

func (r *memAgriRepo) CreateDecision(_ context.Context, d *model.AgriDecision) error {
	r.nextDec++
	d.ID = r.nextDec
	r.decisions = append(r.decisions, *d)
	return nil
}

func (r *memAgriRepo) GetDecision(_ context.Context, actorID uint64, id uint64) (*model.AgriDecision, error) {
	for i := range r.decisions {
		if r.decisions[i].ID == id && r.decisions[i].CreatedBy == actorID {
			d := r.decisions[i]
			return &d, nil
		}
	}
	return nil, model.ErrNotFound
}

// newAgriEngine 构造仅含农产品路由的测试引擎，并注入登录用户。
func newAgriEngine(repo *memAgriRepo) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set(reqctx.UserID, uint64(7))
	})
	h := handler.NewAgriHandler(service.NewAgriService(repo))
	engine.POST("/agri/observations", h.IngestObservation)
	engine.GET("/agri/observations", h.ListObservations)
	engine.POST("/agri/indicators/region-spread", h.ComputeSpread)
	engine.POST("/agri/copilot/views/draft", h.DraftView)
	engine.POST("/agri/views", h.CreateView)
	engine.GET("/agri/views", h.ListViews)
	engine.GET("/agri/views/:id", h.GetView)
	engine.POST("/agri/decisions", h.CreateDecision)
	engine.GET("/agri/decisions/:id/one-pager", h.OnePager)
	return engine
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// doAgriJSON 发一个 JSON 请求并解析统一响应体。
func doAgriJSON(t *testing.T, engine *gin.Engine, method, path string, body any) (int, envelope) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("解析响应失败: %v body=%s", err, rec.Body.String())
	}
	return rec.Code, env
}

func TestAgriIngestHandler(t *testing.T) {
	engine := newAgriEngine(newMemAgriRepo())

	status, env := doAgriJSON(t, engine, http.MethodPost, "/agri/observations", map[string]any{
		"series_key": "corn:A", "instrument": "corn", "region": "A", "unit": "元/吨", "value": 3000,
		"business_time": time.Now().Format(time.RFC3339),
	})
	if status != http.StatusOK || env.Code != 0 {
		t.Fatalf("录入失败: status=%d env=%+v", status, env)
	}

	status, env = doAgriJSON(t, engine, http.MethodPost, "/agri/observations", map[string]any{"instrument": "corn"})
	if status != http.StatusBadRequest || env.Code != errcode.ErrAgriInvalidInput.Code {
		t.Errorf("缺字段应 400/31001，实际 status=%d code=%d", status, env.Code)
	}
}

func TestAgriSpreadAndDraftHandler(t *testing.T) {
	repo := newMemAgriRepo()
	now := time.Now().UTC()
	repo.latest["corn:A"] = model.AgriObservation{ID: 1, SeriesKey: "corn:A", Instrument: "corn", Unit: "元/吨", Value: 3000, BusinessTime: now, KnowledgeTime: now}
	repo.latest["corn:B"] = model.AgriObservation{ID: 2, SeriesKey: "corn:B", Instrument: "corn", Unit: "元/吨", Value: 2800, BusinessTime: now, KnowledgeTime: now}
	engine := newAgriEngine(repo)

	status, env := doAgriJSON(t, engine, http.MethodPost, "/agri/indicators/region-spread", map[string]any{
		"series_a": "corn:A", "series_b": "corn:B",
	})
	if status != http.StatusOK || env.Code != 0 {
		t.Fatalf("计算价差失败: status=%d env=%+v", status, env)
	}

	status, env = doAgriJSON(t, engine, http.MethodPost, "/agri/copilot/views/draft", map[string]any{
		"indicator_id": 1, "direction": "long", "natural_language": "价差走阔",
	})
	if status != http.StatusOK || env.Code != 0 {
		t.Fatalf("起草失败: status=%d env=%+v", status, env)
	}
	var view model.AgriView
	if err := json.Unmarshal(env.Data, &view); err != nil {
		t.Fatalf("解析观点失败: %v", err)
	}
	if len(view.Grounding) != 3 || view.Status != model.AgriViewStatusDraft {
		t.Errorf("起草结果不对: %+v", view)
	}
}

func TestAgriIngestAcceptsExplicitZero(t *testing.T) {
	repo := newMemAgriRepo()
	engine := newAgriEngine(repo)
	body := map[string]any{
		"series_key": "corn:A", "instrument": "corn", "region": "A", "unit": "元/吨",
		"business_time": time.Now().Format(time.RFC3339),
	}
	for _, value := range []any{nil, 0} {
		body["value"] = value
		status, env := doAgriJSON(t, engine, http.MethodPost, "/agri/observations", body)
		if value == nil && (status != http.StatusBadRequest || env.Code != errcode.ErrAgriInvalidInput.Code) {
			t.Fatalf("null 数值应返回 400/31001，实际 %d/%d", status, env.Code)
		}
		if value != nil && (status != http.StatusOK || env.Code != 0 || repo.nextObs != 1) {
			t.Fatalf("显式零值应保存，实际 %d/%d，写入 %d 条", status, env.Code, repo.nextObs)
		}
	}
}

func TestAgriCreateViewRequiresExplicitConfidence(t *testing.T) {
	repo := newMemAgriRepo()
	repo.indicators = []model.AgriIndicator{{ID: 10, Instrument: "corn"}}
	engine := newAgriEngine(repo)
	body := map[string]any{
		"instrument": "corn", "dimension": "region_spread", "direction": "long",
		"grounding": []string{"indicator:10"}, "invalidation_condition": "价差回落",
	}
	status, env := doAgriJSON(t, engine, http.MethodPost, "/agri/views", body)
	if status != http.StatusUnprocessableEntity || env.Code != errcode.ErrAgriClaimInvalid.Code || len(repo.views) != 0 {
		t.Fatalf("缺少置信度应返回 422/31006，实际 %d/%d，写入 %d 条", status, env.Code, len(repo.views))
	}
	body["confidence"] = 0
	status, env = doAgriJSON(t, engine, http.MethodPost, "/agri/views", body)
	if status != http.StatusOK || env.Code != 0 || len(repo.views) != 1 {
		t.Fatalf("显式零置信度应保存，实际 %d/%d，写入 %d 条", status, env.Code, len(repo.views))
	}
}

func TestAgriCreateViewAndDecisionHandler(t *testing.T) {
	repo := newMemAgriRepo()
	repo.indicators = []model.AgriIndicator{{ID: 10, Instrument: "corn"}}
	repo.views = []model.AgriView{{ID: 90, Status: model.AgriViewStatusActive, Instrument: "corn", CreatedBy: 7}}
	engine := newAgriEngine(repo)

	status, env := doAgriJSON(t, engine, http.MethodPost, "/agri/views", map[string]any{
		"instrument": "corn", "dimension": "region_spread", "direction": "long", "confidence": 0.7,
		"grounding": []string{""}, "invalidation_condition": "价差回落",
	})
	if status != http.StatusUnprocessableEntity || env.Code != errcode.ErrAgriClaimInvalid.Code {
		t.Errorf("空依据应 422/31006，实际 status=%d code=%d", status, env.Code)
	}

	status, env = doAgriJSON(t, engine, http.MethodPost, "/agri/views", map[string]any{
		"instrument": "corn", "dimension": "region_spread", "direction": "long", "confidence": 0.7,
		"grounding": []string{"indicator:10"}, "invalidation_condition": "价差回落",
	})
	if status != http.StatusOK || env.Code != 0 {
		t.Fatalf("合规观点应落库成功：status=%d code=%d", status, env.Code)
	}
	var view model.AgriView
	if err := json.Unmarshal(env.Data, &view); err != nil {
		t.Fatalf("解析观点失败: %v", err)
	}

	status, env = doAgriJSON(t, engine, http.MethodPost, "/agri/decisions", map[string]any{
		"decision_type": "purchase", "action": "buy", "linked_view_ids": []uint64{99},
	})
	if status != http.StatusUnprocessableEntity || env.Code != errcode.ErrAgriDecisionViewMissing.Code {
		t.Errorf("观点不存在应 422/31007，实际 status=%d code=%d", status, env.Code)
	}

	status, env = doAgriJSON(t, engine, http.MethodPost, "/agri/decisions", map[string]any{
		"decision_type": "purchase", "action": "buy", "linked_view_ids": []uint64{view.ID},
	})
	if status != http.StatusOK || env.Code != 0 {
		t.Fatalf("合规决策应创建成功：status=%d code=%d", status, env.Code)
	}
	var decision model.AgriDecision
	if err := json.Unmarshal(env.Data, &decision); err != nil {
		t.Fatalf("解析决策失败: %v", err)
	}

	status, env = doAgriJSON(t, engine, http.MethodGet, fmt.Sprintf("/agri/decisions/%d/one-pager", decision.ID), nil)
	if status != http.StatusOK || env.Code != 0 {
		t.Errorf("一页纸应生成成功：status=%d code=%d", status, env.Code)
	}
}

func TestAgriOnePagerHandlerNotFound(t *testing.T) {
	engine := newAgriEngine(newMemAgriRepo())
	status, env := doAgriJSON(t, engine, http.MethodGet, "/agri/decisions/999/one-pager", nil)
	if status != http.StatusNotFound || env.Code != errcode.ErrAgriDecisionNotFound.Code {
		t.Errorf("决策不存在应 404/31005，实际 status=%d code=%d", status, env.Code)
	}
}

func TestAgriListHandlers(t *testing.T) {
	repo := newMemAgriRepo()
	repo.views = []model.AgriView{{ID: 1, Status: model.AgriViewStatusActive, CreatedBy: 7}}
	engine := newAgriEngine(repo)

	// GET /agri/observations：缺序列、非法时间、空结果都走统一响应。
	status, env := doAgriJSON(t, engine, http.MethodGet, "/agri/observations", nil)
	if status != http.StatusBadRequest || env.Code != errcode.ErrAgriInvalidInput.Code {
		t.Errorf("缺 series_key 应 400/31001，实际 status=%d code=%d", status, env.Code)
	}
	status, env = doAgriJSON(t, engine, http.MethodGet, "/agri/observations?series_key=corn:A&from=bad", nil)
	if status != http.StatusBadRequest || env.Code != errcode.ErrAgriInvalidInput.Code {
		t.Errorf("非法 from 应 400/31001，实际 status=%d code=%d", status, env.Code)
	}
	status, env = doAgriJSON(t, engine, http.MethodGet, "/agri/observations?series_key=corn:A", nil)
	if status != http.StatusOK || env.Code != 0 {
		t.Fatalf("合法观测查询失败：status=%d code=%d", status, env.Code)
	}
	var observations struct {
		Items []model.AgriObservation `json:"items"`
	}
	if err := json.Unmarshal(env.Data, &observations); err != nil {
		t.Fatalf("解析观测列表失败: %v", err)
	}
	if observations.Items == nil || len(observations.Items) != 0 {
		t.Errorf("空观测列表应是 [] 而不是 null，实际 %s", string(env.Data))
	}

	// GET /agri/views + /agri/views/:id
	status, env = doAgriJSON(t, engine, http.MethodGet, "/agri/views", nil)
	if status != http.StatusOK || env.Code != 0 {
		t.Fatalf("观点列表查询失败：status=%d code=%d", status, env.Code)
	}
	var views struct {
		Items []model.AgriView `json:"items"`
	}
	if err := json.Unmarshal(env.Data, &views); err != nil {
		t.Fatalf("解析观点列表失败: %v", err)
	}
	if len(views.Items) != 1 || views.Items[0].ID != 1 {
		t.Errorf("用户 7 应看到自己的 1 条观点，实际 %+v", views.Items)
	}

	status, env = doAgriJSON(t, engine, http.MethodGet, "/agri/views/1", nil)
	if status != http.StatusOK || env.Code != 0 {
		t.Errorf("本人观点应 200，实际 status=%d code=%d", status, env.Code)
	}
	status, env = doAgriJSON(t, engine, http.MethodGet, "/agri/views/999", nil)
	if status != http.StatusNotFound || env.Code != errcode.ErrAgriViewNotFound.Code {
		t.Errorf("不存在观点应 404/31004，实际 status=%d code=%d", status, env.Code)
	}
}
