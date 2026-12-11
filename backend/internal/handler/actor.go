package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/service"
)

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

// currentRequestMeta 取登录/注册等未鉴权请求的来源信息。
func currentRequestMeta(c *gin.Context) service.RequestMeta {
	return service.RequestMeta{
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		RequestID: c.GetString(reqctx.RequestID),
	}
}
