// Package handler_test 覆盖 模型管理端与用户偏好接口的 HTTP 行为。
package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/handler"
	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// llmProviderRepo 是供应商仓储的内存实现。
type llmProviderRepo struct {
	items  map[uint64]*model.Provider
	nextID uint64
}

func newModelProviderRepo() *llmProviderRepo {
	return &llmProviderRepo{items: map[uint64]*model.Provider{}}
}

func (r *llmProviderRepo) Create(_ context.Context, p *model.Provider, _ *model.AuditLog) error {
	r.nextID++
	p.ID = r.nextID
	r.items[p.ID] = p
	return nil
}

func (r *llmProviderRepo) List(context.Context) ([]model.Provider, error) {
	items := make([]model.Provider, 0, len(r.items))
	for _, item := range r.items {
		items = append(items, *item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func (r *llmProviderRepo) NextSortOrder(context.Context) (int, error) {
	maxOrder := 0
	for _, item := range r.items {
		if item.SortOrder > maxOrder {
			maxOrder = item.SortOrder
		}
	}
	return maxOrder + 1, nil
}

func (r *llmProviderRepo) Reorder(_ context.Context, ids []uint64, _ *model.AuditLog) error {
	for i, id := range ids {
		item, ok := r.items[id]
		if !ok {
			return model.ErrNotFound
		}
		item.SortOrder = i + 1
	}
	return nil
}

func (r *llmProviderRepo) GetByID(_ context.Context, id uint64) (*model.Provider, error) {
	item, ok := r.items[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return item, nil
}

func (r *llmProviderRepo) Update(_ context.Context, id uint64, fields map[string]any, _ *model.AuditLog) error {
	item, ok := r.items[id]
	if !ok {
		return model.ErrNotFound
	}
	if enabled, ok := fields["enabled"].(bool); ok {
		item.Enabled = enabled
	}
	return nil
}

func (r *llmProviderRepo) Delete(_ context.Context, id uint64, _ *model.AuditLog) error {
	delete(r.items, id)
	return nil
}

// providerModelRepo 是模型仓储的内存实现。
type providerModelRepo struct {
	items  map[uint64]*model.ProviderModel
	nextID uint64
}

func newProviderModelRepo() *providerModelRepo {
	return &providerModelRepo{items: map[uint64]*model.ProviderModel{}}
}

func (r *providerModelRepo) Sync(_ context.Context, providerID uint64, models []model.ProviderModel, syncedAt time.Time, _ *model.AuditLog) (model.SyncModelsResult, error) {
	result := model.SyncModelsResult{SyncedAt: syncedAt}
	existing := map[string]*model.ProviderModel{}
	for _, item := range r.items {
		if item.ProviderID == providerID {
			existing[item.ModelID] = item
		}
	}
	remote := map[string]struct{}{}
	for i := range models {
		item := models[i]
		item.ProviderID = providerID
		item.SyncedAt = syncedAt
		if item.Metadata == nil {
			item.Metadata = map[string]any{}
		}
		remote[item.ModelID] = struct{}{}
		if current, ok := existing[item.ModelID]; ok {
			item.ID = current.ID
			item.Enabled = current.Enabled
			*current = item
			result.Updated++
			continue
		}
		r.nextID++
		item.ID = r.nextID
		r.items[item.ID] = &item
		result.Added++
	}
	for id, item := range r.items {
		if item.ProviderID == providerID {
			if _, ok := remote[item.ModelID]; !ok {
				delete(r.items, id)
				result.Deleted++
			}
		}
	}
	return result, nil
}

func (r *providerModelRepo) List(_ context.Context, providerID uint64, filter model.ProviderModelListFilter) ([]model.ProviderModel, int64, error) {
	items := make([]model.ProviderModel, 0, len(r.items))
	for _, item := range r.items {
		if item.ProviderID != providerID {
			continue
		}
		if filter.Enabled == "true" && !item.Enabled {
			continue
		}
		if filter.ModelType != "" && item.ModelType != filter.ModelType {
			continue
		}
		items = append(items, *item)
	}
	return items, int64(len(items)), nil
}

func (r *providerModelRepo) GetByID(_ context.Context, providerID, id uint64) (*model.ProviderModel, error) {
	item, ok := r.items[id]
	if !ok || item.ProviderID != providerID {
		return nil, model.ErrNotFound
	}
	return item, nil
}

func (r *providerModelRepo) GetByProviderAndModelID(_ context.Context, providerID uint64, modelID string) (*model.ProviderModel, error) {
	for _, item := range r.items {
		if item.ProviderID == providerID && item.ModelID == modelID {
			return item, nil
		}
	}
	return nil, model.ErrNotFound
}

func (r *providerModelRepo) SetEnabled(_ context.Context, providerID, id uint64, enabled bool, _ *model.AuditLog) error {
	item, ok := r.items[id]
	if !ok || item.ProviderID != providerID {
		return model.ErrNotFound
	}
	item.Enabled = enabled
	return nil
}

func (r *providerModelRepo) CountByProvider(_ context.Context, providerID uint64) (int64, int64, error) {
	var total, enabled int64
	for _, item := range r.items {
		if item.ProviderID == providerID {
			total++
			if item.Enabled {
				enabled++
			}
		}
	}
	return total, enabled, nil
}

func (r *providerModelRepo) ListOptions(_ context.Context, category string) ([]model.ProviderModelOption, error) {
	types := map[string]bool{}
	for _, item := range model.CategoryTypes(category) {
		types[item] = true
	}
	items := make([]model.ProviderModelOption, 0, len(r.items))
	for _, item := range r.items {
		if !item.Enabled || !types[item.ModelType] {
			continue
		}
		items = append(items, model.ProviderModelOption{
			ProviderID: item.ProviderID, ProviderName: "stub", ModelID: item.ModelID,
			DisplayName: item.DisplayName, ModelType: item.ModelType,
		})
	}
	return items, nil
}

// modelPrefRepo 是偏好仓储的内存实现。
type modelPrefRepo struct {
	items map[string]*model.UserModelPreference
}

func newModelPrefRepo() *modelPrefRepo {
	return &modelPrefRepo{items: map[string]*model.UserModelPreference{}}
}

func llmPrefKey(userID uint64, category string) string {
	return strconv.FormatUint(userID, 10) + ":" + category
}

func (r *modelPrefRepo) Get(_ context.Context, userID uint64, category string) (*model.UserModelPreference, error) {
	item, ok := r.items[llmPrefKey(userID, category)]
	if !ok {
		return nil, model.ErrNotFound
	}
	return item, nil
}

func (r *modelPrefRepo) Upsert(_ context.Context, pref *model.UserModelPreference) error {
	r.items[llmPrefKey(pref.UserID, pref.Category)] = pref
	return nil
}

func (r *modelPrefRepo) Delete(_ context.Context, userID uint64, category string) error {
	delete(r.items, llmPrefKey(userID, category))
	return nil
}

// openAIModelStub 返回一个实现 /models 与 /chat/completions 的假供应商。
func openAIModelStub(t *testing.T, ids []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			data := make([]map[string]string, 0, len(ids))
			for _, id := range ids {
				data = append(data, map[string]string{"id": id})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
		case "/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, hasTools := body["tools"]; hasTools {
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","function":{"name":"get_weather","arguments":"{\"city\":\"北京\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`))
				return
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"pong"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

// newModelProviderTestEngine 组装模型供应商测试路由，默认使用超级管理员。
func newModelProviderTestEngine(t *testing.T) (*gin.Engine, string, uint64) {
	t.Helper()
	return newModelProviderTestEngineWithRole(t, model.RoleSuperAdmin)
}

// newModelProviderTestEngineWithRole 组装模型供应商测试路由，按指定角色签发令牌。
func newModelProviderTestEngineWithRole(t *testing.T, role string) (*gin.Engine, string, uint64) {
	t.Helper()
	server := openAIModelStub(t, []string{"gpt-4o"})
	t.Cleanup(server.Close)

	providers := newModelProviderRepo()
	models := newProviderModelRepo()
	prefs := newModelPrefRepo()
	catalog, err := llm.LoadFactsCatalog("")
	if err != nil {
		t.Fatalf("加载模型目录失败: %v", err)
	}
	svc := service.NewModelProviderService(providers, models, prefs, secret.DeriveKey(authTestSecret), catalog)
	created, err := svc.Create(context.Background(), model.CreateModelProviderReq{
		Name: "stub", Protocol: "openai", BaseURL: server.URL, APIKey: "sk-test", Enabled: true,
	})
	if err != nil {
		t.Fatalf("创建供应商失败: %v", err)
	}
	h := handler.NewModelProviderHandler(svc)
	store := &stateStore{role: role, version: 1, status: model.UserStatusActive}

	engine := newEngine(func(e *gin.Engine) {
		v1 := e.Group("/api/v1")
		authed := v1.Group("", middleware.Auth(authTestSecret, "agrilysis", store))
		authed.GET("/models", h.AvailableModels)
		authed.GET("/auth/model-preference", h.GetPreference)
		authed.PUT("/auth/model-preference", h.SavePreference)
		authed.DELETE("/auth/model-preference", h.ClearPreference)

		admin := authed.Group("/admin", middleware.RequireRole(model.RoleAdmin, model.RoleSuperAdmin))
		admin.GET("/model-providers", h.List)
		admin.POST("/model-providers", h.Create)
		admin.PUT("/model-providers/order", h.Reorder)
		admin.GET("/model-providers/:id", h.Get)
		admin.PATCH("/model-providers/:id", h.Update)
		admin.DELETE("/model-providers/:id", h.Delete)
		admin.POST("/model-providers/:id/sync", h.Sync)
		admin.GET("/model-providers/:id/models", h.Models)
		admin.PATCH("/model-providers/:id/models/:modelID", h.UpdateModel)
		admin.POST("/model-providers/:id/test", h.Test)
	})
	return engine, signAs(t, 1, role, 1), created.ID
}

func TestModelProviderAdminProviderAndModels(t *testing.T) {
	engine, token, providerID := newModelProviderTestEngine(t)
	headers := map[string]string{"Authorization": "Bearer " + token}

	rec := doJSON(engine, http.MethodGet, "/api/v1/admin/model-providers", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("列表应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodGet, "/api/v1/admin/model-providers/"+strconv.FormatUint(providerID, 10), "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("详情应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
}

func TestModelProviderAdminSyncAndToggle(t *testing.T) {
	engine, token, providerID := newModelProviderTestEngine(t)
	headers := map[string]string{"Authorization": "Bearer " + token}
	base := "/api/v1/admin/model-providers/" + strconv.FormatUint(providerID, 10)

	rec := doJSON(engine, http.MethodPost, base+"/sync", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("同步应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodGet, base+"/models", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("模型列表应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			Items []model.ProviderModel `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if len(body.Data.Items) != 1 {
		t.Fatalf("应有 1 个模型，实际 %d", len(body.Data.Items))
	}
	modelRowID := body.Data.Items[0].ID

	rec = doJSON(engine, http.MethodPatch, base+"/models/"+strconv.FormatUint(modelRowID, 10), `{"enabled":true}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("开放模型应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodPatch, base+"/models/99999", `{"enabled":true}`, headers)
	if rec.Code != http.StatusConflict {
		t.Fatalf("不存在的模型应 409，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrProviderModelUnavailable.Code)
}

func TestModelProviderUserAvailableModelsAndPreference(t *testing.T) {
	engine, token, providerID := newModelProviderTestEngine(t)
	headers := map[string]string{"Authorization": "Bearer " + token}
	base := "/api/v1/admin/model-providers/" + strconv.FormatUint(providerID, 10)

	if rec := doJSON(engine, http.MethodPost, base+"/sync", "", headers); rec.Code != http.StatusOK {
		t.Fatalf("同步应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec := doJSON(engine, http.MethodGet, base+"/models", "", headers)
	var list struct {
		Data struct {
			Items []model.ProviderModel `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	rowID := list.Data.Items[0].ID
	if rec := doJSON(engine, http.MethodPatch, base+"/models/"+strconv.FormatUint(rowID, 10), `{"enabled":true}`, headers); rec.Code != http.StatusOK {
		t.Fatalf("开放模型应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(engine, http.MethodGet, "/api/v1/models?category=text", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("可用模型应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodPut, "/api/v1/auth/model-preference",
		`{"category":"text","provider_id":1,"model_id":"gpt-4o"}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存偏好应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodGet, "/api/v1/auth/model-preference?category=text", "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("读取偏好应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var pref struct {
		Data model.PreferenceView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pref); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if !pref.Data.Valid {
		t.Errorf("偏好应有效: %+v", pref.Data)
	}

	rec = doJSON(engine, http.MethodPut, "/api/v1/auth/model-preference",
		`{"category":"text","provider_id":1,"model_id":"missing-model"}`, headers)
	if rec.Code != http.StatusConflict {
		t.Fatalf("无效模型应 409，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrProviderModelUnavailable.Code)
}

func TestModelProviderAdminReorder(t *testing.T) {
	engine, token, firstID := newModelProviderTestEngine(t)
	headers := map[string]string{"Authorization": "Bearer " + token}

	rec := doJSON(engine, http.MethodPost, "/api/v1/admin/model-providers",
		`{"name":"second","protocol":"openai","base_url":"https://api.example.com/v1","api_key":"sk-test","enabled":true}`,
		headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("新增供应商应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Data model.Provider `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	secondID := created.Data.ID

	rec = doJSON(engine, http.MethodPut, "/api/v1/admin/model-providers/order",
		fmt.Sprintf(`{"ids":[%d,%d]}`, secondID, firstID), headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存顺序应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodGet, "/api/v1/admin/model-providers", "", headers)
	var list struct {
		Data []model.Provider `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if len(list.Data) != 2 || list.Data[0].ID != secondID {
		t.Fatalf("排序没有生效：%+v", list.Data)
	}

	rec = doJSON(engine, http.MethodPut, "/api/v1/admin/model-providers/order", `{"ids":"bad"}`, headers)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("格式错误应 400，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrBadRequest.Code)

	rec = doJSON(engine, http.MethodPut, "/api/v1/admin/model-providers/order", `{"ids":[99999]}`, headers)
	if rec.Code != http.StatusConflict {
		t.Fatalf("过期列表应 409，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrConflict.Code)
}

func TestModelProviderAdminRequiresRole(t *testing.T) {
	engine, userToken, _ := newModelProviderTestEngineWithRole(t, model.RoleUser)
	rec := doJSON(engine, http.MethodGet, "/api/v1/admin/model-providers", "",
		map[string]string{"Authorization": "Bearer " + userToken})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("普通用户应 403，实际 %d：%s", rec.Code, rec.Body.String())
	}
	wantBizCode(t, rec, errcode.ErrForbidden.Code)
}

func TestModelProviderAdminCreateUpdateDelete(t *testing.T) {
	engine, token, _ := newModelProviderTestEngine(t)
	headers := map[string]string{"Authorization": "Bearer " + token}

	rec := doJSON(engine, http.MethodPost, "/api/v1/admin/model-providers",
		`{"name":"second","protocol":"openai","base_url":"https://api.example.com/v1","api_key":"sk-test","enabled":true}`,
		headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("新增供应商应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var created struct {
		Data model.Provider `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if created.Data.ID == 0 {
		t.Fatalf("新增供应商未返回 ID：%s", rec.Body.String())
	}
	base := "/api/v1/admin/model-providers/" + strconv.FormatUint(created.Data.ID, 10)

	rec = doJSON(engine, http.MethodPatch, base, `{"name":"renamed"}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("修改供应商应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodDelete, base, "", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("删除供应商应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodGet, base, "", headers)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("删除后详情应 404，实际 %d：%s", rec.Code, rec.Body.String())
	}
}

func TestModelProviderAdminTest(t *testing.T) {
	engine, token, providerID := newModelProviderTestEngine(t)
	headers := map[string]string{"Authorization": "Bearer " + token}
	base := "/api/v1/admin/model-providers/" + strconv.FormatUint(providerID, 10)

	if rec := doJSON(engine, http.MethodPost, base+"/sync", "", headers); rec.Code != http.StatusOK {
		t.Fatalf("同步应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec := doJSON(engine, http.MethodGet, base+"/models", "", headers)
	var list struct {
		Data struct {
			Items []model.ProviderModel `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Data.Items) == 0 {
		t.Fatalf("模型列表不对：%v / %s", err, rec.Body.String())
	}
	rec = doJSON(engine, http.MethodPost, base+"/test", `{"model_id":"gpt-4o"}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("测试应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var result struct {
		Data model.TestResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if !result.Data.ChatOK || !result.Data.ToolOK {
		t.Errorf("测试结果不对：%+v", result.Data)
	}
}
