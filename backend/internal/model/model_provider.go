package model

import "time"

// Provider 是 模型供应商配置。
//
// API Key 只存密文，JSON 不返回完整明文；接口层用 HasAPIKey 告诉前端「是否已配置」，
// 用 APIKeyMasked 提供脱敏回显。
type Provider struct {
	BaseModel
	// Name 是供应商配置名称，全局唯一。
	Name string `gorm:"size:64;uniqueIndex:uniq_model_providers_name;comment:配置名称" json:"name"`
	// Protocol 是协议：openai / anthropic。
	Protocol string `gorm:"size:16;comment:协议：openai / anthropic" json:"protocol"`
	// BaseURL 是 API 根地址。
	BaseURL string `gorm:"size:255;comment:API 根地址" json:"base_url"`
	// APIKeyEncrypted 是 AES-GCM 加密后的密钥，不对外返回。
	APIKeyEncrypted string `gorm:"column:api_key_encrypted;size:512;comment:加密后的 API Key" json:"-"`
	// DefaultModel 是历史遗留的默认模型字段。
	//
	// Deprecated: 新版由用户按分类选择模型并保存到 user_model_preferences，不再读写本字段；
	// 列暂时保留，后续按 Expand–Contract 迁移删除。
	DefaultModel string `gorm:"size:128;comment:默认模型（已废弃）" json:"default_model,omitempty"`
	// Enabled 控制该配置是否可用。
	//
	// 不加 gorm default 标签：false 是零值，带 default 时 GORM 会用默认值覆盖，
	// 导致「新增时选择停用」被写成 true。库表的 DEFAULT TRUE 由迁移负责。
	Enabled bool `gorm:"comment:是否启用" json:"enabled"`
	// SortOrder 是管理端展示顺序，越小越靠前；新增配置取当前最大值 + 1。
	SortOrder int `gorm:"column:sort_order;not null;default:0;comment:展示顺序" json:"sort_order"`
	// LastSyncedAt 是最近一次模型同步完成时间；从未同步时为 nil。
	LastSyncedAt *time.Time `gorm:"comment:最近一次模型同步时间" json:"last_synced_at,omitempty"`
	// HasAPIKey 是接口层计算字段，不落库。
	HasAPIKey bool `gorm:"-" json:"has_api_key"`
	// APIKeyMasked 是密钥的脱敏提示（前 4 位 + **** + 后 4 位；短密钥整体打码），不落库。
	//
	// 只用于管理端回显，完整明文永远不返回前端。
	APIKeyMasked string `gorm:"-" json:"api_key_masked"`
	// ModelCount 是模型总数，接口层计算，不落库。
	ModelCount int64 `gorm:"-" json:"model_count"`
	// EnabledModelCount 是已开放模型数，接口层计算，不落库。
	EnabledModelCount int64 `gorm:"-" json:"enabled_model_count"`
}

// TableName 固定表名。
func (Provider) TableName() string { return "model_providers" }

// CreateModelProviderReq 是新增供应商配置的请求。
type CreateModelProviderReq struct {
	// Name 是配置名称。
	Name string `json:"name" binding:"required" label:"名称"`
	// Protocol 是协议：openai / anthropic。
	Protocol string `json:"protocol" binding:"required" label:"协议"`
	// BaseURL 是 API 根地址。
	BaseURL string `json:"base_url" binding:"required" label:"根地址"`
	// APIKey 是供应商密钥。
	APIKey string `json:"api_key" binding:"required" label:"API Key"`
	// Enabled 表示是否启用。
	Enabled bool `json:"enabled"`
}

// UpdateModelProviderReq 是修改供应商配置的请求；nil 字段表示不修改。
type UpdateModelProviderReq struct {
	// Name 是配置名称。
	Name *string `json:"name" label:"名称"`
	// Protocol 是协议。
	Protocol *string `json:"protocol" label:"协议"`
	// BaseURL 是 API 根地址。
	BaseURL *string `json:"base_url" label:"根地址"`
	// APIKey 是新密钥；空串表示保留原密钥。
	APIKey *string `json:"api_key" label:"API Key"`
	// Enabled 表示是否启用。
	Enabled *bool `json:"enabled" label:"启用"`
}

// ReorderModelProviderReq 是供应商展示顺序请求。
type ReorderModelProviderReq struct {
	// IDs 是按目标顺序排列的供应商 ID，必须与现有配置一一对应。
	IDs []uint64 `json:"ids" label:"供应商 ID 列表"`
}

// TestResult 是供应商测试结果；部分成功也返回，由界面展示每一步。
type TestResult struct {
	// ModelsOK 表示模型列表拉取成功。
	ModelsOK bool `json:"models_ok"`
	// ChatOK 表示基础对话成功。
	ChatOK bool `json:"chat_ok"`
	// ToolOK 表示模型成功发起了工具调用。
	ToolOK bool `json:"tool_ok"`
	// Model 是本次测试使用的模型。
	Model string `json:"model"`
	// ModelCount 是拉取到的模型数量。
	ModelCount int `json:"model_count"`
	// LatencyMS 是基础对话耗时。
	LatencyMS int64 `json:"latency_ms"`
	// Message 是失败原因或结论。
	Message string `json:"message"`
}
