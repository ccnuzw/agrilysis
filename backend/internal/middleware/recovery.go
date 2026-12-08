package middleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
)

// Recovery 捕获 handler 链路里的 panic，转成统一的 500 响应。
//
// 请求期内不允许主动 panic（E5），这里兜的是漏网的运行时错误（空指针、越界）。
// panic 值会记进日志，因为排查必须知道是什么爆了；响应体只给通用提示。
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			log.Error("请求处理 panic",
				"panic", r,
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"request_id", c.GetString(reqctx.RequestID),
			)
			response.Fail(c, errcode.ErrInternal)
			c.Abort()
		}()
		c.Next()
	}
}
