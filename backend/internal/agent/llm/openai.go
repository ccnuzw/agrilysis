package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// openAIProvider 实现 OpenAI Chat Completions 兼容协议。
type openAIProvider struct {
	cfg    Config
	client *http.Client
}

// Chat 发起一次非流式调用。
func (p *openAIProvider) Chat(ctx context.Context, req Request) (*Response, error) {
	payload := p.request(req, false)
	var raw openAIResponse
	err := doJSON(ctx, p.client, http.MethodPost, joinURL(p.cfg.BaseURL, "chat/completions"),
		map[string]string{"Authorization": "Bearer " + p.cfg.APIKey}, payload, &raw, p.cfg)
	if err != nil {
		return nil, err
	}
	return raw.toResponse()
}

// Stream 发起流式调用；文本增量逐段回调，工具调用在结束时一次性返回。
func (p *openAIProvider) Stream(ctx context.Context, req Request, onDelta func(Delta) error) (*Response, error) {
	payload := p.request(req, true)
	resp, err := doStream(ctx, p.client, joinURL(p.cfg.BaseURL, "chat/completions"),
		map[string]string{"Authorization": "Bearer " + p.cfg.APIKey}, payload)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	result := &Response{}
	toolByIndex := map[int]*ToolCall{}
	if err := readOpenAIStream(ctx, resp.Body, result, toolByIndex, onDelta); err != nil {
		return nil, err
	}
	result.ToolCalls = orderedToolCalls(toolByIndex)
	return result, nil
}

// readOpenAIStream 逐行读取 SSE 分片。
func readOpenAIStream(ctx context.Context, body io.Reader, result *Response, toolByIndex map[int]*ToolCall, onDelta func(Delta) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk openAIStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return fmt.Errorf("解析 LLM 流式分片失败: %w", err)
		}
		if err := applyOpenAIChunk(chunk, result, toolByIndex, onDelta); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return mapNetErr(ctx, err)
	}
	return nil
}

// applyOpenAIChunk 把单个分片合并进结果。
func applyOpenAIChunk(chunk openAIStreamChunk, result *Response, toolByIndex map[int]*ToolCall, onDelta func(Delta) error) error {
	if chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0 {
		result.Usage = Usage{PromptTokens: chunk.Usage.PromptTokens, CompletionTokens: chunk.Usage.CompletionTokens}
	}
	for _, choice := range chunk.Choices {
		if choice.FinishReason != "" {
			result.FinishReason = choice.FinishReason
		}
		if choice.Delta.Content != "" {
			result.Content += choice.Delta.Content
			if onDelta != nil {
				if err := onDelta(Delta{Content: choice.Delta.Content}); err != nil {
					return err
				}
			}
		}
		for _, tc := range choice.Delta.ToolCalls {
			accumulateToolCall(toolByIndex, tc.Index, tc.ID, tc.Function.Name, tc.Function.Arguments)
		}
	}
	return nil
}

// accumulateToolCall 合并流式工具调用增量。
func accumulateToolCall(toolByIndex map[int]*ToolCall, index int, id, name, arguments string) {
	call, ok := toolByIndex[index]
	if !ok {
		call = &ToolCall{}
		toolByIndex[index] = call
	}
	if id != "" {
		call.ID = id
	}
	call.Name += name
	call.Arguments += arguments
}

// orderedToolCalls 按 index 排序输出，保证工具调用顺序稳定。
func orderedToolCalls(toolByIndex map[int]*ToolCall) []ToolCall {
	indexes := make([]int, 0, len(toolByIndex))
	for index := range toolByIndex {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	calls := make([]ToolCall, 0, len(indexes))
	for _, index := range indexes {
		calls = append(calls, *toolByIndex[index])
	}
	return calls
}

// ListModels 拉取模型列表。
//
// OpenAI 官方的 `/models` 只返回 id / created / owned_by / shutdown_date，
// 这里同时容忍兼容网关返回的能力与上下文扩展字段。
func (p *openAIProvider) ListModels(ctx context.Context) ([]ModelInfo, error) {
	var raw struct {
		Data []struct {
			ID               string          `json:"id"`
			Type             string          `json:"type"`
			Created          int64           `json:"created"`
			ShutdownDate     string          `json:"shutdown_date"`
			Capabilities     map[string]bool `json:"capabilities"`
			ContextWindow    int             `json:"context_window"`
			MaxInputTokens   int             `json:"max_input_tokens"`
			MaxOutputTokens  int             `json:"max_output_tokens"`
			InputModalities  []string        `json:"input_modalities"`
			OutputModalities []string        `json:"output_modalities"`
			InputPrice       *float64        `json:"input_price_per_mtok"`
			OutputPrice      *float64        `json:"output_price_per_mtok"`
		} `json:"data"`
	}
	err := doJSON(ctx, p.client, http.MethodGet, joinURL(p.cfg.BaseURL, "models"),
		map[string]string{"Authorization": "Bearer " + p.cfg.APIKey}, nil, &raw, p.cfg)
	if err != nil {
		return nil, err
	}
	models := make([]ModelInfo, 0, len(raw.Data))
	for _, item := range raw.Data {
		if item.ID == "" {
			continue
		}
		models = append(models, ModelInfo{
			ID:                 item.ID,
			Name:               item.ID,
			Type:               item.Type,
			Capabilities:       declaredCapabilities(item.Capabilities),
			InputModalities:    item.InputModalities,
			OutputModalities:   item.OutputModalities,
			ContextWindow:      item.ContextWindow,
			MaxInputTokens:     item.MaxInputTokens,
			MaxOutputTokens:    item.MaxOutputTokens,
			Status:             shutdownStatus(item.ShutdownDate),
			ReleasedAt:         unixTime(item.Created),
			InputPricePerMTok:  item.InputPrice,
			OutputPricePerMTok: item.OutputPrice,
		})
	}
	return models, nil
}

// declaredCapabilities 把网关声明的无指针能力表转成三态表。
func declaredCapabilities(source map[string]bool) map[string]*bool {
	if len(source) == 0 {
		return nil
	}
	states := make(map[string]*bool, len(source))
	for key, value := range source {
		states[key] = new(value)
	}
	return states
}

// shutdownStatus 把下线日期映射成生命周期状态。
func shutdownStatus(date string) string {
	if strings.TrimSpace(date) == "" {
		return ""
	}
	return "deprecated"
}

// unixTime 把秒级时间戳转成 RFC3339；0 表示未返回。
func unixTime(seconds int64) string {
	if seconds <= 0 {
		return ""
	}
	return time.Unix(seconds, 0).UTC().Format(time.RFC3339)
}

// request 把统一请求转成 OpenAI 请求体。
func (p *openAIProvider) request(req Request, stream bool) map[string]any {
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

	payload := map[string]any{
		"model":       model,
		"messages":    toOpenAIMessages(req.Messages),
		"max_tokens":  maxTokens,
		"temperature": temperature,
		"stream":      stream,
	}
	if stream {
		payload["stream_options"] = map[string]any{"include_usage": true}
	}
	if len(req.Tools) > 0 {
		payload["tools"] = toOpenAITools(req.Tools)
	}
	return payload
}

// toOpenAIMessages 转换消息。
func toOpenAIMessages(messages []Message) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		item := map[string]any{"role": msg.Role, "content": msg.Content}
		if msg.ToolCallID != "" {
			item["tool_call_id"] = msg.ToolCallID
		}
		if len(msg.ToolCalls) > 0 {
			calls := make([]map[string]any, 0, len(msg.ToolCalls))
			for _, call := range msg.ToolCalls {
				calls = append(calls, map[string]any{
					"id":   call.ID,
					"type": "function",
					"function": map[string]any{
						"name":      call.Name,
						"arguments": call.Arguments,
					},
				})
			}
			item["tool_calls"] = calls
		}
		out = append(out, item)
	}
	return out
}

// toOpenAITools 转换工具定义。
func toOpenAITools(tools []Tool) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		out = append(out, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        tool.Name,
				"description": tool.Description,
				"parameters":  tool.Parameters,
			},
		})
	}
	return out
}

// openAIResponse 是 OpenAI 非流式响应。
type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// toResponse 转换非流式响应。
func (r *openAIResponse) toResponse() (*Response, error) {
	if len(r.Choices) == 0 {
		return nil, fmt.Errorf("LLM 响应没有 choices")
	}
	choice := r.Choices[0]
	result := &Response{
		Content:      choice.Message.Content,
		FinishReason: choice.FinishReason,
		Usage:        Usage{PromptTokens: r.Usage.PromptTokens, CompletionTokens: r.Usage.CompletionTokens},
	}
	for _, call := range choice.Message.ToolCalls {
		result.ToolCalls = append(result.ToolCalls, ToolCall{
			ID:        call.ID,
			Name:      call.Function.Name,
			Arguments: call.Function.Arguments,
		})
	}
	return result, nil
}

// openAIStreamChunk 是 OpenAI 流式分片。
type openAIStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}
