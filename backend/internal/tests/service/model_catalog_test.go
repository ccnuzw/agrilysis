// Package service_test 覆盖模型类型/能力/上限的识别与证据来源。
package service_test

import (
	"encoding/json"
	"testing"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// boolValue 读取三态能力值，nil 表示未知。
func boolValue(value *bool) string {
	if value == nil {
		return "unknown"
	}
	if *value {
		return "true"
	}
	return "false"
}

// newRecognizer 构造带内嵌目录的识别器。
func newRecognizer(t *testing.T) *service.ModelRecognizer {
	t.Helper()
	catalog, err := llm.LoadFactsCatalog("")
	if err != nil {
		t.Fatalf("加载模型目录失败: %v", err)
	}
	return service.NewModelRecognizer(catalog)
}

func TestRecognizeUsesCatalogFacts(t *testing.T) {
	cases := []struct {
		name     string
		id       string
		wantType string
		wantCaps map[string]string
		wantCtx  int
		wantIn   int
		wantOut  int
	}{
		{
			name: "gpt-6.2-astra", id: "gpt-6.2-astra", wantType: model.ModelTypeChat,
			wantCaps: map[string]string{"vision": "true", "tools": "true", "reasoning": "true", "json_mode": "true", "streaming": "true"},
			wantCtx:  1050000, wantIn: 922000, wantOut: 128000,
		},
		{
			name: "gpt-6-astra", id: "gpt-6-astra", wantType: model.ModelTypeChat,
			wantCaps: map[string]string{"vision": "true", "tools": "true", "reasoning": "true", "json_mode": "true"},
			wantCtx:  1050000, wantIn: 922000, wantOut: 128000,
		},
		{
			name: "gpt-5.6-sol", id: "gpt-5.6-sol", wantType: model.ModelTypeChat,
			wantCaps: map[string]string{"vision": "true", "tools": "true", "reasoning": "true", "json_mode": "true"},
			wantCtx:  1050000, wantIn: 922000, wantOut: 128000,
		},
		{
			name: "gpt-6.2-sol", id: "gpt-6.2-sol", wantType: model.ModelTypeChat,
			wantCaps: map[string]string{"vision": "true", "tools": "true", "reasoning": "true", "json_mode": "true", "streaming": "true"},
			wantCtx:  1050000, wantIn: 922000, wantOut: 128000,
		},
		{
			name: "gpt-6-sol", id: "gpt-6-sol", wantType: model.ModelTypeChat,
			wantCaps: map[string]string{"vision": "true", "tools": "true", "reasoning": "true", "json_mode": "true"},
			wantCtx:  1050000, wantIn: 922000, wantOut: 128000,
		},
		{
			name: "gpt-6.1-sol", id: "gpt-6.1-sol", wantType: model.ModelTypeChat,
			wantCaps: map[string]string{"vision": "true", "tools": "true", "reasoning": "true", "json_mode": "true"},
			wantCtx:  1050000, wantIn: 922000, wantOut: 128000,
		},
		{
			name: "embedding", id: "text-embedding-3-large", wantType: model.ModelTypeEmbedding,
			wantCaps: map[string]string{"vision": "unknown", "tools": "unknown", "streaming": "unknown"},
			wantCtx:  8191, wantOut: 3072,
		},
	}
	recognizer := newRecognizer(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item := recognizer.Recognize(llm.ModelInfo{ID: tc.id})
			if item.ModelType != tc.wantType {
				t.Errorf("类型应为 %s，实际 %s", tc.wantType, item.ModelType)
			}
			assertCaps(t, item, tc.wantCaps)
			assertInt(t, "上下文", item.ContextWindow, tc.wantCtx)
			assertInt(t, "最大输出", item.MaxOutputTokens, tc.wantOut)
			record := decodeFacts(t, item)
			if record.Limits.Input != tc.wantIn {
				t.Errorf("最大输入应为 %d，实际 %d", tc.wantIn, record.Limits.Input)
			}
			if record.Source != "curated" {
				t.Errorf("来源应为 curated，实际 %s", record.Source)
			}
		})
	}
}

func TestRecognizeFamilyRuleDoesNotAssertUnsupported(t *testing.T) {
	recognizer := newRecognizer(t)
	item := recognizer.Recognize(llm.ModelInfo{ID: "codex-auto-review"})
	if item.ModelType != model.ModelTypeChat {
		t.Fatalf("codex 家族应识别为 chat，实际 %s", item.ModelType)
	}
	if boolValue(item.SupportsTools) != "true" || boolValue(item.SupportsReasoning) != "true" {
		t.Errorf("codex 家族应断言工具与推理，实际 tools=%s reasoning=%s",
			boolValue(item.SupportsTools), boolValue(item.SupportsReasoning))
	}
	if item.SupportsVision != nil {
		t.Errorf("没有证据的视觉能力必须保持未知，实际 %s", boolValue(item.SupportsVision))
	}
	record := decodeFacts(t, item)
	if record.Source != "family" || record.Confidence != "estimate" {
		t.Errorf("来源应为 family/estimate，实际 %s/%s", record.Source, record.Confidence)
	}
}

func TestRecognizePrivateModelStaysUnknown(t *testing.T) {
	recognizer := newRecognizer(t)
	item := recognizer.Recognize(llm.ModelInfo{ID: "my-private-model"})
	if item.ModelType != model.ModelTypeUnknown {
		t.Errorf("私有模型类型应为 unknown，实际 %s", item.ModelType)
	}
	for _, key := range []string{"vision", "tools", "reasoning", "streaming", "json_mode"} {
		fact, ok := item.CapabilityFacts[key]
		if ok && !fact.Value {
			t.Errorf("%s 不得被写成不支持", key)
		}
	}
}

func TestRecognizePrefersProviderDeclaration(t *testing.T) {
	recognizer := newRecognizer(t)
	item := recognizer.Recognize(llm.ModelInfo{
		ID:   "custom-model",
		Type: "embedding",
		Capabilities: map[string]*bool{
			model.CapabilityVision: new(false),
			"file_input":           new(true),
		},
		ContextWindow:    4096,
		MaxInputTokens:   2048,
		InputModalities:  []string{"text"},
		OutputModalities: []string{"embedding"},
	})
	if item.ModelType != model.ModelTypeEmbedding {
		t.Errorf("应使用供应商类型，实际 %s", item.ModelType)
	}
	if boolValue(item.SupportsVision) != "false" {
		t.Errorf("供应商显式声明的不支持应保留，实际 %s", boolValue(item.SupportsVision))
	}
	fact, ok := item.CapabilityFacts["file_input"]
	if !ok || !fact.Value || fact.Source != "provider" {
		t.Errorf("扩展能力应带 provider 来源，实际 %+v", fact)
	}
	if item.MetadataSource != model.MetadataSourceProvider {
		t.Errorf("元数据来源应为 provider，实际 %s", item.MetadataSource)
	}
	assertInt(t, "上下文", item.ContextWindow, 4096)
	if item.MaxInputTokens != 2048 {
		t.Errorf("最大输入应为 2048，实际 %d", item.MaxInputTokens)
	}
}

func TestDecorateFillsFactView(t *testing.T) {
	recognizer := newRecognizer(t)
	item := recognizer.Recognize(llm.ModelInfo{ID: "gpt-6.2-astra"})
	item.Metadata = map[string]any{
		"facts": map[string]any{
			"source": "curated",
			"limits": map[string]any{"context": 1050000, "input": 922000, "output": 128000},
			"status": "active",
			"capabilities": map[string]any{
				"vision": map[string]any{"value": true, "source": "curated"},
			},
		},
	}
	item.MaxInputTokens = 0
	item.CapabilityFacts = nil
	recognizer.Decorate(&item)
	if item.MaxInputTokens != 922000 {
		t.Errorf("Decorate 应回填最大输入，实际 %d", item.MaxInputTokens)
	}
	if item.CapabilityFacts["vision"].Source != "curated" {
		t.Errorf("Decorate 应回填能力证据，实际 %+v", item.CapabilityFacts["vision"])
	}
	if item.Status != "active" {
		t.Errorf("Decorate 应回填生命周期，实际 %s", item.Status)
	}
}

// assertCaps 断言能力三态。
func assertCaps(t *testing.T, item model.ProviderModel, want map[string]string) {
	t.Helper()
	values := map[string]*bool{
		"vision":    item.SupportsVision,
		"tools":     item.SupportsTools,
		"reasoning": item.SupportsReasoning,
		"json_mode": item.SupportsJSONMode,
		"streaming": item.SupportsStreaming,
	}
	for key, wantValue := range want {
		if got := boolValue(values[key]); got != wantValue {
			t.Errorf("%s 应为 %s，实际 %s", key, wantValue, got)
		}
	}
}

// assertInt 断言正整数指针的值。
func assertInt(t *testing.T, label string, value *int, want int) {
	t.Helper()
	got := 0
	if value != nil {
		got = *value
	}
	if got != want {
		t.Errorf("%s 应为 %d，实际 %d", label, want, got)
	}
}

// factsView 是测试用的 metadata.facts 投影。
type factsView struct {
	Source     string `json:"source"`
	Confidence string `json:"confidence"`
	Limits     struct {
		Context int `json:"context"`
		Input   int `json:"input"`
		Output  int `json:"output"`
	} `json:"limits"`
}

// decodeFacts 读出 metadata.facts。
func decodeFacts(t *testing.T, item model.ProviderModel) factsView {
	t.Helper()
	raw, ok := item.Metadata["facts"]
	if !ok {
		t.Fatalf("metadata 缺少 facts")
	}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("序列化 facts 失败: %v", err)
	}
	var view factsView
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatalf("解析 facts 失败: %v", err)
	}
	return view
}
