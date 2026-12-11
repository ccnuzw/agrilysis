package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// AccountHandler 提供登录用户的自助管理接口。
type AccountHandler struct {
	svc *service.AccountService
}

// NewAccountHandler 构造账号自助 handler。
func NewAccountHandler(svc *service.AccountService) *AccountHandler {
	return &AccountHandler{svc: svc}
}

// UpdateProfile 修改当前用户的昵称。
func (h *AccountHandler) UpdateProfile(c *gin.Context) {
	var req model.UpdateProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("昵称不能超过 32 个字符"))
		return
	}
	user, err := h.svc.UpdateProfile(c.Request.Context(), c.GetUint64(reqctx.UserID), req.Nickname, req.Email)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, user)
}

// ChangePassword 修改密码并返回使用新令牌版本签发的会话。
func (h *AccountHandler) ChangePassword(c *gin.Context) {
	var req model.ChangePasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrBadRequest.WithMsg("请填写原密码和新密码"))
		return
	}
	result, err := h.svc.ChangePassword(c.Request.Context(), c.GetUint64(reqctx.UserID), req.OldPassword, req.NewPassword, currentActor(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// LogoutAll 吊销当前用户的全部令牌。
func (h *AccountHandler) LogoutAll(c *gin.Context) {
	if err := h.svc.LogoutAll(c.Request.Context(), c.GetUint64(reqctx.UserID), currentActor(c)); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
