package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
)

// LLMProviderRepository 是 LLM 供应商配置的数据能力。
type LLMProviderRepository interface {
	// Create 插入配置，名称重复返回 model.ErrConflict。
	Create(ctx context.Context, p *model.LLMProvider) error
	// List 返回全部配置。
	List(ctx context.Context) ([]model.LLMProvider, error)
	// GetByID 按主键查询配置。
	GetByID(ctx context.Context, id uint64) (*model.LLMProvider, error)
	// Update 按字段更新配置。
	Update(ctx context.Context, id uint64, fields map[string]any) error
	// Delete 删除配置。
	Delete(ctx context.Context, id uint64) error
}

// LLMService 负责供应商配置的增删改查、模型列表与连通性测试。
type LLMService struct {
	repo LLMProviderRepository
	key  []byte
}

// NewLLMService 构造 LLM 管理服务。
func NewLLMService(repo LLMProviderRepository, encryptionKey []byte) *LLMService {
	return &LLMService{repo: repo, key: encryptionKey}
}

// List 返回全部供应商配置，并标记是否已配置密钥。
func (s *LLMService) List(ctx context.Context) ([]model.LLMProvider, error) {
	items, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].HasAPIKey = items[i].APIKeyEncrypted != ""
	}
	return items, nil
}

// Create 新增供应商配置。
func (s *LLMService) Create(ctx context.Context, req model.CreateLLMProviderReq) (*model.LLMProvider, error) {
	p := &model.LLMProvider{
		Name:         strings.TrimSpace(req.Name),
		Protocol:     strings.TrimSpace(req.Protocol),
		BaseURL:      strings.TrimRight(strings.TrimSpace(req.BaseURL), "/"),
		DefaultModel: strings.TrimSpace(req.DefaultModel),
		Enabled:      req.Enabled,
	}
	if err := validateProvider(p, req.APIKey); err != nil {
		return nil, err
	}
	encrypted, err := secret.Encrypt(s.key, req.APIKey)
	if err != nil {
		return nil, errcode.ErrInternal.WithCause(err)
	}
	p.APIKeyEncrypted = encrypted
	if err := s.repo.Create(ctx, p); err != nil {
		if errors.Is(err, model.ErrConflict) {
			return nil, errcode.ErrConflict.WithMsg("供应商名称已存在")
		}
		return nil, err
	}
	p.HasAPIKey = true
	return p, nil
}

// Update 修改供应商配置；APIKey 为空表示保留原密钥。
func (s *LLMService) Update(ctx context.Context, id uint64, req model.UpdateLLMProviderReq) (*model.LLMProvider, error) {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return nil, err
	}
	fields, err := buildProviderFields(req)
	if err != nil {
		return nil, err
	}
	if req.APIKey != nil && *req.APIKey != "" {
		encrypted, err := secret.Encrypt(s.key, *req.APIKey)
		if err != nil {
			return nil, errcode.ErrInternal.WithCause(err)
		}
		fields["api_key_encrypted"] = encrypted
	}
	if len(fields) > 0 {
		if err := s.repo.Update(ctx, id, fields); err != nil {
			if errors.Is(err, model.ErrConflict) {
				return nil, errcode.ErrConflict.WithMsg("供应商名称已存在")
			}
			return nil, err
		}
	}
	updated, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	updated.HasAPIKey = updated.APIKeyEncrypted != ""
	return updated, nil
}

// buildProviderFields 校验并收集非空更新字段。
func buildProviderFields(req model.UpdateLLMProviderReq) (map[string]any, error) {
	fields := map[string]any{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len([]rune(name)) > 64 {
			return nil, errcode.ErrBadRequest.WithMsg("名称不能为空且不能超过 64 个字符")
		}
		fields["name"] = name
	}
	if req.Protocol != nil {
		if !isValidProtocol(*req.Protocol) {
			return nil, errcode.ErrBadRequest.WithMsg("协议只能是 openai 或 anthropic")
		}
		fields["protocol"] = *req.Protocol
	}
	if req.BaseURL != nil {
		base := strings.TrimRight(strings.TrimSpace(*req.BaseURL), "/")
		if err := validateBaseURL(base); err != nil {
			return nil, err
		}
		fields["base_url"] = base
	}
	if req.DefaultModel != nil {
		fields["default_model"] = strings.TrimSpace(*req.DefaultModel)
	}
	if req.Enabled != nil {
		fields["enabled"] = *req.Enabled
	}
	return fields, nil
}

// Delete 删除供应商配置。
func (s *LLMService) Delete(ctx context.Context, id uint64) error {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

// ListModels 拉取指定供应商的模型列表。
func (s *LLMService) ListModels(ctx context.Context, id uint64) ([]llm.ModelInfo, error) {
	provider, _, err := s.providerFor(ctx, id, true)
	if err != nil {
		return nil, err
	}
	return provider.ListModels(ctx)
}

// Test 依次测试模型列表、基础对话与工具调用；部分成功也返回结果。
func (s *LLMService) Test(ctx context.Context, id uint64) (*model.LLMTestResult, error) {
	provider, conf, err := s.providerFor(ctx, id, true)
	if err != nil {
		return nil, err
	}
	result := &model.LLMTestResult{}

	models, modelsErr := provider.ListModels(ctx)
	if modelsErr == nil {
		result.ModelsOK = true
		result.ModelCount = len(models)
	}
	modelName := conf.Model
	if modelName == "" && len(models) > 0 {
		modelName = models[0].ID
	}
	if modelName == "" {
		result.Message = "未配置默认模型，且供应商没有返回可用模型"
		if modelsErr != nil {
			result.Message = errcode.From(modelsErr).Msg
		}
		return result, nil
	}
	result.Model = modelName

	start := time.Now()
	chatResp, chatErr := provider.Chat(ctx, llm.Request{
		Model:     modelName,
		Messages:  []llm.Message{{Role: "user", Content: "只回复：pong"}},
		MaxTokens: 32,
	})
	result.LatencyMS = time.Since(start).Milliseconds()
	if chatErr != nil {
		result.Message = errcode.From(chatErr).Msg
		return result, nil
	}
	result.ChatOK = chatResp != nil
	result.Message = "基础对话正常"

	toolResp, toolErr := provider.Chat(ctx, llm.Request{
		Model: modelName,
		Messages: []llm.Message{{
			Role:    "user",
			Content: "调用 get_weather 工具查询北京天气；只调用工具，不要解释。",
		}},
		Tools: []llm.Tool{{
			Name:        "get_weather",
			Description: "查询指定城市天气",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}`),
		}},
		MaxTokens: 128,
	})
	switch {
	case toolErr == nil && toolResp != nil && len(toolResp.ToolCalls) > 0:
		result.ToolOK = true
		result.Message = "基础对话与工具调用均正常"
	case toolErr != nil:
		result.Message = "基础对话正常，工具调用失败：" + errcode.From(toolErr).Msg
	default:
		result.Message = "基础对话正常，但模型没有发起工具调用"
	}
	return result, nil
}

// Provider 返回可直接用于模型调用的 Provider；后续 Agent 编排从这里取。
func (s *LLMService) Provider(ctx context.Context, id uint64) (llm.Provider, error) {
	provider, conf, err := s.providerFor(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if conf.Model == "" {
		return nil, errcode.ErrLLMNotConfigured.WithMsg("供应商未配置默认模型")
	}
	return provider, nil
}

// providerFor 解密密钥并构造 Provider；allowDisabled 让管理端仍能测试已停用的配置。
func (s *LLMService) providerFor(ctx context.Context, id uint64, allowDisabled bool) (llm.Provider, llm.Config, error) {
	p, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, llm.Config{}, err
	}
	if !p.Enabled && !allowDisabled {
		return nil, llm.Config{}, errcode.ErrLLMNotConfigured.WithMsg("供应商已停用")
	}
	apiKey, err := secret.Decrypt(s.key, p.APIKeyEncrypted)
	if err != nil {
		return nil, llm.Config{}, errcode.ErrInternal.WithCause(err)
	}
	if apiKey == "" {
		return nil, llm.Config{}, errcode.ErrLLMNotConfigured.WithMsg("供应商未配置 API Key")
	}
	conf := llm.Config{
		Protocol:         p.Protocol,
		BaseURL:          p.BaseURL,
		APIKey:           apiKey,
		Model:            p.DefaultModel,
		Timeout:          30 * time.Second,
		MaxRetries:       1,
		MaxTokens:        1024,
		Temperature:      0.2,
		MaxResponseBytes: 4 << 20,
	}
	provider, err := llm.New(conf)
	if err != nil {
		return nil, conf, err
	}
	return provider, conf, nil
}

// validateProvider 校验新增配置。
func validateProvider(p *model.LLMProvider, apiKey string) error {
	if p.Name == "" || len([]rune(p.Name)) > 64 {
		return errcode.ErrBadRequest.WithMsg("名称不能为空且不能超过 64 个字符")
	}
	if !isValidProtocol(p.Protocol) {
		return errcode.ErrBadRequest.WithMsg("协议只能是 openai 或 anthropic")
	}
	if err := validateBaseURL(p.BaseURL); err != nil {
		return err
	}
	if strings.TrimSpace(apiKey) == "" {
		return errcode.ErrBadRequest.WithMsg("请填写 API Key")
	}
	if len([]rune(p.DefaultModel)) > 128 {
		return errcode.ErrBadRequest.WithMsg("默认模型不能超过 128 个字符")
	}
	return nil
}

// isValidProtocol 判断协议是否支持。
func isValidProtocol(protocol string) bool {
	return protocol == llm.ProtocolOpenAI || protocol == llm.ProtocolAnthropic
}

// validateBaseURL 只允许 http/https，且必须是绝对地址。
func validateBaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return errcode.ErrBadRequest.WithMsg("根地址必须是完整的 http(s) 地址")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errcode.ErrBadRequest.WithMsg("根地址只支持 http 或 https")
	}
	if parsed.User != nil {
		return errcode.ErrBadRequest.WithMsg("根地址不能包含用户名密码")
	}
	return nil
}
