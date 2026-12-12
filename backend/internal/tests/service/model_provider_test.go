// Package service_test 覆盖 模型供应商、模型目录、同步、测试与用户偏好。
package service_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// fakeProviderRepo 用内存表实现供应商仓储。
type fakeProviderRepo struct {
	items  map[uint64]*model.Provider
	nextID uint64
	audits []*model.AuditLog
}

func newFakeProviderRepo() *fakeProviderRepo {
	return &fakeProviderRepo{items: map[uint64]*model.Provider{}}
}

func (f *fakeProviderRepo) Create(_ context.Context, p *model.Provider, audit *model.AuditLog) error {
	for _, item := range f.items {
		if item.Name == p.Name {
			return model.ErrConflict
		}
	}
	f.nextID++
	p.ID = f.nextID
	f.items[p.ID] = p
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

func (f *fakeProviderRepo) List(context.Context) ([]model.Provider, error) {
	items := make([]model.Provider, 0, len(f.items))
	for _, item := range f.items {
		items = append(items, *item)
	}
	// 与仓储实现一致：先按展示顺序，再按主键兜底。
	sort.Slice(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func (f *fakeProviderRepo) NextSortOrder(context.Context) (int, error) {
	maxOrder := 0
	for _, item := range f.items {
		if item.SortOrder > maxOrder {
			maxOrder = item.SortOrder
		}
	}
	return maxOrder + 1, nil
}

func (f *fakeProviderRepo) Reorder(_ context.Context, ids []uint64, audit *model.AuditLog) error {
	for i, id := range ids {
		item, ok := f.items[id]
		if !ok {
			return model.ErrNotFound
		}
		item.SortOrder = i + 1
	}
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

func (f *fakeProviderRepo) GetByID(_ context.Context, id uint64) (*model.Provider, error) {
	item, ok := f.items[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return item, nil
}

func (f *fakeProviderRepo) Update(_ context.Context, id uint64, fields map[string]any, audit *model.AuditLog) error {
	item, ok := f.items[id]
	if !ok {
		return model.ErrNotFound
	}
	if name, ok := fields["name"].(string); ok {
		item.Name = name
	}
	if protocol, ok := fields["protocol"].(string); ok {
		item.Protocol = protocol
	}
	if url, ok := fields["base_url"].(string); ok {
		item.BaseURL = url
	}
	if enabled, ok := fields["enabled"].(bool); ok {
		item.Enabled = enabled
	}
	if key, ok := fields["api_key_encrypted"].(string); ok {
		item.APIKeyEncrypted = key
	}
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

func (f *fakeProviderRepo) Delete(_ context.Context, id uint64, audit *model.AuditLog) error {
	delete(f.items, id)
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

// fakeModelRepo 用内存表实现模型仓储。
type fakeModelRepo struct {
	items  map[uint64]*model.ProviderModel
	nextID uint64
	audits []*model.AuditLog
}

func newFakeModelRepo() *fakeModelRepo {
	return &fakeModelRepo{items: map[uint64]*model.ProviderModel{}}
}

func (f *fakeModelRepo) Sync(_ context.Context, providerID uint64, models []model.ProviderModel, syncedAt time.Time, audit *model.AuditLog) (model.SyncModelsResult, error) {
	result := model.SyncModelsResult{SyncedAt: syncedAt}
	existing := map[string]*model.ProviderModel{}
	for _, item := range f.items {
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
			item.CreatedAt = current.CreatedAt
			item.Enabled = current.Enabled
			*current = item
			result.Updated++
			continue
		}
		f.nextID++
		item.ID = f.nextID
		item.Enabled = false
		f.items[item.ID] = &item
		result.Added++
	}
	for id, item := range f.items {
		if item.ProviderID != providerID {
			continue
		}
		if _, ok := remote[item.ModelID]; !ok {
			delete(f.items, id)
			result.Deleted++
		}
	}
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return result, nil
}

func (f *fakeModelRepo) List(_ context.Context, providerID uint64, filter model.ProviderModelListFilter) ([]model.ProviderModel, int64, error) {
	items := make([]model.ProviderModel, 0, len(f.items))
	for _, item := range f.items {
		if item.ProviderID != providerID {
			continue
		}
		if filter.ModelType != "" && item.ModelType != filter.ModelType {
			continue
		}
		if filter.Enabled == "true" && !item.Enabled {
			continue
		}
		if filter.Enabled == "false" && item.Enabled {
			continue
		}
		if filter.Query != "" && !strings.Contains(strings.ToLower(item.ModelID), strings.ToLower(filter.Query)) &&
			!strings.Contains(strings.ToLower(item.DisplayName), strings.ToLower(filter.Query)) {
			continue
		}
		items = append(items, *item)
	}
	total := int64(len(items))
	start := (filter.Page - 1) * filter.Size
	if start >= len(items) {
		return nil, total, nil
	}
	end := start + filter.Size
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

func (f *fakeModelRepo) GetByID(_ context.Context, providerID, id uint64) (*model.ProviderModel, error) {
	item, ok := f.items[id]
	if !ok || item.ProviderID != providerID {
		return nil, model.ErrNotFound
	}
	return item, nil
}

func (f *fakeModelRepo) GetByProviderAndModelID(_ context.Context, providerID uint64, modelID string) (*model.ProviderModel, error) {
	for _, item := range f.items {
		if item.ProviderID == providerID && item.ModelID == modelID {
			return item, nil
		}
	}
	return nil, model.ErrNotFound
}

func (f *fakeModelRepo) SetEnabled(_ context.Context, providerID, id uint64, enabled bool, audit *model.AuditLog) error {
	item, ok := f.items[id]
	if !ok || item.ProviderID != providerID {
		return model.ErrNotFound
	}
	item.Enabled = enabled
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

func (f *fakeModelRepo) CountByProvider(_ context.Context, providerID uint64) (int64, int64, error) {
	var total, enabled int64
	for _, item := range f.items {
		if item.ProviderID != providerID {
			continue
		}
		total++
		if item.Enabled {
			enabled++
		}
	}
	return total, enabled, nil
}

func (f *fakeModelRepo) ListOptions(_ context.Context, category string) ([]model.ProviderModelOption, error) {
	types := map[string]bool{}
	for _, item := range model.CategoryTypes(category) {
		types[item] = true
	}
	items := make([]model.ProviderModelOption, 0, len(f.items))
	for _, item := range f.items {
		if !item.Enabled || !types[item.ModelType] {
			continue
		}
		items = append(items, model.ProviderModelOption{
			ProviderID: item.ProviderID, ProviderName: "stub", ModelID: item.ModelID,
			DisplayName: item.DisplayName, ModelType: item.ModelType,
			SupportsVision: item.SupportsVision, SupportsTools: item.SupportsTools,
			SupportsReasoning: item.SupportsReasoning, SupportsStreaming: item.SupportsStreaming,
			SupportsJSONMode: item.SupportsJSONMode, ContextWindow: item.ContextWindow,
		})
	}
	return items, nil
}

// fakePrefRepo 用内存表实现偏好仓储。
type fakePrefRepo struct {
	items map[string]*model.UserModelPreference
}

func newFakePrefRepo() *fakePrefRepo {
	return &fakePrefRepo{items: map[string]*model.UserModelPreference{}}
}

func prefKey(userID uint64, category string) string {
	return strconv.FormatUint(userID, 10) + ":" + category
}

func (f *fakePrefRepo) Get(_ context.Context, userID uint64, category string) (*model.UserModelPreference, error) {
	item, ok := f.items[prefKey(userID, category)]
	if !ok {
		return nil, model.ErrNotFound
	}
	return item, nil
}

func (f *fakePrefRepo) Upsert(_ context.Context, pref *model.UserModelPreference) error {
	f.items[prefKey(pref.UserID, pref.Category)] = pref
	return nil
}

func (f *fakePrefRepo) Delete(_ context.Context, userID uint64, category string) error {
	delete(f.items, prefKey(userID, category))
	return nil
}

// newModelProviderService 用固定密钥与内嵌目录构造服务。
func newModelProviderService(providers *fakeProviderRepo, models *fakeModelRepo, prefs *fakePrefRepo) *service.ModelProviderService {
	catalog, err := llm.LoadFactsCatalog("")
	if err != nil {
		panic(err)
	}
	return service.NewModelProviderService(providers, models, prefs, secret.DeriveKey(testSecret), catalog)
}

// openAIStub 返回一个支持 /models 与 /chat/completions 的假供应商。
// remoteIDs 可在测试中修改，用来模拟供应商模型列表变化。
func openAIStub(t *testing.T, remoteIDs *[]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			data := make([]map[string]string, 0, len(*remoteIDs))
			for _, id := range *remoteIDs {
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

func createProvider(t *testing.T, svc *service.ModelProviderService, baseURL string) *model.Provider {
	t.Helper()
	item, err := svc.Create(context.Background(), model.CreateModelProviderReq{
		Name: "stub", Protocol: "openai", BaseURL: baseURL, APIKey: "sk-test", Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增供应商失败: %v", err)
	}
	return item
}

func TestModelProviderCreateEncryptsKey(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	item, err := svc.Create(context.Background(), model.CreateModelProviderReq{
		Name: "openai", Protocol: "openai", BaseURL: "https://api.openai.com/v1", APIKey: "sk-plain", Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	if strings.Contains(item.APIKeyEncrypted, "sk-plain") || item.APIKeyEncrypted == "" {
		t.Fatalf("密钥没有加密: %q", item.APIKeyEncrypted)
	}
	if !item.HasAPIKey {
		t.Error("应标记密钥已配置")
	}
}

// TestModelProviderUpgradeLegacyAPIKeyEncryption 校验历史 auth.secret 密文会被升级为当前数据密钥密文。
func TestModelProviderUpgradeLegacyAPIKeyEncryption(t *testing.T) {
	providers := newFakeProviderRepo()
	models := newFakeModelRepo()
	prefs := newFakePrefRepo()
	currentKey := secret.DeriveKey("current-encryption-key-0123456789abcdef")
	legacyKey := secret.DeriveKey("legacy-auth-secret-0123456789abcdef")
	legacyCipher, err := secret.Encrypt(legacyKey, "sk-legacy")
	if err != nil {
		t.Fatalf("构造历史密文失败: %v", err)
	}
	providers.items[1] = &model.Provider{
		BaseModel: model.BaseModel{ID: 1}, Name: "legacy", Protocol: "openai", BaseURL: "https://api.example.com/v1",
		APIKeyEncrypted: legacyCipher, Enabled: true,
	}

	svc := service.NewModelProviderService(providers, models, prefs, currentKey, nil)
	if err := svc.UpgradeAPIKeyEncryption(context.Background(), legacyKey); err != nil {
		t.Fatalf("升级历史密文失败: %v", err)
	}
	upgraded := providers.items[1].APIKeyEncrypted
	if upgraded == legacyCipher {
		t.Fatal("历史密文应被新数据密钥重新加密")
	}
	plain, err := secret.Decrypt(currentKey, upgraded)
	if err != nil || plain != "sk-legacy" {
		t.Fatalf("升级后密文无法用当前密钥解开: plain=%q err=%v", plain, err)
	}
}

// TestModelProviderUpgradeAPIKeyEncryptionRejectsUnknownCipher 校验不可由当前或历史密钥解开的密文会阻止升级。
func TestModelProviderUpgradeAPIKeyEncryptionRejectsUnknownCipher(t *testing.T) {
	providers := newFakeProviderRepo()
	currentKey := secret.DeriveKey("current-encryption-key-0123456789abcdef")
	legacyKey := secret.DeriveKey("legacy-auth-secret-0123456789abcdef")
	unknownCipher, err := secret.Encrypt(secret.DeriveKey("unknown-key-0123456789abcdef012345"), "sk-unknown")
	if err != nil {
		t.Fatalf("构造未知密文失败: %v", err)
	}
	providers.items[7] = &model.Provider{
		BaseModel: model.BaseModel{ID: 7}, Name: "broken", Protocol: "openai", BaseURL: "https://api.example.com/v1",
		APIKeyEncrypted: unknownCipher, Enabled: true,
	}

	svc := service.NewModelProviderService(providers, newFakeModelRepo(), newFakePrefRepo(), currentKey, nil)
	err = svc.UpgradeAPIKeyEncryption(context.Background(), legacyKey)
	if err == nil {
		t.Fatal("无法识别的历史密文必须拒绝升级，避免静默丢失 API Key")
	}
	if providers.items[7].APIKeyEncrypted != unknownCipher {
		t.Fatal("升级失败时不得覆盖原密文")
	}
}

// TestModelProviderExposesMaskedKey 校验新增、详情与列表都只回脱敏密钥，明文不出接口。
func TestModelProviderExposesMaskedKey(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	const plain = "sk-ant-api03-abcdefghijklmnop"
	created, err := svc.Create(context.Background(), model.CreateModelProviderReq{
		Name: "masked", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: plain, Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	const want = "sk-a****mnop"
	if created.APIKeyMasked != want {
		t.Fatalf("新增返回的脱敏密钥不对: %q", created.APIKeyMasked)
	}
	got, err := svc.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	if got.APIKeyMasked != want {
		t.Fatalf("详情返回的脱敏密钥不对: %q", got.APIKeyMasked)
	}
	items, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if len(items) != 1 || items[0].APIKeyMasked != want {
		t.Fatalf("列表返回的脱敏密钥不对: %+v", items)
	}
	// 接口 JSON 里不能出现完整明文。
	payload, err := json.Marshal(items)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if strings.Contains(string(payload), plain) || strings.Contains(string(payload), "abcdefghijklmnop") {
		t.Fatalf("接口 JSON 泄露了密钥: %s", payload)
	}
}

// TestModelProviderMasksShortKeyFully 校验短密钥只回等长星号，不露头尾。
func TestModelProviderMasksShortKeyFully(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	created, err := svc.Create(context.Background(), model.CreateModelProviderReq{
		Name: "short", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk-abcd", Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	got, err := svc.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	if got.APIKeyMasked != "********" {
		t.Fatalf("短密钥应整体打码: %q", got.APIKeyMasked)
	}
}

// createProviders 按给定名称依次创建供应商，返回创建结果。
func createProviders(t *testing.T, svc *service.ModelProviderService, names ...string) []*model.Provider {
	t.Helper()
	created := make([]*model.Provider, 0, len(names))
	for _, name := range names {
		item, err := svc.Create(context.Background(), model.CreateModelProviderReq{
			Name: name, Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk-test", Enabled: true,
		})
		if err != nil {
			t.Fatalf("新增供应商 %s 失败: %v", name, err)
		}
		created = append(created, item)
	}
	return created
}

// TestModelProviderCreateAppendsSortOrder 校验新增配置排在列表末尾。
func TestModelProviderCreateAppendsSortOrder(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	created := createProviders(t, svc, "a", "b", "c")
	for i, item := range created {
		if item.SortOrder != i+1 {
			t.Fatalf("新增配置的排序应为 %d，实际 %d（%s）", i+1, item.SortOrder, item.Name)
		}
	}
}

// TestModelProviderReorder 校验按请求顺序写库，列表按新顺序返回。
func TestModelProviderReorder(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	ctx := context.Background()
	created := createProviders(t, svc, "a", "b", "c")

	if err := svc.Reorder(ctx, []uint64{created[2].ID, created[0].ID, created[1].ID}); err != nil {
		t.Fatalf("调整顺序失败: %v", err)
	}
	items, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	names := make([]string, 0, len(items))
	for i, item := range items {
		names = append(names, item.Name)
		if item.SortOrder != i+1 {
			t.Errorf("排序值应连续: 第 %d 条是 %d", i, item.SortOrder)
		}
	}
	if strings.Join(names, ",") != "c,a,b" {
		t.Fatalf("列表顺序不对: %v", names)
	}
}

// TestModelProviderReorderRejectsBadInput 校验空列表、重复、缺失与未知 ID 都被拒。
func TestModelProviderReorderRejectsBadInput(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	ctx := context.Background()
	created := createProviders(t, svc, "a", "b")
	a, b := created[0].ID, created[1].ID

	cases := []struct {
		name string
		ids  []uint64
		code int
	}{
		{name: "空列表", ids: nil, code: errcode.ErrBadRequest.Code},
		{name: "重复 ID", ids: []uint64{a, b, b}, code: errcode.ErrBadRequest.Code},
		{name: "缺一条", ids: []uint64{a}, code: errcode.ErrConflict.Code},
		{name: "未知 ID", ids: []uint64{a, 999}, code: errcode.ErrConflict.Code},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantCode(t, svc.Reorder(ctx, tc.ids), tc.code)
		})
	}
}

func TestModelProviderCreateRejectsDuplicateAndBadProtocol(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	req := model.CreateModelProviderReq{Name: "x", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk", Enabled: true}
	if _, err := svc.Create(context.Background(), req); err != nil {
		t.Fatalf("首次新增失败: %v", err)
	}
	if _, err := svc.Create(context.Background(), req); err == nil {
		t.Error("重名应失败")
	}
	req.Name = "y"
	req.Protocol = "gemini"
	if _, err := svc.Create(context.Background(), req); err == nil {
		t.Error("不支持的协议应失败")
	}
}

func TestModelProviderUpdateKeepsKeyWhenEmpty(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	created, err := svc.Create(context.Background(), model.CreateModelProviderReq{
		Name: "p", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk-old", Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	empty := ""
	updated, err := svc.Update(context.Background(), created.ID, model.UpdateModelProviderReq{APIKey: &empty})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if updated.APIKeyEncrypted != created.APIKeyEncrypted {
		t.Error("空 Key 不应覆盖原密钥")
	}
}

func TestModelProviderSyncModelsAlignsAndKeepsEnabled(t *testing.T) {
	remoteIDs := []string{"gpt-4o", "other-model"}
	server := openAIStub(t, &remoteIDs)
	defer server.Close()

	providers := newFakeProviderRepo()
	models := newFakeModelRepo()
	svc := newModelProviderService(providers, models, newFakePrefRepo())
	provider := createProvider(t, svc, server.URL)

	result, err := svc.SyncModels(context.Background(), provider.ID, service.Actor{ID: 1, Name: "root", Role: model.RoleSuperAdmin})
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	if result.Added != 2 || result.Updated != 0 || result.Deleted != 0 {
		t.Errorf("首次同步结果不对: %+v", result)
	}
	if got := models.audits[len(models.audits)-1]; got.Action != model.AuditProviderSync {
		t.Fatalf("同步应写审计: %+v", got)
	}
	item, err := models.GetByProviderAndModelID(context.Background(), provider.ID, "gpt-4o")
	if err != nil {
		t.Fatalf("同步后找不到模型: %v", err)
	}
	if item.Enabled {
		t.Error("新模型应默认停用")
	}
	if item.ModelType != model.ModelTypeChat {
		t.Errorf("test-model 应识别为 chat，实际 %s", item.ModelType)
	}

	if _, err := svc.SetModelEnabled(context.Background(), provider.ID, item.ID, true, service.Actor{ID: 1, Name: "root", Role: model.RoleSuperAdmin}); err != nil {
		t.Fatalf("开放模型失败: %v", err)
	}
	if got := models.audits[len(models.audits)-1]; got.Action != model.AuditProviderModelToggle {
		t.Fatalf("模型启停应写审计: %+v", got)
	}
	remoteIDs = []string{"gpt-4o"}
	result, err = svc.SyncModels(context.Background(), provider.ID, service.Actor{ID: 1, Name: "root", Role: model.RoleSuperAdmin})
	if err != nil {
		t.Fatalf("第二次同步失败: %v", err)
	}
	if result.Deleted != 1 {
		t.Errorf("应删除 1 个下架模型，实际 %+v", result)
	}
	item, err = models.GetByProviderAndModelID(context.Background(), provider.ID, "gpt-4o")
	if err != nil {
		t.Fatalf("同步后找不到模型: %v", err)
	}
	if !item.Enabled {
		t.Error("同步不应重置已有模型的开关")
	}
}

func TestModelProviderTestReportsAllSteps(t *testing.T) {
	remoteIDs := []string{"gpt-4o", "other-model"}
	server := openAIStub(t, &remoteIDs)
	defer server.Close()

	providers := newFakeProviderRepo()
	models := newFakeModelRepo()
	svc := newModelProviderService(providers, models, newFakePrefRepo())
	provider := createProvider(t, svc, server.URL)
	if _, err := svc.SyncModels(context.Background(), provider.ID); err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	item, err := models.GetByProviderAndModelID(context.Background(), provider.ID, "gpt-4o")
	if err != nil {
		t.Fatalf("找不到模型: %v", err)
	}
	if _, err := svc.SetModelEnabled(context.Background(), provider.ID, item.ID, true); err != nil {
		t.Fatalf("开放模型失败: %v", err)
	}

	result, err := svc.Test(context.Background(), provider.ID, "")
	if err != nil {
		t.Fatalf("测试失败: %v", err)
	}
	if !result.ModelsOK || !result.ChatOK || !result.ToolOK {
		t.Errorf("三步应全部成功: %+v", result)
	}
	if result.Model != "gpt-4o" {
		t.Errorf("应选择已开放的 test-model，实际 %q", result.Model)
	}
}

func TestModelProviderListAndToggleModels(t *testing.T) {
	remoteIDs := []string{"gpt-4o", "other-model"}
	server := openAIStub(t, &remoteIDs)
	defer server.Close()

	providers := newFakeProviderRepo()
	models := newFakeModelRepo()
	svc := newModelProviderService(providers, models, newFakePrefRepo())
	provider := createProvider(t, svc, server.URL)
	if _, err := svc.SyncModels(context.Background(), provider.ID); err != nil {
		t.Fatalf("同步失败: %v", err)
	}

	list, err := svc.ListModels(context.Background(), provider.ID, model.ProviderModelListFilter{Page: 1, Size: 20})
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if list.Total != 2 {
		t.Errorf("应有 2 个模型，实际 %d", list.Total)
	}
	item := list.Items[0]
	if _, err := svc.SetModelEnabled(context.Background(), provider.ID, item.ID, true); err != nil {
		t.Fatalf("开放失败: %v", err)
	}
	filtered, err := svc.ListModels(context.Background(), provider.ID, model.ProviderModelListFilter{Page: 1, Size: 20, Enabled: "true"})
	if err != nil {
		t.Fatalf("筛选失败: %v", err)
	}
	if filtered.Total != 1 {
		t.Errorf("筛选后应为 1 个，实际 %d", filtered.Total)
	}
}

func TestModelPreferenceLifecycle(t *testing.T) {
	remoteIDs := []string{"gpt-4o"}
	server := openAIStub(t, &remoteIDs)
	defer server.Close()

	providers := newFakeProviderRepo()
	models := newFakeModelRepo()
	prefs := newFakePrefRepo()
	svc := newModelProviderService(providers, models, prefs)
	provider := createProvider(t, svc, server.URL)
	if _, err := svc.SyncModels(context.Background(), provider.ID); err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	item, err := models.GetByProviderAndModelID(context.Background(), provider.ID, "gpt-4o")
	if err != nil {
		t.Fatalf("找不到模型: %v", err)
	}

	view, err := svc.SavePreference(context.Background(), 9, model.PreferenceReq{
		Category: model.ModelCategoryText, ProviderID: provider.ID, ModelID: "gpt-4o",
	})
	if err == nil {
		t.Fatal("未开放模型不应允许保存")
	}
	wantCode(t, err, 30008)
	if view != nil {
		t.Error("失败时不应返回视图")
	}

	if _, err := svc.SetModelEnabled(context.Background(), provider.ID, item.ID, true); err != nil {
		t.Fatalf("开放失败: %v", err)
	}
	view, err = svc.SavePreference(context.Background(), 9, model.PreferenceReq{
		Category: model.ModelCategoryText, ProviderID: provider.ID, ModelID: "gpt-4o",
	})
	if err != nil {
		t.Fatalf("保存偏好失败: %v", err)
	}
	if !view.Valid || view.ModelName == "" {
		t.Errorf("偏好应有效: %+v", view)
	}

	available, err := svc.ListAvailableModels(context.Background(), model.ModelCategoryText)
	if err != nil {
		t.Fatalf("可用模型失败: %v", err)
	}
	if len(available) != 1 || available[0].ModelID != "gpt-4o" {
		t.Errorf("可用模型不对: %+v", available)
	}

	providerItem := providers.items[provider.ID]
	providerItem.Enabled = false
	invalid, err := svc.GetPreference(context.Background(), 9, model.ModelCategoryText)
	if err != nil {
		t.Fatalf("读取偏好失败: %v", err)
	}
	if invalid.Valid || invalid.Reason == "" {
		t.Errorf("供应商停用后偏好应失效: %+v", invalid)
	}
}

func TestModelProviderResolveWithoutPreference(t *testing.T) {
	svc := newModelProviderService(newFakeProviderRepo(), newFakeModelRepo(), newFakePrefRepo())
	_, _, err := svc.ResolveUserModel(context.Background(), 9, model.ModelCategoryText)
	wantCode(t, err, 30010)
}

// TestModelProviderTestFallsBackToDisabledChatModel 覆盖刚同步、模型默认停用时仍能测试供应商。
func TestModelProviderTestFallsBackToDisabledChatModel(t *testing.T) {
	remoteIDs := []string{"gpt-4o"}
	server := openAIStub(t, &remoteIDs)
	defer server.Close()

	providers := newFakeProviderRepo()
	models := newFakeModelRepo()
	svc := newModelProviderService(providers, models, newFakePrefRepo())
	provider := createProvider(t, svc, server.URL)
	if _, err := svc.SyncModels(context.Background(), provider.ID); err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	result, err := svc.Test(context.Background(), provider.ID, "")
	if err != nil {
		t.Fatalf("模型默认停用时也应能测试: %v", err)
	}
	if result.Model != "gpt-4o" || !result.ChatOK {
		t.Errorf("回退测试结果不对: %+v", result)
	}
}

func TestModelProviderWritesAudit(t *testing.T) {
	providers := newFakeProviderRepo()
	models := newFakeModelRepo()
	svc := newModelProviderService(providers, models, newFakePrefRepo())
	ctx := context.Background()
	actor := service.Actor{ID: 1, Name: "root", Role: model.RoleSuperAdmin, IP: "10.0.0.9", RequestID: "prov-1", UserAgent: "ua-prov"}

	first, err := svc.Create(ctx, model.CreateModelProviderReq{
		Name: "first", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk-test", Enabled: true,
	}, actor)
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	if len(providers.audits) != 1 {
		t.Fatalf("新增应写审计，实际 %d", len(providers.audits))
	}
	createAudit := providers.audits[0]
	if createAudit.Action != model.AuditProviderCreate || createAudit.ActorID != 1 || createAudit.RequestID != "prov-1" {
		t.Fatalf("新增审计不对: %+v", createAudit)
	}

	second, err := svc.Create(ctx, model.CreateModelProviderReq{
		Name: "second", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk-test", Enabled: true,
	}, actor)
	if err != nil {
		t.Fatalf("新增第二个失败: %v", err)
	}

	name := "renamed"
	if _, err := svc.Update(ctx, first.ID, model.UpdateModelProviderReq{Name: &name}, actor); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	updateAudit := providers.audits[len(providers.audits)-1]
	if updateAudit.Action != model.AuditProviderUpdate || !strings.Contains(updateAudit.Before, "first") || !strings.Contains(updateAudit.After, "renamed") {
		t.Fatalf("更新审计不对: %+v", updateAudit)
	}

	if err := svc.Reorder(ctx, []uint64{second.ID, first.ID}, actor); err != nil {
		t.Fatalf("排序失败: %v", err)
	}
	if got := providers.audits[len(providers.audits)-1]; got.Action != model.AuditProviderReorder {
		t.Fatalf("排序审计不对: %+v", got)
	}

	if err := svc.Delete(ctx, second.ID, actor); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	deleteAudit := providers.audits[len(providers.audits)-1]
	if deleteAudit.Action != model.AuditProviderDelete || deleteAudit.Before == "" {
		t.Fatalf("删除审计不对: %+v", deleteAudit)
	}
}
