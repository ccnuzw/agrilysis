package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// AuthHandler 提供注册、登录与当前用户接口。
type AuthHandler struct {
	svc *service.AuthService
}

// NewAuthHandler 构造认证 handler。
func NewAuthHandler(svc *service.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

// Register 注册并直接返回令牌。
//
// 只做「取参 → 调 service → 统一响应」三件事；长度、字符集、密码强度都在 service 里判。
func (h *AuthHandler) Register(c *gin.Context) {
	var req model.RegisterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请填写用户名和密码"))
		return
	}
	result, err := h.svc.Register(c.Request.Context(), req.Username, req.Email, req.Password, req.Nickname, currentRequestMeta(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// Login 校验凭证并返回令牌。
func (h *AuthHandler) Login(c *gin.Context) {
	var req model.LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请填写用户名和密码"))
		return
	}
	result, err := h.svc.Login(c.Request.Context(), req.Username, req.Password, currentRequestMeta(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// RegistrationPolicy 返回公开的注册策略，供登录页决定是否显示注册入口。
func (h *AuthHandler) RegistrationPolicy(c *gin.Context) {
	policy, err := h.svc.RegistrationPolicy(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, policy)
}

// Profile 返回当前登录用户。
//
// 挂在鉴权分组下，能走到这里说明令牌已校验通过，用户 ID 由中间件写进上下文。
func (h *AuthHandler) Profile(c *gin.Context) {
	user, err := h.svc.Profile(c.Request.Context(), c.GetUint64(reqctx.UserID))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
}
