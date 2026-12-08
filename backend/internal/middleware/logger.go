package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
)

// Logger 在请求结束时记录一条访问日志。
//
// 这是 HTTP 请求唯一的日志出口（E7）：handler / service 不再为同一次失败重复记日志。
// 只记业务码，不记原始错误文本，避免把 DSN、令牌这类内容带进日志（E8）。
func Logger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"biz_code", c.GetInt(reqctx.BizCode),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", c.GetString(reqctx.RequestID),
			"ip", c.ClientIP(),
		}
		switch {
		case status >= http.StatusInternalServerError:
			log.Error("请求失败", attrs...)
		case status >= http.StatusBadRequest:
			log.Warn("请求异常", attrs...)
		default:
			log.Info("请求完成", attrs...)
		}
	}
}
