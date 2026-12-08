// Package handler 是 HTTP 层：取参 → 调 service → 统一响应。
//
// handler 不访问 repository / cache / 数据库（A1），响应只走 response 包（A6）。
package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/pkg/version"
)

// HealthHandler 提供健康检查接口。
type HealthHandler struct{}

// HealthResponse 是健康检查返回的数据。
type HealthResponse struct {
	// Status 固定为 ok；不 ok 时接口本身已经不通。
	Status string `json:"status"`
	// Version 是构建版本，用于确认线上跑的是哪一版。
	Version string `json:"version"`
}

// NewHealthHandler 构造健康检查 handler。
func NewHealthHandler() *HealthHandler {
	return &HealthHandler{}
}

// Get 返回服务状态与版本，供部署脚本与负载均衡探活。
func (h *HealthHandler) Get(c *gin.Context) {
	response.OK(c, HealthResponse{Status: "ok", Version: version.Version})
}
