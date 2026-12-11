package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// ModelProviderHandler 提供管理端 模型供应商、模型与用户偏好接口。
type ModelProviderHandler struct {
	svc *service.ModelProviderService
}

// NewModelProviderHandler 构造 模型管理 handler。
func NewModelProviderHandler(svc *service.ModelProviderService) *ModelProviderHandler {
	return &ModelProviderHandler{svc: svc}
}

// List 返回全部供应商配置。
func (h *ModelProviderHandler) List(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

// Get 返回单个供应商配置。
func (h *ModelProviderHandler) Get(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	item, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

// Create 新增供应商配置。
func (h *ModelProviderHandler) Create(c *gin.Context) {
	var req model.CreateModelProviderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请填写名称、协议、根地址和 API Key"))
		return
	}
	item, err := h.svc.Create(c.Request.Context(), req, currentActor(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

// Reorder 按请求顺序重排供应商配置。
func (h *ModelProviderHandler) Reorder(c *gin.Context) {
	var req model.ReorderModelProviderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("排序列表格式不正确"))
		return
	}
	if err := h.svc.Reorder(c.Request.Context(), req.IDs, currentActor(c)); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Update 修改供应商配置。
func (h *ModelProviderHandler) Update(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var req model.UpdateModelProviderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("参数格式不正确"))
		return
	}
	item, err := h.svc.Update(c.Request.Context(), id, req, currentActor(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

// Delete 删除供应商配置。
func (h *ModelProviderHandler) Delete(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id, currentActor(c)); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Sync 同步供应商模型。
func (h *ModelProviderHandler) Sync(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.SyncModels(c.Request.Context(), id, currentActor(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Models 分页返回本地模型目录。
func (h *ModelProviderHandler) Models(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	filter := model.ProviderModelListFilter{
		Page:       queryInt(c, "page", 1),
		Size:       queryInt(c, "size", 20),
		Query:      c.Query("q"),
		ModelType:  c.Query("type"),
		Capability: c.Query("capability"),
		Enabled:    c.Query("enabled"),
	}
	result, err := h.svc.ListModels(c.Request.Context(), id, filter)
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

// UpdateModel 修改单个模型的开放状态。
func (h *ModelProviderHandler) UpdateModel(c *gin.Context) {
	providerID, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	modelRowID, err := parseUintParam(c, "modelID", "模型 ID 不合法")
	if err != nil {
		response.Fail(c, err)
		return
	}
	var req model.SetModelEnabledReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请选择开放状态"))
		return
	}
	item, err := h.svc.SetModelEnabled(c.Request.Context(), providerID, modelRowID, *req.Enabled, currentActor(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, item)
}

// Test 测试供应商连通性、模型可用性与工具调用。
func (h *ModelProviderHandler) Test(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var req model.TestReq
	_ = c.ShouldBindJSON(&req)
	result, err := h.svc.Test(c.Request.Context(), id, req.ModelID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// AvailableModels 返回当前分类下用户可选的模型。
func (h *ModelProviderHandler) AvailableModels(c *gin.Context) {
	category := c.DefaultQuery("category", model.ModelCategoryText)
	items, err := h.svc.ListAvailableModels(c.Request.Context(), category)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

// GetPreference 返回当前用户的模型偏好。
func (h *ModelProviderHandler) GetPreference(c *gin.Context) {
	category := c.DefaultQuery("category", model.ModelCategoryText)
	view, err := h.svc.GetPreference(c.Request.Context(), c.GetUint64(reqctx.UserID), category)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, view)
}

// SavePreference 保存当前用户的模型偏好。
func (h *ModelProviderHandler) SavePreference(c *gin.Context) {
	var req model.PreferenceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请选择分类与模型"))
		return
	}
	view, err := h.svc.SavePreference(c.Request.Context(), c.GetUint64(reqctx.UserID), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, view)
}

// ClearPreference 删除当前用户的模型偏好。
func (h *ModelProviderHandler) ClearPreference(c *gin.Context) {
	category := c.DefaultQuery("category", model.ModelCategoryText)
	if err := h.svc.ClearPreference(c.Request.Context(), c.GetUint64(reqctx.UserID), category); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// parseUintParam 解析路径里的无符号整数参数。
func parseUintParam(c *gin.Context, key, message string) (uint64, error) {
	value, err := strconv.ParseUint(c.Param(key), 10, 64)
	if err != nil || value == 0 {
		return 0, errcode.ErrBadRequest.WithMsg(message)
	}
	return value, nil
}
