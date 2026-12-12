package model

import "time"

// 数据来源态取值（对应宪法 §6.2 的 data_mode）。
const (
	// AgriDataModeSimulated 仿真态：不含真实数据，用于沙盘与培训。
	AgriDataModeSimulated = "simulated"
	// AgriDataModeShadow 影子态：只进聚合量。
	AgriDataModeShadow = "shadow"
	// AgriDataModeImported 结构化导入态。
	AgriDataModeImported = "imported"
	// AgriDataModeConnected 接续态：对接业务系统。
	AgriDataModeConnected = "connected"
)

// 观点取值（方向 / 作者类型 / 状态）。
const (
	// AgriDirectionLong 看多。
	AgriDirectionLong = "long"
	// AgriDirectionShort 看空。
	AgriDirectionShort = "short"
	// AgriDirectionNeutral 中性。
	AgriDirectionNeutral = "neutral"

	// AgriAuthorHuman 人工观点。
	AgriAuthorHuman = "human"
	// AgriAuthorAI 模型起草的观点。
	AgriAuthorAI = "ai"
	// AgriAuthorHybrid 人机协同。
	AgriAuthorHybrid = "hybrid"

	// AgriViewStatusDraft 草稿（未落库前只存在于响应里）。
	AgriViewStatusDraft = "draft"
	// AgriViewStatusActive 生效中。
	AgriViewStatusActive = "active"
	// AgriViewStatusExpired 已过期。
	AgriViewStatusExpired = "expired"
	// AgriViewStatusInvalidated 已失效。
	AgriViewStatusInvalidated = "invalidated"
)

// 决策取值（类型 / 动作 / 状态）。
const (
	// AgriDecisionPurchase 采购决策。
	AgriDecisionPurchase = "purchase"
	// AgriDecisionHedge 套保决策。
	AgriDecisionHedge = "hedge"

	// AgriActionBuy 买入。
	AgriActionBuy = "buy"
	// AgriActionSell 卖出。
	AgriActionSell = "sell"
	// AgriActionHold 持有观望。
	AgriActionHold = "hold"
	// AgriActionHedge 套保。
	AgriActionHedge = "hedge"

	// AgriDecisionProposed 已提议。
	AgriDecisionProposed = "proposed"
	// AgriDecisionApproved 已批准。
	AgriDecisionApproved = "approved"
	// AgriDecisionExecuted 已执行。
	AgriDecisionExecuted = "executed"
	// AgriDecisionCancelled 已取消。
	AgriDecisionCancelled = "canceled"
)

// IsValidAgriDataMode 判断数据来源态是否合法。
func IsValidAgriDataMode(mode string) bool {
	switch mode {
	case AgriDataModeSimulated, AgriDataModeShadow, AgriDataModeImported, AgriDataModeConnected:
		return true
	default:
		return false
	}
}

// IsValidAgriDirection 判断观点方向是否合法。
func IsValidAgriDirection(dir string) bool {
	return dir == AgriDirectionLong || dir == AgriDirectionShort || dir == AgriDirectionNeutral
}

// IsValidAgriAuthor 判断作者类型是否合法。
func IsValidAgriAuthor(author string) bool {
	return author == AgriAuthorHuman || author == AgriAuthorAI || author == AgriAuthorHybrid
}

// IsValidAgriDecisionType 判断决策类型是否合法。
func IsValidAgriDecisionType(t string) bool {
	return t == AgriDecisionPurchase || t == AgriDecisionHedge
}

// IsValidAgriAction 判断决策动作是否合法。
func IsValidAgriAction(action string) bool {
	switch action {
	case AgriActionBuy, AgriActionSell, AgriActionHold, AgriActionHedge:
		return true
	default:
		return false
	}
}

// AgriObservation 是一次价格观测（事实账）。只追加、不原地修改；修正另起一行。
type AgriObservation struct {
	// ID 是主键。
	ID uint64 `gorm:"primaryKey;column:id" json:"id"`
	// SeriesKey 是序列键（品种 × 地区 × 口径 × 来源 × 频率）。
	SeriesKey string `gorm:"column:series_key" json:"series_key"`
	// Instrument 是受控品种。
	Instrument string `gorm:"column:instrument" json:"instrument"`
	// Region 是产区 / 港口 / 销区。
	Region string `gorm:"column:region" json:"region"`
	// Unit 是计价单位。
	Unit string `gorm:"column:unit" json:"unit"`
	// Value 是观测值。
	Value float64 `gorm:"column:value" json:"value"`
	// BusinessTime 是发生时间。
	BusinessTime time.Time `gorm:"column:business_time" json:"business_time"`
	// KnowledgeTime 是知晓时间（落库即知晓）。
	KnowledgeTime time.Time `gorm:"column:knowledge_time" json:"knowledge_time"`
	// Source 是来源标识。
	Source string `gorm:"column:source" json:"source"`
	// DataMode 是来源态。
	DataMode string `gorm:"column:data_mode" json:"data_mode"`
	// QualityFlag 是质量标记，空表示无异常。
	QualityFlag string `gorm:"column:quality_flag" json:"quality_flag"`
	// CreatedBy 是录入者 ID。
	CreatedBy uint64 `gorm:"column:created_by" json:"created_by"`
	// CreatedAt 是落库时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名。
func (AgriObservation) TableName() string { return "agri_observations" }

// AgriIndicator 是由观测算出的派生值（可重算、每次新插一行）。
type AgriIndicator struct {
	// ID 是主键。
	ID uint64 `gorm:"primaryKey;column:id" json:"id"`
	// Code 是指标编码。
	Code string `gorm:"column:code" json:"code"`
	// Instrument 是品种。
	Instrument string `gorm:"column:instrument" json:"instrument"`
	// Value 是指标值。
	Value float64 `gorm:"column:value" json:"value"`
	// Unit 是单位。
	Unit string `gorm:"column:unit" json:"unit"`
	// BusinessTime 是业务时间。
	BusinessTime time.Time `gorm:"column:business_time" json:"business_time"`
	// DataMode 是计算输入的来源态（simulated / shadow / imported / connected）。
	DataMode string `gorm:"column:data_mode" json:"data_mode"`
	// FormulaVersion 是公式版本。
	FormulaVersion string `gorm:"column:formula_version" json:"formula_version"`
	// InputObservationIDs 是输入观测 ID，用于血缘回溯。
	InputObservationIDs []uint64 `gorm:"column:input_observation_ids;serializer:json" json:"input_observation_ids"`
	// Params 是计算参数快照。
	Params map[string]any `gorm:"column:params;serializer:json" json:"params"`
	// ComputedAt 是计算时间。
	ComputedAt time.Time `gorm:"column:computed_at" json:"computed_at"`
	// CreatedBy 是计算发起者 ID。
	CreatedBy uint64 `gorm:"column:created_by" json:"created_by"`
	// CreatedAt 是落库时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名。
func (AgriIndicator) TableName() string { return "agri_indicators" }

// AgriView 是一条结构化判断（观点账）。
type AgriView struct {
	// ID 是主键。
	ID uint64 `gorm:"primaryKey;column:id" json:"id"`
	// Instrument 是品种。
	Instrument string `gorm:"column:instrument" json:"instrument"`
	// Dimension 是判断维度（本例为 region_spread）。
	Dimension string `gorm:"column:dimension" json:"dimension"`
	// Direction 是方向：long / short / neutral。
	Direction string `gorm:"column:direction" json:"direction"`
	// WindowStart 是判断时间窗起点。
	WindowStart time.Time `gorm:"column:window_start" json:"window_start"`
	// WindowEnd 是判断时间窗终点。
	WindowEnd time.Time `gorm:"column:window_end" json:"window_end"`
	// Confidence 是置信度，[0,1]。
	Confidence float64 `gorm:"column:confidence" json:"confidence"`
	// Grounding 是依据引用（observation:<id> / indicator:<id>），用于回溯。
	Grounding []string `gorm:"column:grounding;serializer:json" json:"grounding"`
	// InvalidationCondition 是失效条件。
	InvalidationCondition string `gorm:"column:invalidation_condition" json:"invalidation_condition"`
	// AuthorType 是作者类型：human / ai / hybrid。
	AuthorType string `gorm:"column:author_type" json:"author_type"`
	// Status 是状态：draft / active / expired / invalidated。
	Status string `gorm:"column:status" json:"status"`
	// Result 是结果备注。
	Result string `gorm:"column:result" json:"result"`
	// CreatedBy 是创建者 ID。
	CreatedBy uint64 `gorm:"column:created_by" json:"created_by"`
	// CreatedAt 是创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名。
func (AgriView) TableName() string { return "agri_views" }

// AgriDecision 是一条与经营动作绑定的决策（决策账）。
type AgriDecision struct {
	// ID 是主键。
	ID uint64 `gorm:"primaryKey;column:id" json:"id"`
	// DecisionType 是决策类型：purchase / hedge。
	DecisionType string `gorm:"column:decision_type" json:"decision_type"`
	// LinkedViewIDs 是关联的观点 ID。
	LinkedViewIDs []uint64 `gorm:"column:linked_view_ids;serializer:json" json:"linked_view_ids"`
	// Action 是动作：buy / sell / hold / hedge。
	Action string `gorm:"column:action" json:"action"`
	// Size 是数量。
	Size float64 `gorm:"column:size" json:"size"`
	// Unit 是数量单位。
	Unit string `gorm:"column:unit" json:"unit"`
	// BookImpact 是头寸影响快照。
	BookImpact map[string]any `gorm:"column:book_impact;serializer:json" json:"book_impact"`
	// Status 是状态：proposed / approved / executed / canceled。
	Status string `gorm:"column:status" json:"status"`
	// Outcome 是结果备注。
	Outcome string `gorm:"column:outcome" json:"outcome"`
	// CreatedBy 是创建者 ID。
	CreatedBy uint64 `gorm:"column:created_by" json:"created_by"`
	// CreatedAt 是创建时间。
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 指定表名。
func (AgriDecision) TableName() string { return "agri_decisions" }

// AgriIngestReq 是录入一条观测的请求。
type AgriIngestReq struct {
	// SeriesKey 是序列键。
	SeriesKey string `json:"series_key" binding:"required" label:"序列"`
	// Instrument 是品种。
	Instrument string `json:"instrument" binding:"required" label:"品种"`
	// Region 是地区。
	Region string `json:"region" binding:"required" label:"地区"`
	// Unit 是单位。
	Unit string `json:"unit" binding:"required" label:"单位"`
	// Value 是数值；nil 表示未提供，与显式零值区分。
	Value *float64 `json:"value" binding:"required" label:"数值"`
	// BusinessTime 是发生时间（RFC3339）。
	BusinessTime time.Time `json:"business_time" label:"业务时间"`
	// Source 是来源。
	Source string `json:"source"`
	// DataMode 是来源态，空默认 imported。
	DataMode string `json:"data_mode"`
}

// AgriSpreadReq 是计算区域价差（A − B）的请求。
type AgriSpreadReq struct {
	// SeriesA 是作为被减数的现货序列。
	SeriesA string `json:"series_a" binding:"required" label:"A 序列"`
	// SeriesB 是作为减数的现货序列。
	SeriesB string `json:"series_b" binding:"required" label:"B 序列"`
	// AsOf 是可选的计算基准时点（默认现在）。
	AsOf *time.Time `json:"as_of"`
}

// AgriDraftReq 是 Copilot 起草观点的请求（不落库）。
type AgriDraftReq struct {
	// IndicatorID 是选中的指标。
	IndicatorID uint64 `json:"indicator_id" binding:"required" label:"指标"`
	// Direction 是方向。
	Direction string `json:"direction" binding:"required" label:"方向"`
	// NaturalLanguage 是用户的自然语言想法（可选，仅记录）。
	NaturalLanguage string `json:"natural_language"`
}

// AgriCreateViewReq 是确认落库一条观点的请求。
type AgriCreateViewReq struct {
	// Instrument 是品种。
	Instrument string `json:"instrument" binding:"required" label:"品种"`
	// Dimension 是维度。
	Dimension string `json:"dimension" binding:"required" label:"维度"`
	// Direction 是方向。
	Direction string `json:"direction" binding:"required" label:"方向"`
	// WindowStart 是时间窗起点。
	WindowStart time.Time `json:"window_start" label:"时间窗起点"`
	// WindowEnd 是时间窗终点。
	WindowEnd time.Time `json:"window_end" label:"时间窗终点"`
	// Confidence 是置信度；nil 表示未提供，与显式零值区分。
	Confidence *float64 `json:"confidence" label:"置信度"`
	// Grounding 是依据引用。
	Grounding []string `json:"grounding" binding:"required" label:"依据"`
	// InvalidationCondition 是失效条件。
	InvalidationCondition string `json:"invalidation_condition" binding:"required" label:"失效条件"`
	// AuthorType 是作者类型，空默认 human。
	AuthorType string `json:"author_type"`
}

// AgriCreateDecisionReq 是创建决策的请求。
type AgriCreateDecisionReq struct {
	// DecisionType 是决策类型。
	DecisionType string `json:"decision_type" binding:"required" label:"决策类型"`
	// LinkedViewIDs 是关联观点。
	LinkedViewIDs []uint64 `json:"linked_view_ids" binding:"required" label:"关联观点"`
	// Action 是动作。
	Action string `json:"action" binding:"required" label:"动作"`
	// Size 是数量。
	Size float64 `json:"size"`
	// Unit 是单位。
	Unit string `json:"unit"`
	// BookImpact 是头寸影响。
	BookImpact map[string]any `json:"book_impact"`
}

// AgriViewLineage 是一页纸里一条观点及其指标、观测的血缘。
type AgriViewLineage struct {
	// View 是观点。
	View AgriView `json:"view"`
	// Indicators 是该观点引用的指标。
	Indicators []AgriIndicator `json:"indicators"`
	// Observations 是该观点回溯到的原子观测。
	Observations []AgriObservation `json:"observations"`
}

// AgriOnePager 是一条决策的可复现一页纸快照。
type AgriOnePager struct {
	// GeneratedAt 是生成时间。
	GeneratedAt time.Time `json:"generated_at"`
	// Decision 是决策本身。
	Decision AgriDecision `json:"decision"`
	// Views 是关联观点及其完整血缘。
	Views []AgriViewLineage `json:"views"`
}
