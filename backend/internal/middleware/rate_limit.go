package middleware

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
)

// Limiter 与 pkg/ratelimit.Limiter 同形；中间件只声明自己用的部分，不 import 具体实现。
type Limiter interface {
	Allow(ctx context.Context, key string) (bool, time.Duration, error)
}

// RateLimit 按 IP 限流；limiter 为 nil 时直接放行。
//
// 依赖失败时放行（fail-open）：限流服务挂掉不应该把正常用户挡在门外，
// 真正的兜底由网关和监控补。
func RateLimit(limiter Limiter, prefix string) gin.HandlerFunc {
	if limiter == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		allowed, retryAfter, err := limiter.Allow(c.Request.Context(), prefix+":"+c.ClientIP())
		if err != nil || allowed {
			c.Next()
			return
		}
		if retryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
		}
		response.Fail(c, errcode.ErrTooManyRequests)
	}
}
