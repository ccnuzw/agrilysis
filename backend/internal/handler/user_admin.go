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

// Stats 返回各状态用户数。
func (h *UserAdminHandler) Stats(c *gin.Context) {
	stats, err := h.svc.Stats(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, stats)
}

// Get 返回单个用户。
func (h *UserAdminHandler) Get(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	user, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
}

// Create 创建用户并返回一次性临时密码。
func (h *UserAdminHandler) Create(c *gin.Context) {
	var req model.AdminCreateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请填写用户名、邮箱与角色"))
		return
	}
	user, tempPassword, err := h.svc.Create(c.Request.Context(), currentActor(c), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"user": user, "temporary_password": tempPassword})
}

// Approve 通过待审核账号。
func (h *UserAdminHandler) Approve(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	user, err := h.svc.Approve(c.Request.Context(), currentActor(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
}

// Reject 拒绝待审核账号。
func (h *UserAdminHandler) Reject(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	user, err := h.svc.Reject(c.Request.Context(), currentActor(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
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
	user, err := h.svc.SetRole(c.Request.Context(), currentActor(c), id, req.Role)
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
	user, err := h.svc.SetStatus(c.Request.Context(), currentActor(c), id, *req.Status)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
}

// ResetPassword 生成一次性临时密码并强制目标用户下次登录改密。
func (h *UserAdminHandler) ResetPassword(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	tempPassword, err := h.svc.ResetPassword(c.Request.Context(), currentActor(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"temporary_password": tempPassword})
}

// ForceLogout 吊销目标用户的全部令牌。
func (h *UserAdminHandler) ForceLogout(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if err := h.svc.ForceLogout(c.Request.Context(), currentActor(c), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Audit 分页返回某个用户的操作记录。
func (h *UserAdminHandler) Audit(c *gin.Context) {
	id, err := parsePathID(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	result, err := h.svc.ListAudit(c.Request.Context(), id, queryInt(c, "page", 1), queryInt(c, "size", 20))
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

// GetRegistration 返回当前注册策略。
func (h *UserAdminHandler) GetRegistration(c *gin.Context) {
	mode, err := h.svc.GetRegistrationMode(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"mode": mode})
}

// UpdateRegistration 修改注册策略（仅超级管理员）。
func (h *UserAdminHandler) UpdateRegistration(c *gin.Context) {
	var req model.AdminRegistrationSettingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请选择注册策略"))
		return
	}
	if err := h.svc.SetRegistrationMode(c.Request.Context(), currentActor(c), req.Mode); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// currentActor 从上下文取出当前操作者，交给 service。
func currentActor(c *gin.Context) service.Actor {
	return service.Actor{
		ID:        c.GetUint64(reqctx.UserID),
		Name:      c.GetString(reqctx.Username),
		Role:      c.GetString(reqctx.Role),
		IP:        c.ClientIP(),
		RequestID: c.GetString(reqctx.RequestID),
		UserAgent: c.GetHeader("User-Agent"),
	}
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
			return filter, errcode.ErrBadRequest.WithMsg("状态只能是 0、1 或 2")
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

// parsePathID 解析路径里的 ID。
func parsePathID(c *gin.Context) (uint64, error) {
	raw := c.Param("id")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, errcode.ErrBadRequest.WithMsg("ID 不合法")
	}
	return id, nil
}
