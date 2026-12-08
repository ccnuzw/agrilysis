// Package middleware 提供 gin 中间件。
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
)

// CtxRequestIDKey 是请求 ID 在 gin.Context 中的键。
const CtxRequestIDKey = reqctx.RequestID

// CtxUserIDKey 是登录用户 ID 在 gin.Context 中的键，由鉴权中间件写入。
const CtxUserIDKey = reqctx.UserID

// HeaderRequestID 是透传请求 ID 的响应头。
const HeaderRequestID = "X-Request-ID"

// RequestID 为每个请求生成或透传 X-Request-ID。
//
// 前端带上已有的 ID 时沿用，便于把前端日志与后端日志串起来；没有则新生成一个。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderRequestID)
		if id == "" {
			id = newRequestID()
		}
		c.Set(reqctx.RequestID, id)
		c.Header(HeaderRequestID, id)
		c.Next()
	}
}

// newRequestID 生成 16 字节的随机十六进制串；随机源不可用时退回纳秒时间戳。
func newRequestID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
