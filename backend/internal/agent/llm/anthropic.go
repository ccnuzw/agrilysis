package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// anthropicVersion 是 Anthropic Messages API 的版本头默认值。
//
// 版本头决定返回字段的形状：旧版本不会返回 capabilities / lifecycle 等元数据。
const anthropicVersion = "2026-10-21"

// anthropicProvider 实现 Anthropic Messages 协议。
type anthropicProvider struct {
	cfg    Config
	client *http.Client
}

// Chat 发起一次非流式调用。
func (p *anthropicProvider) Chat(ctx context.Context, req Request) (*Response, error) {
	payload := p.request(req, false)
	var raw anthropicResponse
	err := doJSON(ctx, p.client, http.MethodPost, p.url("messages"), p.headers(), payload, &raw, p.cfg)
	if err != nil {
		return nil, err
	}
	return raw.toResponse()
}

// Stream 发起流式调用。
func (p *anthropicProvider) Stream(ctx context.Context, req Request, onDelta func(Delta) error) (*Response, error) {
	payload := p.request(req, true)
	resp, err := doStream(ctx, p.client, p.url("messages"), p.headers(), payload)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	result := &Response{}
	toolByIndex := map[int]*ToolCall{}
	if err := readAnthropicStream(ctx, resp.Body, result, toolByIndex, onDelta); err != nil {
		return nil, err
	}
	result.ToolCalls = orderedToolCalls(toolByIndex)
	return result, nil
}

// readAnthropicStream 逐行读取 Anthropic SSE 事件。
func readAnthropicStream(ctx context.Context, body io.Reader, result *Response, toolByIndex map[int]*ToolCall, onDelta func(Delta) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		var event anthropicStreamEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return fmt.Errorf("解析 LLM 流式分片失败: %w", err)
		}
		if err := applyAnthropicEvent(event, result, toolByIndex, onDelta); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return mapNetErr(ctx, err)
	}
	return nil
}

// applyAnthropicEvent 把单个事件合并进结果。
func applyAnthropicEvent(event anthropicStreamEvent, result *Response, toolByIndex map[int]*ToolCall, onDelta func(Delta) error) error {
	switch event.Type {
	case "message_start":
		result.Usage.PromptTokens = event.Message.Usage.InputTokens
	case "content_block_start":
		if event.ContentBlock.Type == "tool_use" {
			toolByIndex[event.Index] = &ToolCall{ID: event.ContentBlock.ID, Name: event.ContentBlock.Name}
		}
	case "content_block_delta":
		return applyAnthropicDelta(event, result, toolByIndex, onDelta)
	case "message_delta":
		if event.Delta.StopReason != "" {
			result.FinishReason = event.Delta.StopReason
		}
		if event.Usage.OutputTokens > 0 {
			result.Usage.CompletionTokens = event.Usage.OutputTokens
		}
	}
	return nil
}

// applyAnthropicDelta 处理文本与工具参数增量。
func applyAnthropicDelta(event anthropicStreamEvent, result *Response, toolByIndex map[int]*ToolCall, onDelta func(Delta) error) error {
	if event.Delta.Type == "text_delta" && event.Delta.Text != "" {
		result.Content += event.Delta.Text
		if onDelta != nil {
			return onDelta(Delta{Content: event.Delta.Text})
		}
	}
	if event.Delta.Type == "input_json_delta" {
		if call, ok := toolByIndex[event.Index]; ok {
			call.Arguments += event.Delta.PartialJSON
		}
	}
	return nil
}

// ListModels 拉取模型列表；按 has_more / last_id 翻页，最多十页。
func (p *anthropicProvider) ListModels(ctx context.Context) ([]ModelInfo, error) {
	models := make([]ModelInfo, 0, 32)
	after := ""
	for page := 0; page < 10; page++ {
		endpoint := p.url("models") + "?limit=1000"
		if after != "" {
			endpoint += "&after_id=" + url.QueryEscape(after)
		}
		var raw anthropicModelsPage
		if err := doJSON(ctx, p.client, http.MethodGet, endpoint, p.headers(), nil, &raw, p.cfg); err != nil {
			return nil, err
		}
		for _, item := range raw.Data {
			if item.ID == "" {
				continue
			}
			models = append(models, item.toModelInfo())
		}
		if !raw.HasMore || raw.LastID == "" {
			break
		}
		after = raw.LastID
	}
	return models, nil
}

// headers 返回 Anthropic 鉴权头。
func (p *anthropicProvider) headers() map[string]string {
	return map[string]string{
		"x-api-key":         p.cfg.APIKey,
		"anthropic-version": anthropicVersion,
	}
}

// url 拼接 Anthropic API 地址；根地址没带 /v1 时自动补上。
func (p *anthropicProvider) url(path string) string {
	base := strings.TrimRight(p.cfg.BaseURL, "/")
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base + "/" + strings.TrimLeft(path, "/")
}

// request 把统一请求转成 Anthropic 请求体。
func (p *anthropicProvider) request(req Request, stream bool) map[string]any {
	model := req.Model
	if model == "" {
		model = p.cfg.Model
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = p.cfg.MaxTokens
	}
	temperature := p.cfg.Temperature
	if req.Temperature != nil {
		temperature = *req.Temperature
	}

	system, messages := toAnthropicMessages(req.Messages)
	payload := map[string]any{
		"model":       model,
		"max_tokens":  maxTokens,
		"temperature": temperature,
		"messages":    messages,
		"stream":      stream,
	}
	if system != "" {
		payload["system"] = system
	}
	if len(req.Tools) > 0 {
		payload["tools"] = toAnthropicTools(req.Tools)
	}
	return payload
}

// toAnthropicMessages 拆分 system 并合并相邻同角色消息。
func toAnthropicMessages(messages []Message) (string, []map[string]any) {
	systemParts := make([]string, 0, 1)
	out := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		if msg.Role == "system" {
			systemParts = append(systemParts, msg.Content)
			continue
		}
		role := msg.Role
		if role == "tool" {
			role = "user"
		}
		blocks := anthropicBlocks(msg)
		if len(blocks) == 0 {
			continue
		}
		if len(out) > 0 && out[len(out)-1]["role"] == role {
			last := out[len(out)-1]["content"].([]map[string]any)
			out[len(out)-1]["content"] = append(last, blocks...)
			continue
		}
		out = append(out, map[string]any{"role": role, "content": blocks})
	}
	return strings.Join(systemParts, "\n\n"), out
}

// anthropicBlocks 转换一条消息的内容块。
func anthropicBlocks(msg Message) []map[string]any {
	if msg.Role == "tool" {
		return []map[string]any{{
			"type":        "tool_result",
			"tool_use_id": msg.ToolCallID,
			"content":     msg.Content,
		}}
	}
	blocks := make([]map[string]any, 0, 1+len(msg.ToolCalls))
	if msg.Content != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": msg.Content})
	}
	for _, call := range msg.ToolCalls {
		var input any = map[string]any{}
		if call.Arguments != "" {
			_ = json.Unmarshal([]byte(call.Arguments), &input)
		}
		blocks = append(blocks, map[string]any{
			"type":  "tool_use",
			"id":    call.ID,
			"name":  call.Name,
			"input": input,
		})
	}
	return blocks
}

// toAnthropicTools 转换工具定义。
func toAnthropicTools(tools []Tool) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		out = append(out, map[string]any{
			"name":         tool.Name,
			"description":  tool.Description,
			"input_schema": tool.Parameters,
		})
	}
	return out
}

// anthropicModelsPage 是 `GET /v1/models` 的单页响应。
type anthropicModelsPage struct {
	Data    []anthropicModelInfo `json:"data"`
	HasMore bool                 `json:"has_more"`
	LastID  string               `json:"last_id"`
}

// anthropicModelInfo 是 Anthropic 返回的模型元数据。
//
// 字段来自官方 List Models：capabilities 是嵌套对象，不能用 map[string]bool 解析。
type anthropicModelInfo struct {
	ID             string `json:"id"`
	DisplayName    string `json:"display_name"`
	CreatedAt      string `json:"created_at"`
	Lifecycle      string `json:"lifecycle"`
	DeprecatedAt   string `json:"deprecated_at"`
	RetiresAt      string `json:"retires_at"`
	MaxInputTokens *int   `json:"max_input_tokens"`
	MaxTokens      *int   `json:"max_tokens"`
	Line           string `json:"line"`
	Capabilities   struct {
		ImageInput        anthropicCapability `json:"image_input"`
		PDFInput          anthropicCapability `json:"pdf_input"`
		Citations         anthropicCapability `json:"citations"`
		StructuredOutputs anthropicCapability `json:"structured_outputs"`
		Batch             anthropicCapability `json:"batch"`
		Thinking          struct {
			Supported bool `json:"supported"`
			Types     struct {
				Enabled  anthropicCapability `json:"enabled"`
				Adaptive anthropicCapability `json:"adaptive"`
			} `json:"types"`
		} `json:"thinking"`
		ServerTools struct {
			Supported     bool                `json:"supported"`
			WebSearch     anthropicCapability `json:"web_search"`
			CodeExecution anthropicCapability `json:"code_execution"`
		} `json:"server_tools"`
		Effort struct {
			Supported bool `json:"supported"`
		} `json:"effort"`
		ContextManagement anthropicCapability `json:"context_management"`
	} `json:"capabilities"`
}

// anthropicCapability 是单个能力声明。
type anthropicCapability struct {
	Supported bool `json:"supported"`
}

// toModelInfo 把 Anthropic 模型映射成统一结构。
func (m anthropicModelInfo) toModelInfo() ModelInfo {
	info := ModelInfo{
		ID:              m.ID,
		Name:            m.DisplayName,
		Line:            m.Line,
		Status:          m.Lifecycle,
		ReleasedAt:      m.CreatedAt,
		Capabilities:    m.capabilityStates(),
		MaxInputTokens:  intValue(m.MaxInputTokens),
		MaxOutputTokens: intValue(m.MaxTokens),
	}
	if info.Name == "" {
		info.Name = m.ID
	}
	return info
}

// capabilityStates 把嵌套能力声明摊平成三态表。
func (m anthropicModelInfo) capabilityStates() map[string]*bool {
	states := map[string]*bool{
		"vision":             new(m.Capabilities.ImageInput.Supported),
		"file_input":         new(m.Capabilities.PDFInput.Supported),
		"json_mode":          new(m.Capabilities.StructuredOutputs.Supported),
		"citations":          new(m.Capabilities.Citations.Supported),
		"batch":              new(m.Capabilities.Batch.Supported),
		"context_management": new(m.Capabilities.ContextManagement.Supported),
	}
	if m.Capabilities.Thinking.Supported {
		states["reasoning"] = new(true)
	} else {
		states["reasoning"] = new(false)
	}
	if m.Capabilities.ServerTools.Supported {
		states["web_search"] = new(m.Capabilities.ServerTools.WebSearch.Supported)
		states["code_execution"] = new(m.Capabilities.ServerTools.CodeExecution.Supported)
	}
	return states
}

// intValue 把可选整数转成零值安全的形式。
func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

// anthropicResponse 是 Anthropic 非流式响应。
type anthropicResponse struct {
	Content []struct {
		Type  string          `json:"type"`
		Text  string          `json:"text"`
		ID    string          `json:"id"`
		Name  string          `json:"name"`
		Input json.RawMessage `json:"input"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

// toResponse 转换非流式响应。
func (r *anthropicResponse) toResponse() (*Response, error) {
	if len(r.Content) == 0 {
		return nil, fmt.Errorf("LLM 响应没有 content")
	}
	result := &Response{
		FinishReason: r.StopReason,
		Usage:        Usage{PromptTokens: r.Usage.InputTokens, CompletionTokens: r.Usage.OutputTokens},
	}
	for _, block := range r.Content {
		switch block.Type {
		case "text":
			result.Content += block.Text
		case "tool_use":
			args := "{}"
			if len(block.Input) > 0 {
				args = string(block.Input)
			}
			result.ToolCalls = append(result.ToolCalls, ToolCall{ID: block.ID, Name: block.Name, Arguments: args})
		}
	}
	return result, nil
}

// anthropicStreamEvent 是 Anthropic 流式事件。
type anthropicStreamEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message struct {
		Usage struct {
			InputTokens int `json:"input_tokens"`
		} `json:"usage"`
	} `json:"message"`
	ContentBlock struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"content_block"`
	Delta struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage struct {
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}
