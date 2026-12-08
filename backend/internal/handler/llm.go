package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// LLMHandler 提供管理端 LLM 供应商配置接口。
type LLMHandler struct {
	svc *service.LLMService
}

// NewLLMHandler 构造 LLM 管理 handler。
func NewLLMHandler(svc *service.LLMService) *LLMHandler {
	return &LLMHandler{svc: svc}
}

// List 返回全部供应商配置。
func (h *LLMHandler) List(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

// Create 新增供应商配置。
func (h *LLMHandler) Create(c *gin.Context) {
	var req model.CreateLLMProviderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请填写名称、协议、根地址和 API Key"))
		return
	}
	item, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

// Update 修改供应商配置。
func (h *LLMHandler) Update(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var req model.UpdateLLMProviderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("参数格式不正确"))
		return
	}
	item, err := h.svc.Update(c.Request.Context(), id, req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

// Delete 删除供应商配置。
func (h *LLMHandler) Delete(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Models 拉取指定供应商的模型列表。
func (h *LLMHandler) Models(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	models, err := h.svc.ListModels(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, models)
}

// Test 测试供应商连通性、模型可用性与工具调用。
func (h *LLMHandler) Test(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.Test(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}
