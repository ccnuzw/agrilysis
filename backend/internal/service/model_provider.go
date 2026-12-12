package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
)

// ModelProviderRepository 是 模型供应商配置的数据能力。
type ModelProviderRepository interface {
	// Create 插入配置，名称重复返回 model.ErrConflict。
	Create(ctx context.Context, p *model.Provider, audit *model.AuditLog) error
	// List 返回全部配置。
	List(ctx context.Context) ([]model.Provider, error)
	// NextSortOrder 返回下一个展示顺序（当前最大值 + 1）。
	NextSortOrder(ctx context.Context) (int, error)
	// Reorder 按给定 ID 顺序重写展示顺序。
	Reorder(ctx context.Context, ids []uint64, audit *model.AuditLog) error
	// GetByID 按主键查询配置。
	GetByID(ctx context.Context, id uint64) (*model.Provider, error)
	// Update 按字段更新配置。
	Update(ctx context.Context, id uint64, fields map[string]any, audit *model.AuditLog) error
	// Delete 删除配置。
	Delete(ctx context.Context, id uint64, audit *model.AuditLog) error
}

// ProviderModelRepository 是模型目录的数据能力。
type ProviderModelRepository interface {
	// Sync 用远端模型列表对齐本地模型，保留已有模型的 enabled。
	Sync(ctx context.Context, providerID uint64, models []model.ProviderModel, syncedAt time.Time, audit *model.AuditLog) (model.SyncModelsResult, error)
	// List 按条件分页查询模型。
	List(ctx context.Context, providerID uint64, filter model.ProviderModelListFilter) ([]model.ProviderModel, int64, error)
	// GetByID 按供应商与主键查询模型。
	GetByID(ctx context.Context, providerID, id uint64) (*model.ProviderModel, error)
	// GetByProviderAndModelID 按供应商与模型 ID 查询模型。
	GetByProviderAndModelID(ctx context.Context, providerID uint64, modelID string) (*model.ProviderModel, error)
	// SetEnabled 修改单个模型的开放状态。
	SetEnabled(ctx context.Context, providerID, id uint64, enabled bool, audit *model.AuditLog) error
	// CountByProvider 返回模型总数与已开放数。
	CountByProvider(ctx context.Context, providerID uint64) (int64, int64, error)
	// ListOptions 返回某分类下用户可选的模型。
	ListOptions(ctx context.Context, category string) ([]model.ProviderModelOption, error)
}

// UserModelPreferenceRepository 是用户模型偏好的数据能力。
type UserModelPreferenceRepository interface {
	// Get 读取偏好，不存在返回 model.ErrNotFound。
	Get(ctx context.Context, userID uint64, category string) (*model.UserModelPreference, error)
	// Upsert 保存偏好。
	Upsert(ctx context.Context, pref *model.UserModelPreference) error
	// Delete 删除偏好。
	Delete(ctx context.Context, userID uint64, category string) error
}

// ModelProviderService 负责供应商配置、模型目录、同步、测试与用户模型偏好。
type ModelProviderService struct {
	providers  ModelProviderRepository
	models     ProviderModelRepository
	prefs      UserModelPreferenceRepository
	key        []byte
	recognizer *ModelRecognizer
}

// NewModelProviderService 构造 模型管理服务；catalog 为 nil 时只做类型兜底。
func NewModelProviderService(providers ModelProviderRepository, models ProviderModelRepository, prefs UserModelPreferenceRepository, encryptionKey []byte, catalog *llm.FactsCatalog) *ModelProviderService {
	return &ModelProviderService{
		providers:  providers,
		models:     models,
		prefs:      prefs,
		key:        encryptionKey,
		recognizer: NewModelRecognizer(catalog),
	}
}

// UpgradeAPIKeyEncryption 把历史 auth.secret 加密的供应商 API Key 升级为当前数据加密密钥。
//
// 先完整校验所有非空密文：能被当前密钥解开则跳过；否则必须能被历史密钥解开。
// 只有全部通过后才开始写库，避免遇到未知或损坏密文时先迁移一半数据。
func (s *ModelProviderService) UpgradeAPIKeyEncryption(ctx context.Context, legacyKey []byte) error {
	items, err := s.providers.List(ctx)
	if err != nil {
		return fmt.Errorf("读取供应商密钥失败: %w", err)
	}

	type pendingUpgrade struct {
		id         uint64
		ciphertext string
	}
	pending := make([]pendingUpgrade, 0)
	for i := range items {
		ciphertext := items[i].APIKeyEncrypted
		if ciphertext == "" {
			continue
		}
		if _, err := secret.Decrypt(s.key, ciphertext); err == nil {
			continue
		}
		plain, err := secret.Decrypt(legacyKey, ciphertext)
		if err != nil {
			return fmt.Errorf("供应商 %d 的 API Key 无法用当前或历史密钥解密: %w", items[i].ID, err)
		}
		upgraded, err := secret.Encrypt(s.key, plain)
		if err != nil {
			return fmt.Errorf("重新加密供应商 %d 的 API Key 失败: %w", items[i].ID, err)
		}
		pending = append(pending, pendingUpgrade{id: items[i].ID, ciphertext: upgraded})
	}

	for _, item := range pending {
		if err := s.providers.Update(ctx, item.id, map[string]any{"api_key_encrypted": item.ciphertext}, nil); err != nil {
			return fmt.Errorf("升级供应商 %d 的 API Key 密文失败: %w", item.id, err)
		}
	}
	return nil
}

// ProviderModelListResult 是模型分页结果。
type ProviderModelListResult struct {
	// Items 是当前页模型。
	Items []model.ProviderModel
	// Total 是总数。
	Total int64
	// Page 是当前页。
	Page int
	// Size 是每页条数。
	Size int
}

// List 返回全部供应商配置，并带模型计数。
func (s *ModelProviderService) List(ctx context.Context) ([]model.Provider, error) {
	items, err := s.providers.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if err := s.fillProviderStats(ctx, &items[i]); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// Get 返回单个供应商配置，并带模型计数。
func (s *ModelProviderService) Get(ctx context.Context, id uint64) (*model.Provider, error) {
	p, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return nil, providerErr(err)
	}
	if err := s.fillProviderStats(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// Create 新增供应商配置。
func (s *ModelProviderService) Create(ctx context.Context, req model.CreateModelProviderReq, actors ...Actor) (*model.Provider, error) {
	actor := firstActor(actors)
	p := &model.Provider{
		Name:     strings.TrimSpace(req.Name),
		Protocol: strings.TrimSpace(req.Protocol),
		BaseURL:  strings.TrimRight(strings.TrimSpace(req.BaseURL), "/"),
		Enabled:  req.Enabled,
	}
	if err := validateProvider(p, req.APIKey); err != nil {
		return nil, err
	}
	// 新配置追加到列表末尾；并发新增可能拿到相同序号，读取时再按 ID 兜底。
	sortOrder, err := s.providers.NextSortOrder(ctx)
	if err != nil {
		return nil, err
	}
	p.SortOrder = sortOrder
	encrypted, err := secret.Encrypt(s.key, req.APIKey)
	if err != nil {
		return nil, errcode.ErrInternal.WithCause(err)
	}
	p.APIKeyEncrypted = encrypted
	entry := newAudit(actor, model.AuditProviderCreate).
		Target(model.AuditTargetProvider, 0, p.Name).
		WithAfter(map[string]any{"name": p.Name, "protocol": p.Protocol, "base_url": p.BaseURL, "enabled": p.Enabled}).
		Build()
	if err := s.providers.Create(ctx, p, entry); err != nil {
		if errors.Is(err, model.ErrConflict) {
			return nil, errcode.ErrConflict.WithMsg("供应商名称已存在")
		}
		return nil, err
	}
	p.HasAPIKey = true
	p.APIKeyMasked = secret.Mask(req.APIKey)
	return p, nil
}

// Update 修改供应商配置；APIKey 为空表示保留原密钥。
func (s *ModelProviderService) Update(ctx context.Context, id uint64, req model.UpdateModelProviderReq, actors ...Actor) (*model.Provider, error) {
	actor := firstActor(actors)
	before, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return nil, providerErr(err)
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
		entry := newAudit(actor, model.AuditProviderUpdate).
			Target(model.AuditTargetProvider, id, before.Name).
			WithBefore(providerBeforeFields(before, fields)).
			WithAfter(providerAfterFields(fields)).
			Build()
		if err := s.providers.Update(ctx, id, fields, entry); err != nil {
			if errors.Is(err, model.ErrConflict) {
				return nil, errcode.ErrConflict.WithMsg("供应商名称已存在")
			}
			return nil, err
		}
	}
	return s.Get(ctx, id)
}

// buildProviderFields 校验并收集非空更新字段。
func buildProviderFields(req model.UpdateModelProviderReq) (map[string]any, error) {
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
	if req.Enabled != nil {
		fields["enabled"] = *req.Enabled
	}
	return fields, nil
}

// Delete 删除供应商配置；模型会由外键级联删除。
func (s *ModelProviderService) Delete(ctx context.Context, id uint64, actors ...Actor) error {
	actor := firstActor(actors)
	p, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return providerErr(err)
	}
	before := map[string]any{"name": p.Name, "protocol": p.Protocol, "base_url": p.BaseURL}
	if total, _, err := s.models.CountByProvider(ctx, id); err == nil {
		before["models"] = total
	}
	entry := newAudit(actor, model.AuditProviderDelete).
		Target(model.AuditTargetProvider, id, p.Name).
		WithBefore(before).
		Build()
	return s.providers.Delete(ctx, id, entry)
}

// Reorder 按给定顺序重排供应商展示顺序。
func (s *ModelProviderService) Reorder(ctx context.Context, ids []uint64, actors ...Actor) error {
	actor := firstActor(actors)
	// 1. 校验参数：空列表、零值与重复 ID 都是客户端错误。
	if len(ids) == 0 {
		return errcode.ErrBadRequest.WithMsg("排序列表不能为空")
	}
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			return errcode.ErrBadRequest.WithMsg("供应商 ID 不合法")
		}
		if _, ok := seen[id]; ok {
			return errcode.ErrBadRequest.WithMsg("排序列表存在重复 ID")
		}
		seen[id] = struct{}{}
	}
	// 2. 必须与库里现有配置完全一致：不一致说明列表已过期（别人刚新增/删除），
	//    此时按旧列表写会把新配置挤到错误位置，所以直接让前端刷新。
	current, err := s.providers.List(ctx)
	if err != nil {
		return err
	}
	if len(current) != len(ids) {
		return errcode.ErrConflict.WithMsg("供应商列表已变化，请刷新后重试")
	}
	for i := range current {
		if _, ok := seen[current[i].ID]; !ok {
			return errcode.ErrConflict.WithMsg("供应商列表已变化，请刷新后重试")
		}
	}
	// 3. 落库：按请求顺序写 1..n。
	entry := newAudit(actor, model.AuditProviderReorder).
		Target(model.AuditTargetProvider, 0, "供应商排序").
		WithDetail(map[string]any{"ids": ids}).
		Build()
	return s.providers.Reorder(ctx, ids, entry)
}

// SyncModels 拉取供应商模型并严格对齐本地目录。
func (s *ModelProviderService) SyncModels(ctx context.Context, id uint64, actors ...Actor) (*model.SyncModelsResult, error) {
	actor := firstActor(actors)
	started := time.Now()
	provider, err := s.providerFor(ctx, id, true)
	if err != nil {
		return nil, err
	}
	record, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return nil, providerErr(err)
	}
	infos, err := provider.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	remote := make([]model.ProviderModel, 0, len(infos))
	seen := map[string]struct{}{}
	unknown := 0
	for _, info := range infos {
		if strings.TrimSpace(info.ID) == "" {
			continue
		}
		if _, ok := seen[info.ID]; ok {
			continue
		}
		seen[info.ID] = struct{}{}
		item := s.recognizer.Recognize(info)
		if hasUnknownCapability(item) {
			unknown++
		}
		remote = append(remote, item)
	}
	entry := newAudit(actor, model.AuditProviderSync).
		Target(model.AuditTargetProvider, id, record.Name).
		Build()
	result, err := s.models.Sync(ctx, id, remote, time.Now(), entry)
	if err != nil {
		return nil, err
	}
	result.UnknownCapability = unknown
	result.DurationMS = time.Since(started).Milliseconds()
	return &result, nil
}

// ListModels 分页返回本地模型目录。
func (s *ModelProviderService) ListModels(ctx context.Context, providerID uint64, filter model.ProviderModelListFilter) (*ProviderModelListResult, error) {
	if _, err := s.providers.GetByID(ctx, providerID); err != nil {
		return nil, providerErr(err)
	}
	normalized, err := normalizeModelFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := s.models.List(ctx, providerID, normalized)
	if err != nil {
		return nil, err
	}
	for i := range items {
		s.recognizer.Decorate(&items[i])
	}
	return &ProviderModelListResult{Items: items, Total: total, Page: normalized.Page, Size: normalized.Size}, nil
}

// SetModelEnabled 修改单个模型的开放状态。
func (s *ModelProviderService) SetModelEnabled(ctx context.Context, providerID, modelRowID uint64, enabled bool, actors ...Actor) (*model.ProviderModel, error) {
	actor := firstActor(actors)
	if _, err := s.providers.GetByID(ctx, providerID); err != nil {
		return nil, providerErr(err)
	}
	before, err := s.models.GetByID(ctx, providerID, modelRowID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrProviderModelUnavailable
		}
		return nil, err
	}
	entry := newAudit(actor, model.AuditProviderModelToggle).
		Target(model.AuditTargetModel, modelRowID, before.ModelID).
		WithBefore(map[string]any{"enabled": before.Enabled}).
		WithAfter(map[string]any{"enabled": enabled}).
		Build()
	if err := s.models.SetEnabled(ctx, providerID, modelRowID, enabled, entry); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrProviderModelUnavailable
		}
		return nil, err
	}
	item, err := s.models.GetByID(ctx, providerID, modelRowID)
	if err != nil {
		return nil, err
	}
	s.recognizer.Decorate(item)
	return item, nil
}

// providerBeforeFields 收集更新字段的变更前值。
func providerBeforeFields(p *model.Provider, fields map[string]any) map[string]any {
	out := map[string]any{}
	for key := range fields {
		switch key {
		case "name":
			out[key] = p.Name
		case "protocol":
			out[key] = p.Protocol
		case "base_url":
			out[key] = p.BaseURL
		case "enabled":
			out[key] = p.Enabled
		case "api_key_encrypted":
			out["api_key"] = "changed"
		}
	}
	return out
}

// providerAfterFields 收集更新字段的变更后值；API Key 只记「已更新」。
func providerAfterFields(fields map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range fields {
		if key == "api_key_encrypted" {
			out["api_key"] = "changed"
			continue
		}
		out[key] = value
	}
	return out
}

// Test 依次测试模型列表、基础对话与工具调用；modelID 为空时取第一个已开放对话模型。
func (s *ModelProviderService) Test(ctx context.Context, providerID uint64, modelID string) (*model.TestResult, error) {
	provider, err := s.providerFor(ctx, providerID, true)
	if err != nil {
		return nil, err
	}
	target, err := s.testTarget(ctx, providerID, modelID)
	if err != nil {
		return nil, err
	}
	result := &model.TestResult{Model: target.ModelID}
	models, modelsErr := provider.ListModels(ctx)
	if modelsErr == nil {
		result.ModelsOK = true
		result.ModelCount = len(models)
	}
	return runChatTest(ctx, provider, target.ModelID, result), nil
}

// testTarget 选出本次测试使用的模型。
func (s *ModelProviderService) testTarget(ctx context.Context, providerID uint64, modelID string) (*model.ProviderModel, error) {
	if modelID != "" {
		return s.testModelByID(ctx, providerID, modelID)
	}
	// 1. 优先测试已开放模型，贴近用户实际会调用的对象。
	item, err := s.pickChatModel(ctx, providerID, true)
	if err != nil || item != nil {
		return item, err
	}
	// 2. 刚同步的模型默认停用，管理员仍需要能测试连通性，因此回退到任意对话模型。
	item, err = s.pickChatModel(ctx, providerID, false)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, errcode.ErrNoModel
	}
	return item, nil
}

// testModelByID 按模型 ID 查找并校验测试对象。
func (s *ModelProviderService) testModelByID(ctx context.Context, providerID uint64, modelID string) (*model.ProviderModel, error) {
	item, err := s.models.GetByProviderAndModelID(ctx, providerID, modelID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrProviderModelUnavailable
		}
		return nil, err
	}
	if item.ModelType != model.ModelTypeChat {
		return nil, errcode.ErrBadRequest.WithMsg("该类型暂不支持对话测试")
	}
	return item, nil
}

// pickChatModel 返回供应商下第一个对话模型；enabledOnly 为真时只找已开放模型。
func (s *ModelProviderService) pickChatModel(ctx context.Context, providerID uint64, enabledOnly bool) (*model.ProviderModel, error) {
	enabled := ""
	if enabledOnly {
		enabled = "true"
	}
	items, _, err := s.models.List(ctx, providerID, model.ProviderModelListFilter{
		Page: 1, Size: 1, ModelType: model.ModelTypeChat, Enabled: enabled,
	})
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	return &items[0], nil
}

// ListAvailableModels 返回某分类下用户可选的模型。
func (s *ModelProviderService) ListAvailableModels(ctx context.Context, category string) ([]model.ProviderModelOption, error) {
	if !model.IsValidModelCategory(category) {
		return nil, errcode.ErrBadRequest.WithMsg("模型分类不合法")
	}
	return s.models.ListOptions(ctx, category)
}

// GetPreference 返回当前用户在某分类下的模型偏好与有效性。
func (s *ModelProviderService) GetPreference(ctx context.Context, userID uint64, category string) (*model.PreferenceView, error) {
	if !model.IsValidModelCategory(category) {
		return nil, errcode.ErrBadRequest.WithMsg("模型分类不合法")
	}
	pref, err := s.prefs.Get(ctx, userID, category)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return &model.PreferenceView{Category: category, Valid: false, Reason: "尚未选择模型"}, nil
		}
		return nil, err
	}
	return s.validatePreference(ctx, pref)
}

// SavePreference 校验并保存用户模型偏好。
func (s *ModelProviderService) SavePreference(ctx context.Context, userID uint64, req model.PreferenceReq) (*model.PreferenceView, error) {
	if !model.IsValidModelCategory(req.Category) {
		return nil, errcode.ErrBadRequest.WithMsg("模型分类不合法")
	}
	pref := &model.UserModelPreference{
		UserID:     userID,
		Category:   req.Category,
		ProviderID: req.ProviderID,
		ModelID:    req.ModelID,
		UpdatedAt:  time.Now(),
	}
	view, err := s.validatePreference(ctx, pref)
	if err != nil {
		return nil, err
	}
	if !view.Valid {
		return nil, errcode.ErrProviderModelUnavailable.WithMsg(view.Reason)
	}
	if err := s.prefs.Upsert(ctx, pref); err != nil {
		return nil, err
	}
	return view, nil
}

// ClearPreference 删除当前用户在某分类下的模型偏好。
func (s *ModelProviderService) ClearPreference(ctx context.Context, userID uint64, category string) error {
	if !model.IsValidModelCategory(category) {
		return errcode.ErrBadRequest.WithMsg("模型分类不合法")
	}
	return s.prefs.Delete(ctx, userID, category)
}

// ResolveUserModel 按用户偏好解析出可调用的模型；供 Agent 编排层使用。
func (s *ModelProviderService) ResolveUserModel(ctx context.Context, userID uint64, category string) (*model.Provider, *model.ProviderModel, error) {
	if !model.IsValidModelCategory(category) {
		return nil, nil, errcode.ErrBadRequest.WithMsg("模型分类不合法")
	}
	pref, err := s.prefs.Get(ctx, userID, category)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, nil, errcode.ErrProviderModelNotSelected
		}
		return nil, nil, err
	}
	view, err := s.validatePreference(ctx, pref)
	if err != nil {
		return nil, nil, err
	}
	if !view.Valid {
		return nil, nil, errcode.ErrProviderModelUnavailable.WithMsg(view.Reason)
	}
	provider, err := s.providers.GetByID(ctx, pref.ProviderID)
	if err != nil {
		return nil, nil, providerErr(err)
	}
	target, err := s.models.GetByProviderAndModelID(ctx, pref.ProviderID, pref.ModelID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, nil, errcode.ErrProviderModelUnavailable
		}
		return nil, nil, err
	}
	return provider, target, nil
}

// validatePreference 校验偏好指向的供应商、模型与分类是否仍可用。
func (s *ModelProviderService) validatePreference(ctx context.Context, pref *model.UserModelPreference) (*model.PreferenceView, error) {
	view := &model.PreferenceView{
		Category:   pref.Category,
		ProviderID: pref.ProviderID,
		ModelID:    pref.ModelID,
	}
	provider, err := s.providers.GetByID(ctx, pref.ProviderID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			view.Reason = "供应商已删除"
			return view, nil
		}
		return nil, err
	}
	view.ProviderName = provider.Name
	if !provider.Enabled {
		view.Reason = "供应商已停用"
		return view, nil
	}
	target, err := s.models.GetByProviderAndModelID(ctx, pref.ProviderID, pref.ModelID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			view.Reason = "模型已下架"
			return view, nil
		}
		return nil, err
	}
	view.ModelName = target.DisplayName
	if view.ModelName == "" {
		view.ModelName = target.ModelID
	}
	if !target.Enabled {
		view.Reason = "模型已停用"
		return view, nil
	}
	if !modelMatchesCategory(target.ModelType, pref.Category) {
		view.Reason = "模型类型与分类不匹配"
		return view, nil
	}
	view.Valid = true
	return view, nil
}

// fillProviderStats 填充密钥状态与模型计数。
func (s *ModelProviderService) fillProviderStats(ctx context.Context, p *model.Provider) error {
	p.HasAPIKey = p.APIKeyEncrypted != ""
	p.APIKeyMasked = ""
	if p.HasAPIKey {
		// 解密失败通常是密文损坏或主密钥被换：这里只影响回显，不让一条坏配置把整个列表打成 500。
		// 脱敏为空时由界面回落到「已配置」，解密失败本身会在实际调用供应商时暴露出来。
		if plain, err := secret.Decrypt(s.key, p.APIKeyEncrypted); err == nil {
			p.APIKeyMasked = secret.Mask(plain)
		}
	}
	total, enabled, err := s.models.CountByProvider(ctx, p.ID)
	if err != nil {
		return err
	}
	p.ModelCount = total
	p.EnabledModelCount = enabled
	return nil
}

// Provider 返回可直接用于模型调用的 Provider；调用方自行传入模型 ID。
//
// 供应商停用时返回 ErrLLMNotConfigured，不让编排层静默降级到假回答。
func (s *ModelProviderService) Provider(ctx context.Context, id uint64) (llm.Provider, error) {
	return s.providerFor(ctx, id, false)
}

// providerFor 解密密钥并构造 Provider；allowDisabled 让管理端仍能测试已停用的配置。
func (s *ModelProviderService) providerFor(ctx context.Context, id uint64, allowDisabled bool) (llm.Provider, error) {
	p, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return nil, providerErr(err)
	}
	if !p.Enabled && !allowDisabled {
		return nil, errcode.ErrLLMNotConfigured.WithMsg("供应商已停用")
	}
	apiKey, err := secret.Decrypt(s.key, p.APIKeyEncrypted)
	if err != nil {
		return nil, errcode.ErrInternal.WithCause(err)
	}
	if apiKey == "" {
		return nil, errcode.ErrLLMNotConfigured.WithMsg("供应商未配置 API Key")
	}
	conf := llm.Config{
		Protocol:         p.Protocol,
		BaseURL:          p.BaseURL,
		APIKey:           apiKey,
		Timeout:          30 * time.Second,
		MaxRetries:       1,
		MaxTokens:        1024,
		Temperature:      0.2,
		MaxResponseBytes: 4 << 20,
	}
	provider, err := llm.New(conf)
	if err != nil {
		return nil, err
	}
	return provider, nil
}

// runChatTest 执行基础对话与工具调用测试。
func runChatTest(ctx context.Context, provider llm.Provider, modelName string, result *model.TestResult) *model.TestResult {
	start := time.Now()
	chatResp, chatErr := provider.Chat(ctx, llm.Request{
		Model:     modelName,
		Messages:  []llm.Message{{Role: "user", Content: "只回复：pong"}},
		MaxTokens: 32,
	})
	result.LatencyMS = time.Since(start).Milliseconds()
	if chatErr != nil {
		result.Message = errcode.From(chatErr).Msg
		return result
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
	return result
}

// normalizeModelFilter 校验并收敛模型列表参数。
func normalizeModelFilter(filter model.ProviderModelListFilter) (model.ProviderModelListFilter, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Size <= 0 {
		filter.Size = 20
	}
	if filter.Size > 100 {
		filter.Size = 100
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.ModelType != "" && !model.IsValidModelType(filter.ModelType) {
		return filter, errcode.ErrBadRequest.WithMsg("模型类型不合法")
	}
	if filter.Capability != "" && !model.IsValidCapability(filter.Capability) {
		return filter, errcode.ErrBadRequest.WithMsg("能力筛选不合法")
	}
	if filter.Enabled != "" && filter.Enabled != "true" && filter.Enabled != "false" {
		return filter, errcode.ErrBadRequest.WithMsg("开放状态只能是 true 或 false")
	}
	return filter, nil
}

// modelMatchesCategory 判断模型类型是否属于用户分类。
func modelMatchesCategory(modelType, category string) bool {
	for _, item := range model.CategoryTypes(category) {
		if item == modelType {
			return true
		}
	}
	return false
}

// providerErr 把仓储的「不存在」翻成业务错误，避免 handler 落成 500。
func providerErr(err error) error {
	if errors.Is(err, model.ErrNotFound) {
		return errcode.ErrNotFound
	}
	return err
}

// validateProvider 校验新增配置。
func validateProvider(p *model.Provider, apiKey string) error {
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

// hasUnknownCapability 判断对话模型是否还有未识别的能力。
//
// 只有 chat 的五个三态能力对用户选择有意义；嵌入/生图等已知类型不参与统计，
// 否则会把这批模型永远算成「能力未识别」。类型本身未知的仍要计入，提示管理员补目录。
func hasUnknownCapability(item model.ProviderModel) bool {
	if item.ModelType != model.ModelTypeChat && item.ModelType != model.ModelTypeUnknown {
		return false
	}
	return item.SupportsVision == nil || item.SupportsTools == nil ||
		item.SupportsReasoning == nil || item.SupportsStreaming == nil ||
		item.SupportsJSONMode == nil
}
