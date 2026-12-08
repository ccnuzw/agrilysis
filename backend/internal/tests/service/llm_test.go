// Package service_test 覆盖 LLM 供应商配置、加密、模型列表与连通性测试。
package service_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// fakeLLMRepo 用内存表实现供应商仓储。
type fakeLLMRepo struct {
	items  map[uint64]*model.LLMProvider
	nextID uint64
}

func newFakeLLMRepo() *fakeLLMRepo {
	return &fakeLLMRepo{items: map[uint64]*model.LLMProvider{}}
}

func (f *fakeLLMRepo) Create(_ context.Context, p *model.LLMProvider) error {
	for _, item := range f.items {
		if item.Name == p.Name {
			return model.ErrConflict
		}
	}
	f.nextID++
	p.ID = f.nextID
	f.items[p.ID] = p
	return nil
}

func (f *fakeLLMRepo) List(context.Context) ([]model.LLMProvider, error) {
	items := make([]model.LLMProvider, 0, len(f.items))
	for _, item := range f.items {
		items = append(items, *item)
	}
	return items, nil
}

func (f *fakeLLMRepo) GetByID(_ context.Context, id uint64) (*model.LLMProvider, error) {
	item, ok := f.items[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return item, nil
}

func (f *fakeLLMRepo) Update(_ context.Context, id uint64, fields map[string]any) error {
	item, ok := f.items[id]
	if !ok {
		return model.ErrNotFound
	}
	if name, ok := fields["name"].(string); ok {
		item.Name = name
	}
	if url, ok := fields["base_url"].(string); ok {
		item.BaseURL = url
	}
	if modelName, ok := fields["default_model"].(string); ok {
		item.DefaultModel = modelName
	}
	if enabled, ok := fields["enabled"].(bool); ok {
		item.Enabled = enabled
	}
	if key, ok := fields["api_key_encrypted"].(string); ok {
		item.APIKeyEncrypted = key
	}
	return nil
}

func (f *fakeLLMRepo) Delete(_ context.Context, id uint64) error {
	delete(f.items, id)
	return nil
}

// newLLMService 用固定密钥构造服务。
func newLLMService(repo *fakeLLMRepo) *service.LLMService {
	return service.NewLLMService(repo, secret.DeriveKey(testSecret))
}

// openAIStub 返回一个支持 /models 与 /chat/completions 的假供应商。
func openAIStub(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"test-model"},{"id":"other-model"}]}`))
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

func TestLLMCreateEncryptsKey(t *testing.T) {
	repo := newFakeLLMRepo()
	svc := newLLMService(repo)
	item, err := svc.Create(context.Background(), model.CreateLLMProviderReq{
		Name:         "openai",
		Protocol:     "openai",
		BaseURL:      "https://api.openai.com/v1",
		APIKey:       "sk-plain",
		DefaultModel: "gpt-4o-mini",
		Enabled:      true,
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

func TestLLMCreateRejectsDuplicateAndBadProtocol(t *testing.T) {
	repo := newFakeLLMRepo()
	svc := newLLMService(repo)
	req := model.CreateLLMProviderReq{Name: "x", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk"}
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

func TestLLMUpdateKeepsKeyWhenEmpty(t *testing.T) {
	repo := newFakeLLMRepo()
	svc := newLLMService(repo)
	created, err := svc.Create(context.Background(), model.CreateLLMProviderReq{
		Name: "p", Protocol: "openai", BaseURL: "https://api.example.com/v1", APIKey: "sk-old", Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	empty := ""
	updated, err := svc.Update(context.Background(), created.ID, model.UpdateLLMProviderReq{APIKey: &empty})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if updated.APIKeyEncrypted != created.APIKeyEncrypted {
		t.Error("空 Key 不应覆盖原密钥")
	}
}

func TestLLMTestReportsAllSteps(t *testing.T) {
	server := openAIStub(t)
	defer server.Close()

	repo := newFakeLLMRepo()
	svc := newLLMService(repo)
	created, err := svc.Create(context.Background(), model.CreateLLMProviderReq{
		Name: "stub", Protocol: "openai", BaseURL: server.URL, APIKey: "sk-test", Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	result, err := svc.Test(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("测试失败: %v", err)
	}
	if !result.ModelsOK || !result.ChatOK || !result.ToolOK {
		t.Errorf("三步应全部成功: %+v", result)
	}
	if result.Model != "test-model" {
		t.Errorf("未配置默认模型时应取列表第一个，实际 %q", result.Model)
	}
}

func TestLLMListModels(t *testing.T) {
	server := openAIStub(t)
	defer server.Close()

	repo := newFakeLLMRepo()
	svc := newLLMService(repo)
	created, err := svc.Create(context.Background(), model.CreateLLMProviderReq{
		Name: "stub", Protocol: "openai", BaseURL: server.URL, APIKey: "sk-test", Enabled: true,
	})
	if err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	models, err := svc.ListModels(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("拉模型失败: %v", err)
	}
	if len(models) != 2 || models[0].ID != "test-model" {
		t.Errorf("模型列表不对: %+v", models)
	}
}
