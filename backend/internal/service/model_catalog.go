package service

import (
	"encoding/json"
	"strings"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/model"
)

// 事实来源取值。
const (
	// factSourceProvider 表示供应商显式声明。
	factSourceProvider = "provider"
	// factSourceFamily 表示家族规则推断。
	factSourceFamily = "family"
	// factConfidenceExact 表示精确值。
	factConfidenceExact = "exact"
	// factConfidenceEstimate 表示估计值。
	factConfidenceEstimate = "estimate"
)

// capabilities 是需要落三态列的能力，与 model.Capability* 对齐。
//
//nolint:gochecknoglobals // 只读键表，等价于常量
var capabilityKeys = []string{
	model.CapabilityVision,
	model.CapabilityTools,
	model.CapabilityReasoning,
	model.CapabilityStreaming,
	model.CapabilityJSONMode,
}

// factsRecord 是落进 metadata.facts 的结构。
type factsRecord struct {
	// Source 是整体识别来源。
	Source string `json:"source"`
	// Confidence 是整体置信度。
	Confidence string `json:"confidence"`
	// Capabilities 是逐能力证据；未出现的键表示未知。
	Capabilities map[string]model.CapabilityFact `json:"capabilities"`
	// Limits 是三类 token 上限。
	Limits recordLimits `json:"limits"`
	// Status 是生命周期。
	Status string `json:"status"`
	// Successor 是建议迁移模型。
	Successor string `json:"successor"`
	// ReasoningOptions 是目录声明的推理控制项。
	ReasoningOptions []llm.ReasoningOption `json:"reasoning_options,omitempty"`
}

// ModelRecognizer 把供应商返回的模型与本地目录合并成模型记录。
type ModelRecognizer struct {
	catalog *llm.FactsCatalog
}

// NewModelRecognizer 构造识别器；catalog 为 nil 时只做类型兜底。
func NewModelRecognizer(catalog *llm.FactsCatalog) *ModelRecognizer {
	return &ModelRecognizer{catalog: catalog}
}

// Recognize 补全一个供应商模型的类型、能力、上限与证据。
func (r *ModelRecognizer) Recognize(info llm.ModelInfo) model.ProviderModel {
	modelID := strings.TrimSpace(info.ID)
	fact, matched := r.lookup(modelID)
	name := strings.TrimSpace(info.Name)
	if name == "" {
		name = modelID
	}
	modelType := resolveModelType(modelID, info.Type, fact)
	capabilities := mergeCapabilities(info.Capabilities, fact, modelType)
	limits := mergeLimits(info, fact)
	recordSource, recordConfidence := factSource(fact, info)

	metadata := map[string]any{
		"id": modelID,
		"facts": factsRecord{
			Source:           recordSource,
			Confidence:       recordConfidence,
			Capabilities:     capabilities,
			Limits:           factsLimits(limits),
			Status:           firstNonEmptyString(info.Status, fact.Status),
			Successor:        info.SuccessorModel,
			ReasoningOptions: fact.ReasoningOptions,
		},
	}

	return model.ProviderModel{
		ModelID:            modelID,
		DisplayName:        name,
		ModelType:          modelType,
		InputModalities:    nonNilStrings(firstNonEmpty(info.InputModalities, fact.InputModalities, defaultInputModalities(modelType))),
		OutputModalities:   nonNilStrings(firstNonEmpty(info.OutputModalities, fact.OutputModalities, defaultOutputModalities(modelType))),
		SupportsVision:     capabilityValue(capabilities, model.CapabilityVision),
		SupportsTools:      capabilityValue(capabilities, model.CapabilityTools),
		SupportsReasoning:  capabilityValue(capabilities, model.CapabilityReasoning),
		SupportsStreaming:  capabilityValue(capabilities, model.CapabilityStreaming),
		SupportsJSONMode:   capabilityValue(capabilities, model.CapabilityJSONMode),
		ContextWindow:      intPtr(limits.Context),
		MaxOutputTokens:    intPtr(limits.Output),
		InputPricePerMTok:  firstPrice(info.InputPricePerMTok, fact.Cost, true),
		OutputPricePerMTok: firstPrice(info.OutputPricePerMTok, fact.Cost, false),
		Enabled:            false,
		MetadataSource:     metadataSource(matched, info),
		Metadata:           metadata,
		MaxInputTokens:     limits.Input,
		CapabilityFacts:    capabilities,
		Status:             firstNonEmptyString(info.Status, fact.Status),
		SuccessorModel:     info.SuccessorModel,
	}
}

// Decorate 从 metadata.facts 回填不落独立列的展示字段。
func (r *ModelRecognizer) Decorate(item *model.ProviderModel) {
	if item == nil {
		return
	}
	raw, ok := item.Metadata["facts"]
	if !ok {
		return
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return
	}
	var record factsRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return
	}
	item.MaxInputTokens = record.Limits.Input
	item.Status = record.Status
	item.SuccessorModel = record.Successor
	item.CapabilityFacts = record.Capabilities
}

// lookup 先查目录；目录缺失时仍返回空事实，供类型兜底。
func (r *ModelRecognizer) lookup(modelID string) (llm.Fact, bool) {
	if r == nil || r.catalog == nil {
		return llm.Fact{}, false
	}
	return r.catalog.Lookup(modelID)
}

// resolveModelType 按「供应商声明 > 目录 > 规则 > unknown」定类型。
func resolveModelType(modelID, declaredType string, fact llm.Fact) string {
	if modelType := normalizeModelType(declaredType); modelType != "" {
		return modelType
	}
	if modelType := normalizeModelType(fact.Type); modelType != "" {
		return modelType
	}
	if modelType := inferModelType(modelID); modelType != "" {
		return modelType
	}
	return model.ModelTypeUnknown
}

// mergeCapabilities 合并供应商声明与目录事实；没有证据的能力保持缺席（未知）。
func mergeCapabilities(declared map[string]*bool, fact llm.Fact, modelType string) map[string]model.CapabilityFact {
	merged := make(map[string]model.CapabilityFact, len(capabilityKeys))
	for _, key := range capabilityKeys {
		if value, ok := declared[key]; ok && value != nil {
			merged[key] = model.CapabilityFact{Value: *value, Source: factSourceProvider, Confidence: factConfidenceExact}
			continue
		}
		if value := fact.Capabilities[key]; value {
			merged[key] = model.CapabilityFact{Value: true, Source: fact.Source, Confidence: fact.Confidence}
		}
	}
	addExtraCapabilities(merged, declared, fact)
	// 流式是 chat 的家族级断言；目录未写时给估计值，而不是「未知」。
	if _, ok := merged[model.CapabilityStreaming]; !ok && modelType == model.ModelTypeChat {
		merged[model.CapabilityStreaming] = model.CapabilityFact{Value: true, Source: factSourceFamily, Confidence: factConfidenceEstimate}
	}
	return merged
}

// addExtraCapabilities 把三态列之外的能力也收进证据表。
func addExtraCapabilities(merged map[string]model.CapabilityFact, declared map[string]*bool, fact llm.Fact) {
	for key, value := range declared {
		if isCoreCapability(key) || value == nil {
			continue
		}
		merged[key] = model.CapabilityFact{Value: *value, Source: factSourceProvider, Confidence: factConfidenceExact}
	}
	for key, value := range fact.Capabilities {
		if isCoreCapability(key) || !value {
			continue
		}
		if _, exists := merged[key]; !exists {
			merged[key] = model.CapabilityFact{Value: true, Source: fact.Source, Confidence: fact.Confidence}
		}
	}
}

// isCoreCapability 判断能力是否已经落到三态列。
func isCoreCapability(key string) bool {
	for _, core := range capabilityKeys {
		if key == core {
			return true
		}
	}
	return false
}

// mergeLimits 按「供应商 > 目录」合并三类上限。
func mergeLimits(info llm.ModelInfo, fact llm.Fact) llm.FactsLimits {
	return llm.FactsLimits{
		Context: firstPositive(info.ContextWindow, fact.Limits.Context),
		Input:   firstPositive(info.MaxInputTokens, fact.Limits.Input),
		Output:  firstPositive(info.MaxOutputTokens, fact.Limits.Output),
	}
}

// recordLimits 是落进 metadata 的三类上限。
type recordLimits struct {
	// Context 是总上下文窗口。
	Context int `json:"context"`
	// Input 是最大输入 token 数。
	Input int `json:"input"`
	// Output 是最大输出 token 数。
	Output int `json:"output"`
}

// factsLimits 把上限转成可序列化结构。
func factsLimits(limits llm.FactsLimits) recordLimits {
	return recordLimits{Context: limits.Context, Input: limits.Input, Output: limits.Output}
}

// factSource 返回整体识别来源与置信度。
func factSource(fact llm.Fact, info llm.ModelInfo) (string, string) {
	if fact.Source == "" {
		return model.MetadataSourceUnknown, ""
	}
	if providerDeclared(info) {
		return factSourceProvider, factConfidenceExact
	}
	return fact.Source, fact.Confidence
}

// providerDeclared 判断供应商是否给了除 ID/Name 外的有效元数据。
func providerDeclared(info llm.ModelInfo) bool {
	return normalizeModelType(info.Type) != "" || len(info.Capabilities) > 0 ||
		info.ContextWindow > 0 || info.MaxInputTokens > 0 || info.MaxOutputTokens > 0 ||
		len(info.InputModalities) > 0 || len(info.OutputModalities) > 0 ||
		info.InputPricePerMTok != nil || info.OutputPricePerMTok != nil
}

// metadataSource 映射到数据库枚举 provider / builtin / unknown。
func metadataSource(matched bool, info llm.ModelInfo) string {
	if providerDeclared(info) {
		return model.MetadataSourceProvider
	}
	if matched {
		return model.MetadataSourceBuiltin
	}
	return model.MetadataSourceUnknown
}

// capabilityValue 把证据表转成三态列值。
func capabilityValue(facts map[string]model.CapabilityFact, key string) *bool {
	fact, ok := facts[key]
	if !ok {
		return nil
	}
	return new(fact.Value)
}

// firstPositive 返回第一个正整数。
func firstPositive(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

// firstPrice 返回第一个已知价格。
func firstPrice(explicit *float64, cost *llm.FactsCost, input bool) *float64 {
	if explicit != nil {
		return explicit
	}
	if cost == nil {
		return nil
	}
	if input {
		return cost.Input
	}
	return cost.Output
}

// firstNonEmptyString 返回第一个非空字符串。
func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// inferModelType 只推断类型，不推断能力；用于目录与家族都没覆盖的 ID。
func inferModelType(rawID string) string {
	id := llm.NormalizeModelID(rawID)
	switch {
	case strings.Contains(id, "embed"):
		return model.ModelTypeEmbedding
	case strings.Contains(id, "rerank"):
		return model.ModelTypeRerank
	case strings.Contains(id, "moderation") || strings.Contains(id, "guard"):
		return model.ModelTypeModeration
	case strings.Contains(id, "whisper"), strings.Contains(id, "transcribe"), strings.Contains(id, "asr"):
		return model.ModelTypeTranscription
	case strings.Contains(id, "tts"), strings.Contains(id, "text-to-speech"), strings.Contains(id, "voice"):
		return model.ModelTypeSpeech
	case strings.Contains(id, "dall-e"), strings.Contains(id, "gpt-image"),
		strings.Contains(id, "imagen"), strings.Contains(id, "flux"),
		strings.Contains(id, "stable-diffusion"), strings.Contains(id, "sdxl"),
		strings.Contains(id, "midjourney"), strings.Contains(id, "seedream"):
		return model.ModelTypeImage
	case strings.Contains(id, "sora"), strings.Contains(id, "veo"), strings.Contains(id, "runway"),
		strings.Contains(id, "kling"), strings.Contains(id, "pika"), strings.Contains(id, "luma"),
		strings.Contains(id, "video"):
		return model.ModelTypeVideo
	case isChatFamily(id):
		return model.ModelTypeChat
	default:
		return ""
	}
}

// isChatFamily 判断 ID 是否属于已知对话家族。
func isChatFamily(id string) bool {
	prefixes := []string{
		"gpt-", "chatgpt", "o1", "o3", "o4", "o5", "claude", "deepseek", "qwen",
		"gemini", "glm", "yi-", "llama", "mistral", "mixtral", "grok",
		"kimi", "moonshot", "doubao", "command", "ernie", "hunyuan",
		"spark", "baichuan", "minimax", "abab", "step-", "sensechat",
		"nova", "titan", "jamba", "phi", "nemotron", "internlm", "codex",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

// normalizeModelType 把供应商类型归一化成内部枚举。
func normalizeModelType(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "language", "text", "chat", "completion":
		return model.ModelTypeChat
	case "embedding", "embeddings":
		return model.ModelTypeEmbedding
	case "rerank", "reranking":
		return model.ModelTypeRerank
	case "image", "image_generation":
		return model.ModelTypeImage
	case "audio":
		return model.ModelTypeAudio
	case "transcription", "speech_to_text":
		return model.ModelTypeTranscription
	case "speech", "text_to_speech":
		return model.ModelTypeSpeech
	case "video", "video_generation":
		return model.ModelTypeVideo
	case "moderation":
		return model.ModelTypeModeration
	case "unknown":
		return model.ModelTypeUnknown
	default:
		return ""
	}
}

// defaultInputModalities 返回类型对应的默认输入模态。
func defaultInputModalities(modelType string) []string {
	switch modelType {
	case model.ModelTypeChat, model.ModelTypeEmbedding, model.ModelTypeRerank, model.ModelTypeSpeech:
		return []string{"text"}
	case model.ModelTypeImage:
		return []string{"text", "image"}
	case model.ModelTypeTranscription:
		return []string{"audio"}
	case model.ModelTypeVideo:
		return []string{"text", "image"}
	default:
		return nil
	}
}

// defaultOutputModalities 返回类型对应的默认输出模态。
func defaultOutputModalities(modelType string) []string {
	switch modelType {
	case model.ModelTypeChat, model.ModelTypeRerank, model.ModelTypeTranscription:
		return []string{"text"}
	case model.ModelTypeEmbedding:
		return []string{"embedding"}
	case model.ModelTypeImage:
		return []string{"image"}
	case model.ModelTypeSpeech:
		return []string{"audio"}
	case model.ModelTypeVideo:
		return []string{"video"}
	default:
		return nil
	}
}

// firstNonEmpty 返回第一个非空切片。
func firstNonEmpty(values ...[]string) []string {
	for _, value := range values {
		if len(value) > 0 {
			return value
		}
	}
	return nil
}

// nonNilStrings 把 nil 切片变成空切片，避免 JSONB NOT NULL 列写入 null。
func nonNilStrings(value []string) []string {
	if value == nil {
		return []string{}
	}
	return value
}

// intPtr 把正整数转成指针；非正数返回 nil 表示未知。
func intPtr(value int) *int {
	if value <= 0 {
		return nil
	}
	return new(value)
}
