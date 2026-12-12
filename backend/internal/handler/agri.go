package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// AgriHandler 提供首条垂直切片的 HTTP 接口：观测 → 指标 → 观点 → 决策 → 一页纸。
type AgriHandler struct {
	svc *service.AgriService
}

// NewAgriHandler 构造农产品决策 handler。
func NewAgriHandler(svc *service.AgriService) *AgriHandler {
	return &AgriHandler{svc: svc}
}

// IngestObservation 录入一条观测。
func (h *AgriHandler) IngestObservation(c *gin.Context) {
	var req model.AgriIngestReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("请填写序列、品种、地区、单位与数值"))
		return
	}
	obs, err := h.svc.IngestObservation(c.Request.Context(), req, c.GetUint64(reqctx.UserID))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, obs)
}

// ListObservations 查询某序列的 as-of 观测。
func (h *AgriHandler) ListObservations(c *gin.Context) {
	from, err := parseOptionalTime(c.Query("from"))
	if err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("from 需为 RFC3339 时间"))
		return
	}
	to, err := parseOptionalTime(c.Query("to"))
	if err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("to 需为 RFC3339 时间"))
		return
	}
	asOf, err := parseOptionalTime(c.Query("as_of"))
	if err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("as_of 需为 RFC3339 时间"))
		return
	}
	rows, err := h.svc.ListObservations(c.Request.Context(), c.Query("series_key"), from, to, asOf)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"items": rows})
}

// ComputeSpread 计算区域价差指标。
func (h *AgriHandler) ComputeSpread(c *gin.Context) {
	var req model.AgriSpreadReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("请填写 A、B 序列"))
		return
	}
	ind, err := h.svc.ComputeRegionSpread(c.Request.Context(), req, c.GetUint64(reqctx.UserID))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, ind)
}

// DraftView 由指标起草一条观点（不落库）。
func (h *AgriHandler) DraftView(c *gin.Context) {
	var req model.AgriDraftReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("请选择指标与方向"))
		return
	}
	view, err := h.svc.DraftView(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, view)
}

// CreateView 确认落库一条观点。
func (h *AgriHandler) CreateView(c *gin.Context) {
	var req model.AgriCreateViewReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("请补全观点要素"))
		return
	}
	view, err := h.svc.CreateView(c.Request.Context(), req, c.GetUint64(reqctx.UserID))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, view)
}

// GetView 返回当前用户创建的一条观点。
func (h *AgriHandler) GetView(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("观点 ID 不合法"))
		return
	}
	view, err := h.svc.GetView(c.Request.Context(), c.GetUint64(reqctx.UserID), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, view)
}

// ListViews 返回观点列表。
func (h *AgriHandler) ListViews(c *gin.Context) {
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	rows, err := h.svc.ListViews(
		c.Request.Context(),
		c.GetUint64(reqctx.UserID),
		c.Query("instrument"),
		limit,
	)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"items": rows})
}

// CreateDecision 创建一条决策。
func (h *AgriHandler) CreateDecision(c *gin.Context) {
	var req model.AgriCreateDecisionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("请填写决策类型、关联观点与动作"))
		return
	}
	decision, err := h.svc.CreateDecision(c.Request.Context(), req, c.GetUint64(reqctx.UserID))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, decision)
}

// OnePager 返回一条决策的一页纸快照。
func (h *AgriHandler) OnePager(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrAgriInvalidInput.WithMsg("决策 ID 不合法"))
		return
	}
	report, err := h.svc.OnePager(c.Request.Context(), c.GetUint64(reqctx.UserID), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, report)
}

// parseOptionalTime 解析可选的 RFC3339 时间；空串返回零值时间。
func parseOptionalTime(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return parsed, nil
}
