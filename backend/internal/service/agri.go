package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/claim"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
)

const (
	// defaultDraftConfidence 是 Copilot 起草时的默认置信度。
	defaultDraftConfidence = 0.6
	// defaultInvalidation 是区域价差观点的默认失效条件模板。
	defaultInvalidation = "区域价差回落至 0 以下，或任一现货序列缺失超过 1 个交易日"
	// regionSpreadCode 是区域价差指标编码。
	regionSpreadCode = "corn_region_spread"
	// maxFutureBusinessTime 允许业务时间超前于当前时间 24 小时，吸收时区与客户端时钟偏差。
	maxFutureBusinessTime = 24 * time.Hour
)

// AgriRepository 是农产品切片所需的数据能力，由 service 声明（A2）。
type AgriRepository interface {
	// CreateObservation 追加观测。
	CreateObservation(ctx context.Context, o *model.AgriObservation) error
	// LatestObservationAsOf 取某序列截至 asOf 的最新观测，不存在返回 model.ErrNotFound。
	LatestObservationAsOf(ctx context.Context, seriesKey string, asOf time.Time) (*model.AgriObservation, error)
	// ListObservationsAsOf 取某序列在 [from,to] 内截至 asOf 的 as-of 观测。
	ListObservationsAsOf(ctx context.Context, seriesKey string, from, to, asOf time.Time) ([]model.AgriObservation, error)
	// ListObservationsByIDs 按 ID 批量取观测。
	ListObservationsByIDs(ctx context.Context, ids []uint64) ([]model.AgriObservation, error)
	// CreateIndicator 追加指标。
	CreateIndicator(ctx context.Context, ind *model.AgriIndicator) error
	// GetIndicator 按主键取指标，不存在返回 model.ErrNotFound。
	GetIndicator(ctx context.Context, id uint64) (*model.AgriIndicator, error)
	// ListIndicatorsByIDs 按 ID 批量取指标。
	ListIndicatorsByIDs(ctx context.Context, ids []uint64) ([]model.AgriIndicator, error)
	// CreateView 落库观点。
	CreateView(ctx context.Context, v *model.AgriView) error
	// GetView 按主键取当前用户创建的观点，不存在返回 model.ErrNotFound。
	GetView(ctx context.Context, actorID uint64, id uint64) (*model.AgriView, error)
	// ListViewsByIDs 按 ID 批量取当前用户创建的观点。
	ListViewsByIDs(ctx context.Context, actorID uint64, ids []uint64) ([]model.AgriView, error)
	// ListViews 取当前用户创建的观点列表。
	ListViews(ctx context.Context, actorID uint64, instrument string, limit int) ([]model.AgriView, error)
	// CreateDecision 落库决策。
	CreateDecision(ctx context.Context, d *model.AgriDecision) error
	// GetDecision 按主键取当前用户创建的决策，不存在返回 model.ErrNotFound。
	GetDecision(ctx context.Context, actorID uint64, id uint64) (*model.AgriDecision, error)
}

// AgriService 提供首条垂直切片的业务闭环：观测 → 指标 → 观点 → 决策 → 一页纸。
type AgriService struct {
	repo AgriRepository
}

// NewAgriService 构造农产品决策服务。
func NewAgriService(repo AgriRepository) *AgriService {
	return &AgriService{repo: repo}
}

// IngestObservation 录入一条观测。
//
// 业务时间必须在；来源态空按 imported；knowledge_time 由服务端取当前时间（落库即知晓）。
func (s *AgriService) IngestObservation(
	ctx context.Context,
	req model.AgriIngestReq,
	actorID uint64,
) (*model.AgriObservation, error) {
	// 1. 必填字段与业务时间：事实必须有明确的序列、品种、地区、单位与发生时间。
	if strings.TrimSpace(req.SeriesKey) == "" || strings.TrimSpace(req.Instrument) == "" ||
		strings.TrimSpace(req.Region) == "" || strings.TrimSpace(req.Unit) == "" {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("序列、品种、地区、单位都不能为空")
	}
	if req.BusinessTime.IsZero() {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("业务时间不能为空")
	}
	if req.Value == nil || math.IsNaN(*req.Value) || math.IsInf(*req.Value, 0) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("数值必须是有限数字")
	}
	if req.BusinessTime.After(time.Now().UTC().Add(maxFutureBusinessTime)) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("业务时间不能晚于当前时间 24 小时")
	}
	// 2. 来源态归一：空按 imported，非法枚举拒收。
	mode := req.DataMode
	if mode == "" {
		mode = model.AgriDataModeImported
	}
	if !model.IsValidAgriDataMode(mode) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("数据来源态不合法")
	}
	// 3. 落库：knowledge_time 由服务端取当前时间，事实只追加。
	obs := &model.AgriObservation{
		SeriesKey:     req.SeriesKey,
		Instrument:    req.Instrument,
		Region:        req.Region,
		Unit:          req.Unit,
		Value:         *req.Value,
		BusinessTime:  req.BusinessTime.UTC(),
		KnowledgeTime: time.Now().UTC(),
		Source:        req.Source,
		DataMode:      mode,
		CreatedBy:     actorID,
	}
	if err := s.repo.CreateObservation(ctx, obs); err != nil {
		return nil, err
	}
	return obs, nil
}

// ListObservations 返回某序列的 as-of 观测。
func (s *AgriService) ListObservations(
	ctx context.Context,
	seriesKey string,
	from, to, asOf time.Time,
) ([]model.AgriObservation, error) {
	// 1. 序列必填，时点缺省取当前。
	if strings.TrimSpace(seriesKey) == "" {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("序列不能为空")
	}
	if asOf.IsZero() {
		asOf = time.Now().UTC()
	}
	if from.IsZero() {
		from = time.Unix(0, 0).UTC()
	}
	if to.IsZero() {
		to = asOf
	}
	// 2. 截至某个知晓时点的查询，不应该看到当时尚未发生的未来观测。
	if to.After(asOf) {
		to = asOf
	}
	// 3. 查询并保证空列表也是 [] 而不是 null。
	rows, err := s.repo.ListObservationsAsOf(ctx, seriesKey, from.UTC(), to.UTC(), asOf.UTC())
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []model.AgriObservation{}, nil
	}
	return rows, nil
}

// ComputeRegionSpread 计算两个现货序列的区域价差 A − B，并落一条指标。
//
// 任一序列在基准时点没有观测即「数据不足」；单位不一致直接拒绝，避免拿不同口径相减。
func (s *AgriService) ComputeRegionSpread(
	ctx context.Context,
	req model.AgriSpreadReq,
	actorID uint64,
) (*model.AgriIndicator, error) {
	// 1. 序列参数与基准时点。
	if strings.TrimSpace(req.SeriesA) == "" || strings.TrimSpace(req.SeriesB) == "" {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("A、B 序列都不能为空")
	}
	if req.SeriesA == req.SeriesB {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("A、B 序列不能相同")
	}
	asOf := time.Now().UTC()
	if req.AsOf != nil {
		asOf = req.AsOf.UTC()
	}
	// 2. 各取 as-of 最新观测，缺失即数据不足。
	a, err := s.latestOrInsufficient(ctx, req.SeriesA, asOf, "A")
	if err != nil {
		return nil, err
	}
	b, err := s.latestOrInsufficient(ctx, req.SeriesB, asOf, "B")
	if err != nil {
		return nil, err
	}
	// 3. 口径校验：品种、单位、来源态必须一致，且两条观测必须落在同一交易日。
	if a.Unit != b.Unit {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("A、B 序列单位不一致，不能相减")
	}
	if a.Instrument != b.Instrument {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("A、B 序列品种不一致，不能相减")
	}
	if a.DataMode != b.DataMode {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("A、B 数据来源态不一致，不能混算")
	}
	if !sameUTCDay(a.BusinessTime, b.BusinessTime) {
		return nil, errcode.ErrAgriDataInsufficient.WithMsg("A、B 观测不在同一交易日，数据不足")
	}
	// 4. 落指标：记录来源态、输入观测与发起者，供一页纸回溯。
	ind := &model.AgriIndicator{
		Code:                regionSpreadCode,
		Instrument:          a.Instrument,
		Value:               a.Value - b.Value,
		Unit:                a.Unit,
		BusinessTime:        a.BusinessTime.UTC(),
		DataMode:            a.DataMode,
		FormulaVersion:      "v1",
		InputObservationIDs: []uint64{a.ID, b.ID},
		Params: map[string]any{
			"series_a":        req.SeriesA,
			"series_b":        req.SeriesB,
			"business_time_a": a.BusinessTime.UTC(),
			"business_time_b": b.BusinessTime.UTC(),
			"data_mode":       a.DataMode,
		},
		ComputedAt: time.Now().UTC(),
		CreatedBy:  actorID,
	}
	if err := s.repo.CreateIndicator(ctx, ind); err != nil {
		return nil, err
	}
	return ind, nil
}

// latestOrInsufficient 取序列最新观测，缺失时转成「数据不足」业务错误。
func (s *AgriService) latestOrInsufficient(
	ctx context.Context,
	seriesKey string,
	asOf time.Time,
	label string,
) (*model.AgriObservation, error) {
	obs, err := s.repo.LatestObservationAsOf(ctx, seriesKey, asOf)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrAgriDataInsufficient.WithMsg(label + " 序列在该时点没有可用观测")
		}
		return nil, err
	}
	return obs, nil
}

// DraftView 由选中指标结构化起草一条观点，只返回草稿、不落库（红线⑤：AI 只起草不落库）。
//
// grounding 由指标的输入观测自动组装，失效条件套默认模板，置信度给默认值；
// 起草结果同样要过 claim.Validate，确保「草稿也是合规的三要素」。
func (s *AgriService) DraftView(
	ctx context.Context,
	req model.AgriDraftReq,
) (*model.AgriView, error) {
	// 1. 方向必须是受控枚举。
	if !model.IsValidAgriDirection(req.Direction) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("方向必须是 long / short / neutral")
	}
	// 2. 取指标，不存在按 31003 返回。
	ind, err := s.repo.GetIndicator(ctx, req.IndicatorID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrAgriIndicatorNotFound
		}
		return nil, err
	}
	// 3. 由指标输入观测自动组装依据，并套默认失效条件与置信度。
	grounding := []string{fmt.Sprintf("indicator:%d", ind.ID)}
	for _, obsID := range ind.InputObservationIDs {
		grounding = append(grounding, fmt.Sprintf("observation:%d", obsID))
	}
	view := &model.AgriView{
		Instrument:            ind.Instrument,
		Dimension:             "region_spread",
		Direction:             req.Direction,
		WindowStart:           startOfDay(ind.BusinessTime),
		WindowEnd:             endOfDay(ind.BusinessTime),
		Confidence:            defaultDraftConfidence,
		Grounding:             grounding,
		InvalidationCondition: defaultInvalidation,
		AuthorType:            model.AgriAuthorAI,
		Status:                model.AgriViewStatusDraft,
	}
	// 4. 草稿也要过三要素校验，避免返回不合规的中间物。
	if err := claim.Validate(toClaim(view)); err != nil {
		return nil, errcode.ErrAgriClaimInvalid.WithMsg(err.Error())
	}
	return view, nil
}

// CreateView 确认落库一条观点；落库前强制校验三要素（红线⑥）。
func (s *AgriService) CreateView(
	ctx context.Context,
	req model.AgriCreateViewReq,
	actorID uint64,
) (*model.AgriView, error) {
	// 1. 枚举与数值校验：方向、置信度、作者类型。
	if !model.IsValidAgriDirection(req.Direction) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("方向必须是 long / short / neutral")
	}
	if req.Confidence == nil {
		return nil, errcode.ErrAgriClaimInvalid.WithMsg("观点缺少置信度：confidence")
	}
	if !(*req.Confidence >= 0 && *req.Confidence <= 1) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("置信度必须在 [0,1]")
	}
	author := req.AuthorType
	if author == "" {
		author = model.AgriAuthorHuman
	}
	if !model.IsValidAgriAuthor(author) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("作者类型不合法")
	}
	// 2. 时间窗补齐与顺序校验。
	windowStart, windowEnd := normalizeWindow(req.WindowStart, req.WindowEnd)
	if windowEnd.Before(windowStart) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("时间窗终点早于起点")
	}
	// 3. 组装观点并强制三要素。
	view := &model.AgriView{
		Instrument:            req.Instrument,
		Dimension:             req.Dimension,
		Direction:             req.Direction,
		WindowStart:           windowStart,
		WindowEnd:             windowEnd,
		Confidence:            *req.Confidence,
		Grounding:             req.Grounding,
		InvalidationCondition: req.InvalidationCondition,
		AuthorType:            author,
		Status:                model.AgriViewStatusActive,
		CreatedBy:             actorID,
	}
	if err := claim.Validate(toClaim(view)); err != nil {
		return nil, errcode.ErrAgriClaimInvalid.WithMsg(err.Error())
	}
	// 4. 依据必须能真正回溯到指标/观测。
	if err := s.validateGrounding(ctx, view.Grounding); err != nil {
		return nil, err
	}
	// 5. 落库。
	if err := s.repo.CreateView(ctx, view); err != nil {
		return nil, err
	}
	return view, nil
}

// validateGrounding 校验依据引用的格式与存在性，避免「有字符串但回溯不到任何事实」的假依据。
//
// 格式固定为 indicator:<id> / observation:<id>；被引用的 ID 必须真实存在。
func (s *AgriService) validateGrounding(ctx context.Context, grounding []string) error {
	// 1. 格式校验并收集被引用的 ID。
	indSet := map[uint64]struct{}{}
	obsSet := map[uint64]struct{}{}
	for i, ref := range grounding {
		kind, id, ok := parseGroundingRef(ref)
		if !ok || id == 0 || (kind != "indicator" && kind != "observation") {
			return errcode.ErrAgriClaimInvalid.WithMsg(
				fmt.Sprintf("第 %d 条依据格式应为 indicator:<id> 或 observation:<id>", i+1),
			)
		}
		if kind == "indicator" {
			indSet[id] = struct{}{}
		} else {
			obsSet[id] = struct{}{}
		}
	}
	// 2. 指标必须真实存在。
	if len(indSet) > 0 {
		rows, err := s.repo.ListIndicatorsByIDs(ctx, sortedKeys(indSet))
		if err != nil {
			return err
		}
		if len(rows) != len(indSet) {
			return errcode.ErrAgriClaimInvalid.WithMsg("依据引用的指标不存在")
		}
	}
	// 3. 观测必须真实存在。
	if len(obsSet) > 0 {
		rows, err := s.repo.ListObservationsByIDs(ctx, sortedKeys(obsSet))
		if err != nil {
			return err
		}
		if len(rows) != len(obsSet) {
			return errcode.ErrAgriClaimInvalid.WithMsg("依据引用的观测不存在")
		}
	}
	return nil
}

// ListViews 返回当前用户创建的观点列表。
func (s *AgriService) ListViews(
	ctx context.Context,
	actorID uint64,
	instrument string,
	limit int,
) ([]model.AgriView, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.repo.ListViews(ctx, actorID, instrument, limit)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []model.AgriView{}, nil
	}
	return rows, nil
}

// GetView 返回当前用户创建的一条观点。
func (s *AgriService) GetView(ctx context.Context, actorID uint64, viewID uint64) (*model.AgriView, error) {
	view, err := s.repo.GetView(ctx, actorID, viewID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrAgriViewNotFound
		}
		return nil, err
	}
	return view, nil
}

// CreateDecision 创建一条决策，必须关联至少一个存在且生效中的观点。
func (s *AgriService) CreateDecision(
	ctx context.Context,
	req model.AgriCreateDecisionReq,
	actorID uint64,
) (*model.AgriDecision, error) {
	// 1. 枚举与数量校验。
	if !model.IsValidAgriDecisionType(req.DecisionType) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("决策类型必须是 purchase / hedge")
	}
	if !model.IsValidAgriAction(req.Action) {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("动作不合法")
	}
	if req.Size < 0 {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("数量不能为负数")
	}
	if req.Size > 0 && strings.TrimSpace(req.Unit) == "" {
		return nil, errcode.ErrAgriInvalidInput.WithMsg("数量大于 0 时必须填写单位")
	}
	// 2. 关联观点去重后必须是当前用户创建、存在且至少一条生效。
	linkedViewIDs := dedupeIDs(req.LinkedViewIDs)
	if len(linkedViewIDs) == 0 {
		return nil, errcode.ErrAgriDecisionViewMissing
	}
	views, err := s.repo.ListViewsByIDs(ctx, actorID, linkedViewIDs)
	if err != nil {
		return nil, err
	}
	if len(views) != len(linkedViewIDs) {
		return nil, errcode.ErrAgriDecisionViewMissing.WithMsg("有关联观点不存在")
	}
	if !hasActiveView(views) {
		return nil, errcode.ErrAgriDecisionViewMissing.WithMsg("至少要有一个生效中的观点")
	}
	// 3. 落决策账：只保存去重后的关联观点，状态从 proposed 开始。
	bookImpact := req.BookImpact
	if bookImpact == nil {
		bookImpact = map[string]any{}
	}
	decision := &model.AgriDecision{
		DecisionType:  req.DecisionType,
		LinkedViewIDs: linkedViewIDs,
		Action:        req.Action,
		Size:          req.Size,
		Unit:          req.Unit,
		BookImpact:    bookImpact,
		Status:        model.AgriDecisionProposed,
		CreatedBy:     actorID,
	}
	if err := s.repo.CreateDecision(ctx, decision); err != nil {
		return nil, err
	}
	return decision, nil
}

// OnePager 生成当前用户一条决策的一页纸快照，并把每条观点的指标与原子观测一并带出（可复现、可回溯）。
func (s *AgriService) OnePager(
	ctx context.Context,
	actorID uint64,
	decisionID uint64,
) (*model.AgriOnePager, error) {
	// 1. 决策必须属于当前用户。
	decision, err := s.repo.GetDecision(ctx, actorID, decisionID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrAgriDecisionNotFound
		}
		return nil, err
	}
	// 2. 按 linked_view_ids 的顺序取回观点，保证快照稳定。
	views, err := s.repo.ListViewsByIDs(ctx, actorID, decision.LinkedViewIDs)
	if err != nil {
		return nil, err
	}
	views = orderViews(decision.LinkedViewIDs, views)
	// 3. 汇总观点引用的指标与观测，再批量取回。
	indSet, obsSet := collectGrounding(views)
	indicators, err := s.repo.ListIndicatorsByIDs(ctx, sortedKeys(indSet))
	if err != nil {
		return nil, err
	}
	for _, ind := range indicators {
		for _, obsID := range ind.InputObservationIDs {
			obsSet[obsID] = struct{}{}
		}
	}
	// 4. 取原子观测并组装逐条血缘。
	observations, err := s.repo.ListObservationsByIDs(ctx, sortedKeys(obsSet))
	if err != nil {
		return nil, err
	}
	return &model.AgriOnePager{
		GeneratedAt: time.Now().UTC(),
		Decision:    *decision,
		Views:       buildLineages(views, indicators, observations),
	}, nil
}

// collectGrounding 从观点的 grounding 引用里收集指标 ID 与观测 ID。
func collectGrounding(views []model.AgriView) (map[uint64]struct{}, map[uint64]struct{}) {
	indSet := map[uint64]struct{}{}
	obsSet := map[uint64]struct{}{}
	for _, v := range views {
		for _, ref := range v.Grounding {
			kind, id, ok := parseGroundingRef(ref)
			if !ok {
				continue
			}
			switch kind {
			case "indicator":
				indSet[id] = struct{}{}
			case "observation":
				obsSet[id] = struct{}{}
			}
		}
	}
	return indSet, obsSet
}

// orderViews 按决策里 linked_view_ids 的顺序重排观点，保证一页纸可复现且与录入顺序一致。
func orderViews(ids []uint64, views []model.AgriView) []model.AgriView {
	byID := make(map[uint64]model.AgriView, len(views))
	for _, v := range views {
		byID[v.ID] = v
	}
	ordered := make([]model.AgriView, 0, len(views))
	for _, id := range dedupeIDs(ids) {
		if v, ok := byID[id]; ok {
			ordered = append(ordered, v)
		}
	}
	return ordered
}

// buildLineages 把观点、指标、观测组装成逐条血缘。
func buildLineages(
	views []model.AgriView,
	indicators []model.AgriIndicator,
	observations []model.AgriObservation,
) []model.AgriViewLineage {
	indByID := make(map[uint64]model.AgriIndicator, len(indicators))
	for _, ind := range indicators {
		indByID[ind.ID] = ind
	}
	obsByID := make(map[uint64]model.AgriObservation, len(observations))
	for _, obs := range observations {
		obsByID[obs.ID] = obs
	}
	lineages := make([]model.AgriViewLineage, 0, len(views))
	for _, v := range views {
		lineages = append(lineages, buildViewLineage(v, indByID, obsByID))
	}
	return lineages
}

// buildViewLineage 组装单条观点的指标与原子观测血缘。
func buildViewLineage(
	v model.AgriView,
	indByID map[uint64]model.AgriIndicator,
	obsByID map[uint64]model.AgriObservation,
) model.AgriViewLineage {
	lineage := model.AgriViewLineage{
		View:         v,
		Indicators:   []model.AgriIndicator{},
		Observations: []model.AgriObservation{},
	}
	localObs := map[uint64]struct{}{}
	for _, ref := range v.Grounding {
		kind, id, ok := parseGroundingRef(ref)
		if !ok {
			continue
		}
		switch kind {
		case "indicator":
			ind, found := indByID[id]
			if !found {
				continue
			}
			lineage.Indicators = append(lineage.Indicators, ind)
			for _, obsID := range ind.InputObservationIDs {
				localObs[obsID] = struct{}{}
			}
		case "observation":
			localObs[id] = struct{}{}
		}
	}
	for _, obsID := range sortedKeys(localObs) {
		if obs, found := obsByID[obsID]; found {
			lineage.Observations = append(lineage.Observations, obs)
		}
	}
	return lineage
}

// toClaim 把观点转成三要素校验用的 Claim。
func toClaim(v *model.AgriView) claim.Claim {
	confidence := v.Confidence
	return claim.Claim{
		Grounding:             v.Grounding,
		Confidence:            &confidence,
		InvalidationCondition: v.InvalidationCondition,
	}
}

// parseGroundingRef 解析 `kind:id` 形式的依据引用。
func parseGroundingRef(ref string) (string, uint64, bool) {
	kind, raw, found := strings.Cut(ref, ":")
	if !found {
		return "", 0, false
	}
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return "", 0, false
	}
	return kind, id, true
}

// normalizeWindow 补齐空时间窗：起点空取现在，终点空取起点。
func normalizeWindow(start, end time.Time) (time.Time, time.Time) {
	if start.IsZero() {
		start = time.Now().UTC()
	}
	if end.IsZero() {
		end = start
	}
	return start.UTC(), end.UTC()
}

// sameUTCDay 判断两个时刻是否落在同一个 UTC 自然日。
//
// 日频现货的两个序列可能在不同时点更新，价差必须只用同一交易日的观测；
// 这里按 UTC 日期比较，避免把昨天与今天的价格相减。
func sameUTCDay(a, b time.Time) bool {
	ay, am, ad := a.UTC().Date()
	by, bm, bd := b.UTC().Date()
	return ay == by && am == bm && ad == bd
}

// startOfDay 取某时刻当天 00:00（UTC）。
func startOfDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// endOfDay 取某时刻当天 23:59:59（UTC）。
func endOfDay(t time.Time) time.Time {
	return startOfDay(t).Add(24*time.Hour - time.Second)
}

// hasActiveView 判断是否至少有一个生效中的观点。
func hasActiveView(views []model.AgriView) bool {
	for _, v := range views {
		if v.Status == model.AgriViewStatusActive {
			return true
		}
	}
	return false
}

// dedupeIDs 按首次出现顺序去重；关联观点与一页纸顺序都依赖用户给定的顺序。
func dedupeIDs(ids []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(ids))
	deduped := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		deduped = append(deduped, id)
	}
	return deduped
}

// sortedKeys 返回集合的有序键，保证结果稳定、可断言。
func sortedKeys(set map[uint64]struct{}) []uint64 {
	keys := make([]uint64, 0, len(set))
	for id := range set {
		keys = append(keys, id)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}
