// Package llm 定义 LLM 调用的传输契约与 OpenAI / Anthropic 两种协议实现。
//
// Provider 只负责一次模型调用的 HTTP 传输、错误翻译与 usage 统计；
// prompt 拼装、工具执行、会话存储与预算扣减都在上层编排。
package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
)

// 协议取值。
const (
	// ProtocolOpenAI 是 OpenAI Chat Completions 兼容协议。
	ProtocolOpenAI = "openai"
	// ProtocolAnthropic 是 Anthropic Messages 协议。
	ProtocolAnthropic = "anthropic"
)

// Config 是构造 Provider 所需的配置。
type Config struct {
	// Protocol 是协议类型：openai / anthropic。
	Protocol string
	// BaseURL 是供应商 API 根地址，例如 https://api.openai.com/v1。
	BaseURL string
	// APIKey 是供应商密钥。
	APIKey string
	// Model 是默认模型。
	Model string
	// Timeout 是单次请求总超时。
	Timeout time.Duration
	// MaxRetries 是 429/5xx/超时后的最大重试次数。
	MaxRetries int
	// MaxTokens 是默认最大输出 token 数。
	MaxTokens int
	// Temperature 是默认采样温度。
	Temperature float64
	// MaxResponseBytes 是响应体读取上限。
	MaxResponseBytes int64
}

// Provider 是一次模型调用的传输抽象。
type Provider interface {
	// Chat 发起一次非流式调用。
	Chat(ctx context.Context, req Request) (*Response, error)
	// Stream 发起流式调用；文本增量通过 onDelta 回调，结束时返回完整响应。
	Stream(ctx context.Context, req Request, onDelta func(Delta) error) (*Response, error)
	// ListModels 拉取供应商可用模型列表。
	ListModels(ctx context.Context) ([]ModelInfo, error)
}

// Request 是一次模型请求。
type Request struct {
	// Model 为空时使用配置默认模型。
	Model string
	// Messages 是对话消息。
	Messages []Message
	// Tools 是可被模型调用的工具定义。
	Tools []Tool
	// MaxTokens 为 0 时使用配置默认值。
	MaxTokens int
	// Temperature 为 nil 时使用配置默认值。
	Temperature *float64
}

// Message 是一条对话消息。
type Message struct {
	// Role 取值：system / user / assistant / tool。
	Role string
	// Content 是文本内容。
	Content string
	// ToolCalls 是 assistant 消息里的工具调用。
	ToolCalls []ToolCall
	// ToolCallID 是 tool 消息对应的调用 ID。
	ToolCallID string
}

// Tool 是一个可被模型调用的工具定义。
type Tool struct {
	// Name 是工具名。
	Name string
	// Description 是给模型看的说明。
	Description string
	// Parameters 是 JSON Schema。
	Parameters json.RawMessage
}

// ToolCall 是模型返回的一次工具调用。
type ToolCall struct {
	// ID 是供应商生成的调用 ID。
	ID string
	// Name 是工具名。
	Name string
	// Arguments 是 JSON 字符串参数。
	Arguments string
}

// Response 是一次模型调用的结果。
type Response struct {
	// Content 是文本内容。
	Content string
	// ToolCalls 是模型请求调用的工具。
	ToolCalls []ToolCall
	// FinishReason 是结束原因。
	FinishReason string
	// Usage 是 token 用量。
	Usage Usage
}

// Usage 是 token 用量。
type Usage struct {
	// PromptTokens 是输入 token 数。
	PromptTokens int
	// CompletionTokens 是输出 token 数。
	CompletionTokens int
}

// Delta 是流式增量。
type Delta struct {
	// Content 是本次新增文本。
	Content string
}

// ModelInfo 是供应商返回的模型。
//
// 除 ID / Name 外的字段都是可选：供应商返回了就带上，没有就留零值，
// 由服务层的目录与规则补全。能力用 *bool 表达三态：nil 未知、true/false 为显式声明。
type ModelInfo struct {
	// ID 是调用时使用的模型 ID。
	ID string `json:"id"`
	// Name 是展示名，缺省时等于 ID。
	Name string `json:"name"`
	// Type 是供应商声明的模型类型，例如 language / embedding / rerank。
	Type string `json:"type,omitempty"`
	// Capabilities 是供应商显式声明的能力，键与 model.Capability* 对齐；
	// 未出现的键表示供应商没说，不能当成不支持。
	Capabilities map[string]*bool `json:"capabilities,omitempty"`
	// InputModalities / OutputModalities 是输入、输出模态。
	InputModalities  []string `json:"input_modalities,omitempty"`
	OutputModalities []string `json:"output_modalities,omitempty"`
	// ContextWindow 是上下文窗口 token 数。
	ContextWindow int `json:"context_window,omitempty"`
	// MaxInputTokens 是最大输入 token 数；与总窗口不是一回事。
	MaxInputTokens int `json:"max_input_tokens,omitempty"`
	// MaxOutputTokens 是最大输出 token 数。
	MaxOutputTokens int `json:"max_output_tokens,omitempty"`
	// Line 是供应商声明的产品线，例如 opus / sonnet；用于识别变体。
	Line string `json:"line,omitempty"`
	// Status 是生命周期：active / deprecated / retired。
	Status string `json:"status,omitempty"`
	// ReleasedAt 是发布日期，保留供应商原始格式。
	ReleasedAt string `json:"released_at,omitempty"`
	// SuccessorModel 是供应商或目录建议的替代模型。
	SuccessorModel string `json:"successor_model,omitempty"`
	// InputPricePerMTok / OutputPricePerMTok 是每百万 token 价格。
	InputPricePerMTok  *float64 `json:"input_price_per_mtok,omitempty"`
	OutputPricePerMTok *float64 `json:"output_price_per_mtok,omitempty"`
}

// New 按协议构造 Provider。
func New(cfg Config) (Provider, error) {
	if cfg.BaseURL == "" || cfg.APIKey == "" {
		return nil, errcode.ErrLLMNotConfigured
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.MaxResponseBytes <= 0 {
		cfg.MaxResponseBytes = 4 << 20
	}
	client := &http.Client{Timeout: cfg.Timeout}

	switch cfg.Protocol {
	case ProtocolOpenAI:
		return &openAIProvider{cfg: cfg, client: client}, nil
	case ProtocolAnthropic:
		return &anthropicProvider{cfg: cfg, client: client}, nil
	default:
		return nil, fmt.Errorf("不支持的 LLM 协议: %s", cfg.Protocol)
	}
}

// joinURL 拼接根地址与路径，避免双斜杠。
func joinURL(base, path string) string {
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}
