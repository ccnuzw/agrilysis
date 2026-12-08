package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
)

// bearerPrefix 是 Authorization 头的前缀，大小写不敏感。
const bearerPrefix = "bearer "

// Auth 校验令牌，通过后把用户身份写进上下文。
//
// 失败一律返回「未登录或登录已过期」（10002）：不区分「没带令牌 / 格式错 / 过期 / 伪造」，
// 前端处理方式相同，也没必要告诉外部这些差别。区别只在服务端日志里能看出请求路径与 request_id。
func Auth(secret, issuer string) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := bearerToken(c.GetHeader("Authorization"))
		claims, err := token.Parse(secret, raw)
		// issuer 也要对：否则拿另一套系统同一密钥签的令牌就能混进来。
		if err != nil || claims.Issuer != issuer {
			response.Fail(c, errcode.ErrUnauthorized)
			return
		}
		c.Set(reqctx.UserID, claims.UserID)
		c.Set(reqctx.Username, claims.Username)
		c.Next()
	}
}

// bearerToken 从 Authorization 头里取出令牌；格式不对返回空串。
func bearerToken(header string) string {
	if len(header) <= len(bearerPrefix) || !strings.EqualFold(header[:len(bearerPrefix)], bearerPrefix) {
		return ""
	}
	return strings.TrimSpace(header[len(bearerPrefix):])
}
