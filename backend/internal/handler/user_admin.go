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

// UserAdminHandler 提供管理端用户管理接口。
type UserAdminHandler struct {
	svc *service.UserService
}

// NewUserAdminHandler 构造用户管理 handler。
func NewUserAdminHandler(svc *service.UserService) *UserAdminHandler {
	return &UserAdminHandler{svc: svc}
}

// List 分页查询用户。
func (h *UserAdminHandler) List(c *gin.Context) {
	filter, err := parseUserFilter(c)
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

// UpdateRole 修改用户角色。
func (h *UserAdminHandler) UpdateRole(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var req model.AdminUpdateRoleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请选择角色"))
		return
	}
	user, err := h.svc.SetRole(c.Request.Context(), c.GetUint64(reqctx.UserID), c.GetString(reqctx.Role), id, req.Role)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
}

// UpdateStatus 停用或启用用户。
func (h *UserAdminHandler) UpdateStatus(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var req model.AdminUpdateStatusReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Status == nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请选择状态"))
		return
	}
	user, err := h.svc.SetStatus(c.Request.Context(), c.GetUint64(reqctx.UserID), c.GetString(reqctx.Role), id, *req.Status)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
}

// ResetPassword 重置用户密码。
func (h *UserAdminHandler) ResetPassword(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	var req model.AdminResetPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请填写新密码"))
		return
	}
	err = h.svc.ResetPassword(c.Request.Context(), c.GetUint64(reqctx.UserID), c.GetString(reqctx.Role), id, req.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// parseUserFilter 从查询串解析分页与筛选条件。
func parseUserFilter(c *gin.Context) (model.UserListFilter, error) {
	filter := model.UserListFilter{
		Page:  queryInt(c, "page", 1),
		Size:  queryInt(c, "size", 20),
		Query: c.Query("q"),
		Role:  c.Query("role"),
	}
	statusText := c.Query("status")
	if statusText != "" {
		status, err := strconv.ParseInt(statusText, 10, 16)
		if err != nil {
			return filter, errcode.ErrBadRequest.WithMsg("状态只能是 0 或 1")
		}
		value := int16(status)
		filter.Status = &value
	}
	return filter, nil
}

// queryInt 读取整数查询参数，缺省或非法时用默认值。
func queryInt(c *gin.Context, key string, fallback int) int {
	raw := c.Query(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

// parsePathID 解析路径里的用户 ID。
func parsePathID(c *gin.Context) (uint64, error) {
	raw := c.Param("id")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, errcode.ErrBadRequest.WithMsg("用户 ID 不合法")
	}
	return id, nil
}
