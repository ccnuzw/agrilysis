package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// AuditHandler 提供操作审计查询、目录与导出接口。
type AuditHandler struct {
	svc *service.AuditService
}

// NewAuditHandler 构造审计 handler。
func NewAuditHandler(svc *service.AuditService) *AuditHandler {
	return &AuditHandler{svc: svc}
}

// auditFilterInput 是列表与导出的筛选输入；时间用 RFC3339 字符串。
type auditFilterInput struct {
	// From 是开始时间。
	From string `json:"from"`
	// To 是结束时间。
	To string `json:"to"`
	// Actor 是操作者名称关键词。
	Actor string `json:"actor"`
	// ActorID 是操作者 ID。
	ActorID uint64 `json:"actor_id"`
	// Module 是模块。
	Module string `json:"module"`
	// Action 是动作。
	Action string `json:"action"`
	// TargetType 是目标类型。
	TargetType string `json:"target_type"`
	// TargetID 是目标 ID。
	TargetID uint64 `json:"target_id"`
	// Result 是结果。
	Result string `json:"result"`
	// Severity 是严重级。
	Severity string `json:"severity"`
	// Query 是关键词。
	Query string `json:"q"`
	// Page 是页码。
	Page int `json:"page"`
	// Size 是每页条数。
	Size int `json:"size"`
	// Format 是导出格式，目前只支持 csv。
	Format string `json:"format"`
}

// List 分页查询全局审计事件。
func (h *AuditHandler) List(c *gin.Context) {
	filter, err := parseAuditFilter(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.List(c.Request.Context(), filter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OKPage(c, response.Page{
		Items: result.Items,
		Total: result.Total,
		Page:  result.Page,
		Size:  result.Size,
	})
}

// Get 返回单条审计事件详情。
func (h *AuditHandler) Get(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Meta 返回模块与动作目录。
func (h *AuditHandler) Meta(c *gin.Context) {
	response.OK(c, h.svc.Meta())
}

// Export 按筛选导出 CSV；内容由前端下载。
func (h *AuditHandler) Export(c *gin.Context) {
	var input auditFilterInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("参数格式不正确"))
		return
	}
	if input.Format != "" && input.Format != "csv" {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("目前只支持导出 CSV"))
		return
	}
	filter, err := input.toFilter()
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.Export(c.Request.Context(), currentActor(c), filter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// parseAuditFilter 从查询串解析列表筛选。
func parseAuditFilter(c *gin.Context) (model.AuditFilter, error) {
	input := auditFilterInput{
		From:       c.Query("from"),
		To:         c.Query("to"),
		Actor:      c.Query("actor"),
		Module:     c.Query("module"),
		Action:     c.Query("action"),
		TargetType: c.Query("target_type"),
		Result:     c.Query("result"),
		Severity:   c.Query("severity"),
		Query:      c.Query("q"),
		Page:       queryInt(c, "page", 1),
		Size:       queryInt(c, "size", 20),
	}
	actorID, err := parseUintQuery(c, "actor_id")
	if err != nil {
		return model.AuditFilter{}, err
	}
	targetID, err := parseUintQuery(c, "target_id")
	if err != nil {
		return model.AuditFilter{}, err
	}
	input.ActorID = actorID
	input.TargetID = targetID
	return input.toFilter()
}

// toFilter 把字符串时间转换成 model.AuditFilter。
func (in auditFilterInput) toFilter() (model.AuditFilter, error) {
	from, err := parseAuditTime(in.From)
	if err != nil {
		return model.AuditFilter{}, err
	}
	to, err := parseAuditTime(in.To)
	if err != nil {
		return model.AuditFilter{}, err
	}
	return model.AuditFilter{
		From:       from,
		To:         to,
		Actor:      in.Actor,
		ActorID:    in.ActorID,
		Module:     in.Module,
		Action:     in.Action,
		TargetType: in.TargetType,
		TargetID:   in.TargetID,
		Result:     in.Result,
		Severity:   in.Severity,
		Query:      in.Query,
		Page:       in.Page,
		Size:       in.Size,
	}, nil
}

// parseAuditTime 解析 RFC3339；空字符串返回零值。
func parseAuditTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, errcode.ErrBadRequest.WithMsg("时间格式不正确，请使用 RFC3339")
	}
	return parsed, nil
}

// parseUintQuery 解析可选的 uint 查询参数；空值返回 0。
func parseUintQuery(c *gin.Context, key string) (uint64, error) {
	value := c.Query(key)
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, errcode.ErrBadRequest.WithMsg("ID 参数不合法")
	}
	return parsed, nil
}
