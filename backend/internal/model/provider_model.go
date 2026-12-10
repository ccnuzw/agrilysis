package model

import "time"

// 模型类型取值。
const (
	// ModelTypeChat 是对话 / 文本生成模型。
	ModelTypeChat = "chat"
	// ModelTypeEmbedding 是向量嵌入模型。
	ModelTypeEmbedding = "embedding"
	// ModelTypeRerank 是重排模型。
	ModelTypeRerank = "rerank"
	// ModelTypeImage 是图像生成 / 编辑模型。
	ModelTypeImage = "image"
	// ModelTypeAudio 是通用音频模型。
	ModelTypeAudio = "audio"
	// ModelTypeTranscription 是语音转文本模型。
	ModelTypeTranscription = "transcription"
	// ModelTypeSpeech 是文本转语音模型。
	ModelTypeSpeech = "speech"
	// ModelTypeVideo 是视频生成模型。
	ModelTypeVideo = "video"
	// ModelTypeModeration 是内容审核模型。
	ModelTypeModeration = "moderation"
	// ModelTypeUnknown 是无法识别的模型。
	ModelTypeUnknown = "unknown"
)

// 用户模型分类取值。
const (
	// ModelCategoryText 是文本 / 对话分类。
	ModelCategoryText = "text"
	// ModelCategoryImage 是图像分类。
	ModelCategoryImage = "image"
	// ModelCategoryAudio 是音频分类。
	ModelCategoryAudio = "audio"
	// ModelCategoryVideo 是视频分类。
	ModelCategoryVideo = "video"
)

// 能力筛选字段取值。
const (
	// CapabilityVision 是视觉输入能力。
	CapabilityVision = "vision"
	// CapabilityTools 是工具调用能力。
	CapabilityTools = "tools"
	// CapabilityReasoning 是推理能力。
	CapabilityReasoning = "reasoning"
	// CapabilityStreaming 是流式输出能力。
	CapabilityStreaming = "streaming"
	// CapabilityJSONMode 是结构化输出能力。
	CapabilityJSONMode = "json_mode"
)

// 元数据来源取值。
const (
	// MetadataSourceProvider 表示元数据来自供应商返回。
	MetadataSourceProvider = "provider"
	// MetadataSourceBuiltin 表示元数据来自内置识别规则。
	MetadataSourceBuiltin = "builtin"
	// MetadataSourceUnknown 表示没有识别出元数据。
	MetadataSourceUnknown = "unknown"
)

// IsValidModelType 判断模型类型是否在允许的枚举内。
func IsValidModelType(value string) bool {
	switch value {
	case ModelTypeChat, ModelTypeEmbedding, ModelTypeRerank, ModelTypeImage,
		ModelTypeAudio, ModelTypeTranscription, ModelTypeSpeech, ModelTypeVideo,
		ModelTypeModeration, ModelTypeUnknown:
		return true
	default:
		return false
	}
}

// IsValidModelCategory 判断用户模型分类是否合法。
func IsValidModelCategory(value string) bool {
	return value == ModelCategoryText || value == ModelCategoryImage ||
		value == ModelCategoryAudio || value == ModelCategoryVideo
}

// IsValidCapability 判断能力筛选字段是否合法。
func IsValidCapability(value string) bool {
	switch value {
	case CapabilityVision, CapabilityTools, CapabilityReasoning,
		CapabilityStreaming, CapabilityJSONMode:
		return true
	default:
		return false
	}
}

// CategoryTypes 返回分类对应的模型类型集合。
//
// 音频分类包含通用音频、语音识别与语音合成三种类型；内部使用的嵌入与重排
// 不能通过用户分类直接选中。
func CategoryTypes(category string) []string {
	switch category {
	case ModelCategoryText:
		return []string{ModelTypeChat}
	case ModelCategoryImage:
		return []string{ModelTypeImage}
	case ModelCategoryAudio:
		return []string{ModelTypeAudio, ModelTypeTranscription, ModelTypeSpeech}
	case ModelCategoryVideo:
		return []string{ModelTypeVideo}
	default:
		return nil
	}
}

// CapabilityFact 是单项能力的识别结果。
//
// Value 是结论；Source 说明证据来自哪里：provider（供应商声明）、curated（目录条目）、
// family（家族规则）、unknown（没有证据）。Confidence 为 exact 或 estimate。
type CapabilityFact struct {
	// Value 表示是否支持。
	Value bool `json:"value"`
	// Source 是证据来源。
	Source string `json:"source"`
	// Confidence 是置信度；空表示 exact。
	Confidence string `json:"confidence,omitempty"`
}

// ProviderModel 是供应商下的一个模型。
//
// 唯一键是 (provider_id, model_id)；供应商删除时模型级联删除。
// 能力字段使用 *bool 表达三态：true 支持、false 不支持、nil 未知。
type ProviderModel struct {
	BaseModel
	// ProviderID 是所属供应商。
	ProviderID uint64 `gorm:"not null;uniqueIndex:uniq_provider_models_provider_model,priority:1;index:idx_provider_models_provider_enabled,priority:1;comment:所属供应商" json:"provider_id"`
	// ModelID 是供应商侧的模型 ID，也是调用时传给供应商的值。
	ModelID string `gorm:"size:255;not null;uniqueIndex:uniq_provider_models_provider_model,priority:2;comment:供应商模型 ID" json:"model_id"`
	// DisplayName 是展示名，空时前端回落到 ModelID。
	DisplayName string `gorm:"size:255;comment:展示名" json:"display_name"`
	// ModelType 是模型类型，见 ModelType* 常量。
	ModelType string `gorm:"size:32;not null;default:unknown;index:idx_provider_models_type;comment:模型类型" json:"model_type"`
	// InputModalities 是输入模态，例如 text / image / audio / video。
	InputModalities []string `gorm:"serializer:json;type:jsonb;comment:输入模态" json:"input_modalities"`
	// OutputModalities 是输出模态。
	OutputModalities []string `gorm:"serializer:json;type:jsonb;comment:输出模态" json:"output_modalities"`
	// SupportsVision 表示是否支持视觉输入；nil 表示未知。
	SupportsVision *bool `json:"supports_vision"`
	// SupportsTools 表示是否支持工具调用；nil 表示未知。
	SupportsTools *bool `json:"supports_tools"`
	// SupportsReasoning 表示是否支持推理；nil 表示未知。
	SupportsReasoning *bool `json:"supports_reasoning"`
	// SupportsStreaming 表示是否支持流式输出；nil 表示未知。
	SupportsStreaming *bool `json:"supports_streaming"`
	// SupportsJSONMode 表示是否支持结构化输出；nil 表示未知。
	SupportsJSONMode *bool `json:"supports_json_mode"`
	// ContextWindow 是上下文窗口 token 数；nil 表示未知。
	ContextWindow *int `json:"context_window,omitempty"`
	// MaxOutputTokens 是最大输出 token 数；nil 表示未知。
	MaxOutputTokens *int `json:"max_output_tokens,omitempty"`
	// InputPricePerMTok 是每百万输入 token 的价格；nil 表示未知。
	InputPricePerMTok *float64 `gorm:"column:input_price_per_mtok;type:numeric(12,4);comment:每百万输入 token 价格" json:"input_price_per_mtok,omitempty"`
	// OutputPricePerMTok 是每百万输出 token 的价格；nil 表示未知。
	OutputPricePerMTok *float64 `gorm:"column:output_price_per_mtok;type:numeric(12,4);comment:每百万输出 token 价格" json:"output_price_per_mtok,omitempty"`
	// Enabled 是模型级开关；供应商启用且模型启用才有效。
	Enabled bool `gorm:"not null;default:false;index:idx_provider_models_enabled;comment:是否开放" json:"enabled"`
	// MetadataSource 是能力元数据来源：provider / builtin / unknown。
	MetadataSource string `gorm:"size:16;not null;default:unknown;comment:能力元数据来源" json:"metadata_source"`
	// Metadata 保存供应商原始元数据与逐字段证据；不对外返回，也不含密钥。
	Metadata map[string]any `gorm:"serializer:json;type:jsonb;comment:原始元数据" json:"-"`
	// SyncedAt 是最近一次同步到该模型的时间。
	SyncedAt time.Time `json:"synced_at"`

	// MaxInputTokens 是最大输入 token 数，从 Metadata 回填，不落独立列。
	MaxInputTokens int `gorm:"-" json:"max_input_tokens,omitempty"`
	// CapabilityFacts 是逐能力证据，从 Metadata 回填，供管理端解释结论。
	CapabilityFacts map[string]CapabilityFact `gorm:"-" json:"capability_facts,omitempty"`
	// Status 是生命周期：active / deprecated / retired，从 Metadata 回填。
	Status string `gorm:"-" json:"status,omitempty"`
	// SuccessorModel 是建议迁移到的模型，从 Metadata 回填。
	SuccessorModel string `gorm:"-" json:"successor_model,omitempty"`
}

// TableName 固定表名。
func (ProviderModel) TableName() string { return "provider_models" }

// ProviderModelListFilter 是管理端模型列表的筛选条件。
type ProviderModelListFilter struct {
	// Page 页码，从 1 开始。
	Page int
	// Size 每页条数。
	Size int
	// Query 按模型 ID 或展示名模糊搜索。
	Query string
	// ModelType 按模型类型筛选，空表示全部。
	ModelType string
	// Capability 按能力筛选，空表示全部；只匹配明确支持（true）。
	Capability string
	// Enabled 按开放状态筛选：true / false / 空。
	Enabled string
}

// SetModelEnabledReq 是单模型开关请求。
type SetModelEnabledReq struct {
	// Enabled 为目标状态；用指针区分「没传」和「传了 false」。
	Enabled *bool `json:"enabled" binding:"required" label:"开放状态"`
}

// TestReq 是测试请求；ModelID 为空时取第一个已开放模型。
type TestReq struct {
	// ModelID 是供应商模型 ID。
	ModelID string `json:"model_id" label:"模型"`
}

// SyncModelsResult 是一次模型同步的结果。
type SyncModelsResult struct {
	// Added 是新增模型数。
	Added int `json:"added"`
	// Updated 是更新模型数。
	Updated int `json:"updated"`
	// Deleted 是删除模型数。
	Deleted int `json:"deleted"`
	// UnknownCapability 是能力未识别的模型数。
	UnknownCapability int `json:"unknown_capability"`
	// DurationMS 是同步耗时。
	DurationMS int64 `json:"duration_ms"`
	// SyncedAt 是同步完成时间。
	SyncedAt time.Time `json:"synced_at"`
}

// ProviderModelOption 是用户端可选的模型。
type ProviderModelOption struct {
	// ProviderID 是供应商 ID。
	ProviderID uint64 `json:"provider_id"`
	// ProviderName 是供应商名称。
	ProviderName string `json:"provider_name"`
	// ModelID 是供应商模型 ID。
	ModelID string `json:"model_id"`
	// DisplayName 是展示名。
	DisplayName string `json:"display_name"`
	// ModelType 是模型类型。
	ModelType string `json:"model_type"`
	// SupportsVision 表示是否支持视觉输入；nil 未知。
	SupportsVision *bool `json:"supports_vision"`
	// SupportsTools 表示是否支持工具调用；nil 未知。
	SupportsTools *bool `json:"supports_tools"`
	// SupportsReasoning 表示是否支持推理；nil 未知。
	SupportsReasoning *bool `json:"supports_reasoning"`
	// SupportsStreaming 表示是否支持流式输出；nil 未知。
	SupportsStreaming *bool `json:"supports_streaming"`
	// SupportsJSONMode 表示是否支持结构化输出；nil 未知。
	SupportsJSONMode *bool `json:"supports_json_mode"`
	// ContextWindow 是上下文窗口 token 数；nil 未知。
	ContextWindow *int `json:"context_window,omitempty"`
}

// UserModelPreference 是用户按分类保存的模型偏好。
//
// 不建到 provider_models 的外键：模型删除后偏好行保留，读取时返回「不可用」并引导重选。
type UserModelPreference struct {
	// UserID 是用户 ID，与 Category 组成主键。
	UserID uint64 `gorm:"primaryKey;comment:用户 ID" json:"-"`
	// Category 是分类：text / image / audio / video。
	Category string `gorm:"primaryKey;size:16;comment:模型分类" json:"category"`
	// ProviderID 是选择的供应商。
	ProviderID uint64 `gorm:"not null;comment:供应商 ID" json:"provider_id"`
	// ModelID 是选择的模型。
	ModelID string `gorm:"size:255;not null;comment:模型 ID" json:"model_id"`
	// UpdatedAt 是最近一次选择时间。
	UpdatedAt time.Time `gorm:"comment:更新时间" json:"updated_at"`
}

// TableName 固定表名。
func (UserModelPreference) TableName() string { return "user_model_preferences" }

// PreferenceReq 是保存模型偏好的请求。
type PreferenceReq struct {
	// Category 是分类：text / image / audio / video。
	Category string `json:"category" binding:"required" label:"分类"`
	// ProviderID 是供应商 ID。
	ProviderID uint64 `json:"provider_id" binding:"required" label:"供应商"`
	// ModelID 是供应商模型 ID。
	ModelID string `json:"model_id" binding:"required" label:"模型"`
}

// PreferenceView 是当前用户偏好的读取结果。
type PreferenceView struct {
	// Category 是分类。
	Category string `json:"category"`
	// ProviderID 是选择的供应商；没有偏好时为 0。
	ProviderID uint64 `json:"provider_id"`
	// ModelID 是选择的模型；没有偏好时为空。
	ModelID string `json:"model_id"`
	// ProviderName 是供应商名称。
	ProviderName string `json:"provider_name"`
	// ModelName 是模型展示名。
	ModelName string `json:"model_name"`
	// Valid 表示当前偏好是否仍可用。
	Valid bool `json:"valid"`
	// Reason 是失效原因；可用时为空。
	Reason string `json:"reason"`
}
