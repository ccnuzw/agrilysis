package llm

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// embeddedFacts 是随二进制发布的模型元数据目录。
//
// 数据由 models.dev（MIT）裁剪生成，只保留本项目常用供应商；运行期不联网。
//
//go:embed facts_catalog.json
var embeddedFacts []byte

// 版本与快照后缀。
var (
	// dateSuffixRe 匹配模型 ID 结尾的快照日期，例如 -20241022 或 -2024-08-06。
	dateSuffixRe = regexp.MustCompile(`-\d{4}-?\d{2}-?\d{2}$`)
	// versionRe 匹配第一段版本号，例如 6、6.2、3-5。
	versionRe = regexp.MustCompile(`(\d+)(?:[.-](\d+))?`)
	// familyPrefixes 按长度降序匹配，避免 gpt 抢先于 gpt-image。
	//
	//nolint:gochecknoglobals // 只读词表，等价于常量
	familyPrefixes = []string{
		"text-embedding", "stable-diffusion", "gpt-image", "bge-reranker",
		"deepseek", "claude", "gemini", "gemma", "mistral", "mixtral",
		"llama", "qwen", "qwq", "glm", "kimi", "moonshot", "grok",
		"command", "ernie", "hunyuan", "doubao", "minimax", "step",
		"nova", "titan", "phi", "nemotron", "internlm", "codex",
		"whisper", "dall-e", "sora", "seedream", "flux", "imagen",
		"gpt", "o", "yi", "abab", "spark", "baichuan",
	}
)

// ModelRef 是模型 ID 的结构化解析结果。
type ModelRef struct {
	// Family 是模型家族，例如 gpt / claude / codex。
	Family string
	// Version 是主、次版本号；没有版本时为零值。
	Version [2]int
	// HasVersion 表示是否解析出版本号。
	HasVersion bool
	// Variant 是版本号之外的特征词，例如 astra / vl / opus。
	Variant string
	// Raw 是原始模型 ID。
	Raw string
}

// FactsLimits 是模型的三类 token 上限。
type FactsLimits struct {
	// Context 是总上下文窗口。
	Context int `json:"context,omitempty"`
	// Input 是最大输入 token 数。
	Input int `json:"input,omitempty"`
	// Output 是最大输出 token 数。
	Output int `json:"output,omitempty"`
}

// ReasoningOption 是目录声明的推理控制项。
type ReasoningOption struct {
	// Type 取值：effort / budget_tokens / toggle。
	Type string `json:"type"`
	// Values 是 effort 档位。
	Values []string `json:"values,omitempty"`
	// Min / Max 是 token 预算范围。
	Min int `json:"min,omitempty"`
	Max int `json:"max,omitempty"`
}

// FactsCost 是每百万 token 的价格。
type FactsCost struct {
	// Input 是输入价格。
	Input *float64 `json:"input,omitempty"`
	// Output 是输出价格。
	Output *float64 `json:"output,omitempty"`
}

// Fact 是一条可用的模型事实。
type Fact struct {
	// Name 是展示名。
	Name string
	// Type 是模型类型。
	Type string
	// Limits 是三类 token 上限。
	Limits FactsLimits
	// InputModalities / OutputModalities 是输入、输出模态。
	InputModalities  []string
	OutputModalities []string
	// Capabilities 是目录确认支持的能力，未出现的键表示未知。
	Capabilities map[string]bool
	// Params 是请求参数策略。
	Params map[string]any
	// ReasoningOptions 是推理控制项。
	ReasoningOptions []ReasoningOption
	// Cost 是价格。
	Cost *FactsCost
	// Status 是生命周期：active / deprecated / retired。
	Status string
	// Source 是事实来源：curated（精确条目）或 family（家族规则）。
	Source string
	// Confidence 是置信度：exact 或 estimate。
	Confidence string
}

// FamilyRule 是家族级兜底规则；只能给出支持性断言或上限估计。
type FamilyRule struct {
	// Family 是家族名。
	Family string `json:"family"`
	// MinVersion / MaxVersion 是版本区间，MaxVersion 开区间。
	MinVersion []int `json:"min_version,omitempty"`
	MaxVersion []int `json:"max_version,omitempty"`
	// VariantContains 要求 Variant 含任一子串。
	VariantContains []string `json:"variant_contains,omitempty"`
	// Type 是模型类型；空表示 chat。
	Type string `json:"type,omitempty"`
	// Capabilities 是家族级支持性断言。
	Capabilities map[string]bool `json:"capabilities,omitempty"`
	// Limits 是家族级上限估计。
	Limits FactsLimits `json:"limits,omitempty"`
	// Params 是家族级参数策略。
	Params map[string]any `json:"params,omitempty"`
}

// factsFile 是目录文件结构。
type factsFile struct {
	Schema        int                     `json:"schema"`
	GeneratedFrom map[string]string       `json:"generated_from"`
	Families      []FamilyRule            `json:"families"`
	Models        map[string]catalogEntry `json:"models"`
}

// catalogEntry 是目录中的一个模型条目。
type catalogEntry struct {
	Provider         string            `json:"provider"`
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Type             string            `json:"type"`
	Limits           FactsLimits       `json:"limits"`
	Modalities       catalogModalities `json:"modalities"`
	Capabilities     map[string]bool   `json:"capabilities"`
	Status           string            `json:"status"`
	ReleaseDate      string            `json:"release_date"`
	ReasoningOptions []ReasoningOption `json:"reasoning_options"`
	Params           map[string]any    `json:"params"`
	Cost             *FactsCost        `json:"cost"`
}

// catalogModalities 是输入、输出模态。
type catalogModalities struct {
	Input  []string `json:"input"`
	Output []string `json:"output"`
}

// FactsCatalog 是只读的模型元数据目录。
type FactsCatalog struct {
	models   map[string]Fact
	families []FamilyRule
}

// LoadFactsCatalog 加载目录；path 为空时使用内嵌数据。
//
// 传入 path 只用于运维覆盖（llm.facts_catalog_path），文件结构与内嵌数据一致。
func LoadFactsCatalog(path string) (*FactsCatalog, error) {
	raw := embeddedFacts
	if path != "" {
		data, err := os.ReadFile(path) // #nosec G304 -- 路径来自管理员配置，用于覆盖内嵌目录
		if err != nil {
			return nil, fmt.Errorf("读取模型目录失败: %w", err)
		}
		raw = data
	}
	var file factsFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("解析模型目录失败: %w", err)
	}
	catalog := &FactsCatalog{
		models:   make(map[string]Fact, len(file.Models)),
		families: file.Families,
	}
	for key, entry := range file.Models {
		catalog.models[normalizeFactKey(key)] = Fact{
			Name:             entry.Name,
			Type:             entry.Type,
			Limits:           entry.Limits,
			InputModalities:  entry.Modalities.Input,
			OutputModalities: entry.Modalities.Output,
			Capabilities:     entry.Capabilities,
			Params:           entry.Params,
			ReasoningOptions: entry.ReasoningOptions,
			Cost:             entry.Cost,
			Status:           entry.Status,
			Source:           "curated",
			Confidence:       "exact",
		}
	}
	return catalog, nil
}

// Lookup 先查精确条目，再按家族与版本兜底；都没有返回 false。
func (c *FactsCatalog) Lookup(modelID string) (Fact, bool) {
	if c == nil {
		return Fact{}, false
	}
	key := normalizeFactKey(modelID)
	if fact, ok := c.models[key]; ok {
		return fact, true
	}
	ref := ParseModelRef(modelID)
	for i := range c.families {
		if c.families[i].matches(ref) {
			return c.families[i].fact(), true
		}
	}
	return Fact{}, false
}

// matches 判断家族规则是否命中。
func (r *FamilyRule) matches(ref ModelRef) bool {
	if r.Family == "" || r.Family != ref.Family {
		return false
	}
	if len(r.MinVersion) > 0 && !ref.atLeast(r.MinVersion) {
		return false
	}
	if len(r.MaxVersion) > 0 && ref.atLeast(r.MaxVersion) {
		return false
	}
	if len(r.VariantContains) == 0 {
		return true
	}
	for _, want := range r.VariantContains {
		if strings.Contains(ref.Variant, want) || strings.Contains(strings.ToLower(ref.Raw), want) {
			return true
		}
	}
	return false
}

// fact 把家族规则转成事实；家族规则只代表估计。
func (r *FamilyRule) fact() Fact {
	modelType := r.Type
	if modelType == "" {
		modelType = "chat"
	}
	return Fact{
		Type:         modelType,
		Limits:       r.Limits,
		Capabilities: r.Capabilities,
		Params:       r.Params,
		Status:       "active",
		Source:       "family",
		Confidence:   "estimate",
	}
}

// ParseModelRef 把模型 ID 解析成家族、版本与特征词。
func ParseModelRef(rawID string) ModelRef {
	id := NormalizeModelID(rawID)
	ref := ModelRef{Raw: rawID}
	if id == "" {
		return ref
	}
	family, rest := splitFamily(id)
	ref.Family = family
	ref.Version, ref.HasVersion, ref.Variant = parseVersion(rest)
	return ref
}

// NormalizeModelID 去掉供应商前缀、微调前缀、标签与快照日期。
func NormalizeModelID(raw string) string {
	id := strings.ToLower(strings.TrimSpace(raw))
	if index := strings.LastIndex(id, "/"); index >= 0 && index < len(id)-1 {
		id = id[index+1:]
	}
	id = strings.TrimPrefix(id, "ft:")
	if index := strings.Index(id, ":"); index >= 0 {
		id = id[:index]
	}
	return dateSuffixRe.ReplaceAllString(id, "")
}

// normalizeFactKey 生成目录查表键。
func normalizeFactKey(raw string) string {
	return NormalizeModelID(raw)
}

// splitFamily 取出家族名与剩余部分。
func splitFamily(id string) (string, string) {
	for _, prefix := range familyPrefixes {
		if !strings.HasPrefix(id, prefix) {
			continue
		}
		if prefix == "o" {
			// o1 / o3 / o4 这类家族后面必须紧跟数字，避免误伤 openai-* 等 ID。
			if len(id) < 2 || id[1] < '0' || id[1] > '9' {
				continue
			}
		}
		return prefix, id[len(prefix):]
	}
	if index := strings.IndexAny(id, "-."); index > 0 {
		return id[:index], id[index:]
	}
	return id, ""
}

// parseVersion 从家族后的剩余部分解析版本与特征词。
func parseVersion(rest string) (version [2]int, ok bool, variant string) {
	match := versionRe.FindStringSubmatchIndex(rest)
	if match == nil {
		return version, false, cleanVariant(rest)
	}
	version = parseVersionNumbers(submatch(rest, match[2], match[3]), submatch(rest, match[4], match[5]))
	variant = cleanVariant(strings.Replace(rest, submatch(rest, match[0], match[1]), "", 1))
	// 4o 视为 4.0 的 o 变体。
	if tail := rest[match[1]:]; strings.HasPrefix(tail, "o") {
		variant = cleanVariant(strings.TrimPrefix(tail, "o") + "-o")
	}
	return version, true, variant
}

// submatch 安全截取子匹配，未匹配的组返回空串。
func submatch(raw string, start, end int) string {
	if start < 0 || end < 0 || end > len(raw) {
		return ""
	}
	return raw[start:end]
}

// parseVersionNumbers 把主次版本字符串转成数字。
func parseVersionNumbers(major, minor string) [2]int {
	first, _ := strconv.Atoi(major)
	second := 0
	if minor != "" {
		second, _ = strconv.Atoi(minor)
	}
	return [2]int{first, second}
}

// cleanVariant 去掉分隔符并合并剩余特征词。
func cleanVariant(raw string) string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '-' || r == '.' || r == '_' || r == ' '
	})
	return strings.Join(parts, "-")
}

// atLeast 判断版本是否不低于给定阈值。
func (r ModelRef) atLeast(threshold []int) bool {
	if !r.HasVersion {
		return false
	}
	major, minor := 0, 0
	if len(threshold) > 0 {
		major = threshold[0]
	}
	if len(threshold) > 1 {
		minor = threshold[1]
	}
	if r.Version[0] != major {
		return r.Version[0] > major
	}
	return r.Version[1] >= minor
}
