package handler

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// readinessTimeout 是就绪检查的总时限：探活不该跟着请求一直挂着。
const readinessTimeout = 3 * time.Second

// ReadinessHandler 提供就绪检查接口。
type ReadinessHandler struct {
	svc *service.ReadinessService
	log *slog.Logger
}

// NewReadinessHandler 构造就绪检查 handler。
func NewReadinessHandler(svc *service.ReadinessService, log *slog.Logger) *ReadinessHandler {
	return &ReadinessHandler{svc: svc, log: log}
}

// Get 检查各依赖是否可用。
//
// 全部可用返回 200 + 每路结果；有依赖不可用返回 503，
// msg 里点名是哪几路，完整失败原因只进日志 —— 不把内部报错透给调用方（E2）。
func (h *ReadinessHandler) Get(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
	defer cancel()

	report := h.svc.Check(ctx)
	if !report.OK() {
		h.log.ErrorContext(ctx, "就绪检查未通过", slog.Any("components", report.Components))
		response.Fail(c, errcode.ErrDependencyUnavailable.WithMsg(service.Summary(report)))
		return
	}
	response.OK(c, report)
}
