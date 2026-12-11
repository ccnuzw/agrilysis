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

// RequestID 为每个请求生成服务端唯一的 X-Request-ID。
//
// 不接受客户端透传的 ID：request_id 同时是审计去重键，信任客户端头会让调用方
// 用重复 ID 抑制后续审计事件；日志关联也应以服务端 ID 为准。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := newRequestID()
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
