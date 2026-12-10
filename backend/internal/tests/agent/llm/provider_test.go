// Package llm_test 校验两种协议的请求转换、工具调用、流式分片与错误翻译。
package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
)

const testKey = "sk-test"

func newProvider(t *testing.T, protocol, baseURL string) llm.Provider {
	t.Helper()
	provider, err := llm.New(llm.Config{
		Protocol:         protocol,
		BaseURL:          baseURL,
		APIKey:           testKey,
		Model:            "test-model",
		Timeout:          5 * time.Second,
		MaxRetries:       0,
		MaxTokens:        128,
		MaxResponseBytes: 1 << 20,
	})
	if err != nil {
		t.Fatalf("构造 Provider 失败: %v", err)
	}
	return provider
}

// wantCode 断言业务错误码。
func wantCode(t *testing.T, err error, code int) {
	t.Helper()
	var e *errcode.Error
	if !errors.As(err, &e) {
		t.Fatalf("应为业务错误，实际: %v", err)
	}
	if e.Code != code {
		t.Fatalf("错误码应为 %d，实际 %d", code, e.Code)
	}
}

func TestOpenAIChatWithToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("路径不对: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("鉴权头不对: %s", r.Header.Get("Authorization"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("请求不是 JSON: %v", err)
		}
		if body["model"] != "test-model" {
			t.Errorf("模型不对: %v", body["model"])
		}
		if _, ok := body["tools"]; !ok {
			t.Error("工具定义没有传上去")
		}
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","function":{"name":"get_weather","arguments":"{\"city\":\"北京\"}"}}]},"finish_reason":"tool_calls"}],
			"usage":{"prompt_tokens":10,"completion_tokens":5}
		}`))
	}))
	defer server.Close()

	provider := newProvider(t, llm.ProtocolOpenAI, server.URL)
	resp, err := provider.Chat(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "天气"}},
		Tools: []llm.Tool{{
			Name:        "get_weather",
			Description: "查天气",
			Parameters:  json.RawMessage(`{"type":"object"}`),
		}},
	})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "get_weather" {
		t.Fatalf("工具调用解析不对: %+v", resp.ToolCalls)
	}
	if resp.Usage.PromptTokens != 10 || resp.Usage.CompletionTokens != 5 {
		t.Errorf("usage 不对: %+v", resp.Usage)
	}
}

func TestAnthropicChatWithToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("路径不对: %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != testKey {
			t.Errorf("鉴权头不对: %s", r.Header.Get("x-api-key"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("请求不是 JSON: %v", err)
		}
		if body["system"] != "你是助手" {
			t.Errorf("system 没合并: %v", body["system"])
		}
		_, _ = w.Write([]byte(`{
			"content":[{"type":"text","text":"我查一下"},{"type":"tool_use","id":"tool_1","name":"get_weather","input":{"city":"北京"}}],
			"stop_reason":"tool_use",
			"usage":{"input_tokens":12,"output_tokens":7}
		}`))
	}))
	defer server.Close()

	provider := newProvider(t, llm.ProtocolAnthropic, server.URL)
	resp, err := provider.Chat(context.Background(), llm.Request{
		Messages: []llm.Message{
			{Role: "system", Content: "你是助手"},
			{Role: "user", Content: "天气"},
		},
		Tools: []llm.Tool{{
			Name:        "get_weather",
			Description: "查天气",
			Parameters:  json.RawMessage(`{"type":"object"}`),
		}},
	})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if resp.Content != "我查一下" {
		t.Errorf("文本解析不对: %q", resp.Content)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Arguments != `{"city":"北京"}` {
		t.Fatalf("工具调用解析不对: %+v", resp.ToolCalls)
	}
}

func TestOpenAIStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2}}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := newProvider(t, llm.ProtocolOpenAI, server.URL)
	var deltas []string
	resp, err := provider.Stream(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
	}, func(delta llm.Delta) error {
		deltas = append(deltas, delta.Content)
		return nil
	})
	if err != nil {
		t.Fatalf("流式调用失败: %v", err)
	}
	if resp.Content != "你好" || strings.Join(deltas, "") != "你好" {
		t.Errorf("流式内容不对: %q / %v", resp.Content, deltas)
	}
	if resp.Usage.CompletionTokens != 2 {
		t.Errorf("usage 不对: %+v", resp.Usage)
	}
}

func TestAnthropicStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":4}}}\n\n")
		_, _ = fmt.Fprint(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n\n")
		_, _ = fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"你好\"}}\n\n")
		_, _ = fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":2}}\n\n")
	}))
	defer server.Close()

	provider := newProvider(t, llm.ProtocolAnthropic, server.URL)
	var text string
	resp, err := provider.Stream(context.Background(), llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
	}, func(delta llm.Delta) error {
		text += delta.Content
		return nil
	})
	if err != nil {
		t.Fatalf("流式调用失败: %v", err)
	}
	if resp.Content != "你好" || text != "你好" {
		t.Errorf("流式内容不对: %q / %q", resp.Content, text)
	}
	if resp.Usage.PromptTokens != 4 || resp.Usage.CompletionTokens != 2 {
		t.Errorf("usage 不对: %+v", resp.Usage)
	}
}

func TestRetriesRateLimit(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	provider, err := llm.New(llm.Config{
		Protocol:         llm.ProtocolOpenAI,
		BaseURL:          server.URL,
		APIKey:           testKey,
		Model:            "test-model",
		Timeout:          5 * time.Second,
		MaxRetries:       1,
		MaxTokens:        32,
		MaxResponseBytes: 1 << 20,
	})
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	resp, err := provider.Chat(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("重试后应成功: %v", err)
	}
	if calls != 2 || resp.Content != "ok" {
		t.Errorf("重试次数或内容不对: calls=%d content=%q", calls, resp.Content)
	}
}

func TestMapsAuthError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad key"}`))
	}))
	defer server.Close()

	provider := newProvider(t, llm.ProtocolOpenAI, server.URL)
	_, err := provider.Chat(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Content: "hi"}}})
	wantCode(t, err, errcode.ErrLLMAuth.Code)
}

func TestListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("路径不对: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"},{"id":"m2"}]}`))
	}))
	defer server.Close()

	models, err := newProvider(t, llm.ProtocolOpenAI, server.URL).ListModels(context.Background())
	if err != nil {
		t.Fatalf("拉模型失败: %v", err)
	}
	if len(models) != 2 || models[0].ID != "m1" {
		t.Errorf("模型列表不对: %+v", models)
	}
}

func TestAnthropicListModelsParsesCapabilities(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("路径不对: %s", r.URL.Path)
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Error("缺少 anthropic-version 头")
		}
		_, _ = w.Write([]byte(`{"data":[{
			"type":"model",
			"id":"claude-opus-5-5",
			"display_name":"Claude Opus 5.5",
			"created_at":"2026-09-22T00:00:00Z",
			"lifecycle":"active",
			"line":"opus",
			"max_input_tokens":922000,
			"max_tokens":128000,
			"capabilities":{
				"image_input":{"supported":true},
				"pdf_input":{"supported":true},
				"structured_outputs":{"supported":true},
				"thinking":{"supported":true,"types":{"enabled":{"supported":true}}},
				"server_tools":{"supported":true,"web_search":{"supported":true},"code_execution":{"supported":false}}
			}
		}],"has_more":false,"last_id":"claude-opus-5-5"}`))
	}))
	defer server.Close()

	models, err := newProvider(t, llm.ProtocolAnthropic, server.URL).ListModels(context.Background())
	if err != nil {
		t.Fatalf("拉模型失败: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("模型数量不对: %d", len(models))
	}
	info := models[0]
	if info.Name != "Claude Opus 5.5" || info.Line != "opus" || info.Status != "active" {
		t.Errorf("基础元数据不对: %+v", info)
	}
	if info.MaxInputTokens != 922000 || info.MaxOutputTokens != 128000 {
		t.Errorf("上限不对: input=%d output=%d", info.MaxInputTokens, info.MaxOutputTokens)
	}
	assertCapability(t, info, "vision", true)
	assertCapability(t, info, "json_mode", true)
	assertCapability(t, info, "reasoning", true)
	assertCapability(t, info, "file_input", true)
	assertCapability(t, info, "web_search", true)
	assertCapability(t, info, "code_execution", false)
}

func TestOpenAIListModelsReadsLifecycle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"object":"list","data":[
			{"id":"gpt-4o","object":"model","created":1715367049,"owned_by":"openai","shutdown_date":null},
			{"id":"gpt-5-pro","object":"model","created":1740000000,"owned_by":"openai","shutdown_date":"2026-12-11"}
		]}`))
	}))
	defer server.Close()

	models, err := newProvider(t, llm.ProtocolOpenAI, server.URL).ListModels(context.Background())
	if err != nil {
		t.Fatalf("拉模型失败: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("模型数量不对: %d", len(models))
	}
	if models[0].Status != "" || models[0].ReleasedAt == "" {
		t.Errorf("未下线模型状态应为空且带发布时间: %+v", models[0])
	}
	if models[1].Status != "deprecated" {
		t.Errorf("带下线日期的模型应标 deprecated，实际 %q", models[1].Status)
	}
	if models[0].Capabilities != nil {
		t.Errorf("OpenAI 未声明能力时必须是空表，不能伪造: %+v", models[0].Capabilities)
	}
}

// assertCapability 断言供应商声明的三态能力。
func assertCapability(t *testing.T, info llm.ModelInfo, key string, want bool) {
	t.Helper()
	value, ok := info.Capabilities[key]
	if !ok || value == nil {
		t.Fatalf("能力 %s 缺失", key)
	}
	if *value != want {
		t.Errorf("能力 %s 应为 %v，实际 %v", key, want, *value)
	}
}

func TestParseModelRef(t *testing.T) {
	cases := []struct {
		id      string
		family  string
		major   int
		minor   int
		variant string
	}{
		{"gpt-6", "gpt", 6, 0, ""},
		{"gpt-6.2-astra", "gpt", 6, 2, "astra"},
		{"gpt-4o", "gpt", 4, 0, "o"},
		{"claude-3-5-sonnet-20241022", "claude", 3, 5, "sonnet"},
		{"claude-opus-5-5", "claude", 5, 5, "opus"},
		{"qwen2.5-vl-72b", "qwen", 2, 5, "vl-72b"},
		{"o3", "o", 3, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			ref := llm.ParseModelRef(tc.id)
			if ref.Family != tc.family || ref.Version[0] != tc.major || ref.Version[1] != tc.minor {
				t.Errorf("解析 %s 得到 %+v", tc.id, ref)
			}
		})
	}
}
