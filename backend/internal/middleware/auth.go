package middleware

import (
	"context"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
)

// bearerPrefix 是 Authorization 头的前缀，大小写不敏感。
const bearerPrefix = "bearer "

// UserStateStore 是鉴权中间件校验令牌版本与账号状态所需的最小数据能力。
//
// 由 repository.UserRepo 实现；中间件只声明自己用得到的字段，不依赖整个用户模型。
type UserStateStore interface {
	GetAuthState(ctx context.Context, id uint64) (version int64, role string, status int16, mustChange bool, err error)
}

// mustChangeAllowed 是首登强制改密期间仍然放行的接口。
//
// 只放行「自救」所需：查看自己的资料、改密码、退出所有设备。
// 新增任何账号自救接口时，必须同步加到这张表里，否则会被 20011 挡住。
func mustChangeAllowed(method, path string) bool {
	switch method + " " + path {
	case "GET /api/v1/auth/profile",
		"POST /api/v1/auth/password",
		"POST /api/v1/auth/logout-all":
		return true
	default:
		return false
	}
}

// Auth 校验令牌，通过后把用户身份写进上下文。
//
// 失败一律返回「未登录或登录已过期」（10002）：不区分「没带令牌 / 格式错 / 过期 / 伪造」，
// 前端处理方式相同，也没必要告诉外部这些差别。区别只在服务端日志里能看出请求路径与 request_id。
//
// store 可选：传入时还会校验 token_version 与账号状态，使改密码/停用/退出所有设备立即生效；
// 单项测试没有仓储时可以不传，只验签与 issuer。
func Auth(secret, issuer string, stores ...UserStateStore) gin.HandlerFunc {
	var store UserStateStore
	if len(stores) > 0 {
		store = stores[0]
	}
	return func(c *gin.Context) {
		raw := bearerToken(c.GetHeader("Authorization"))
		claims, err := token.Parse(secret, raw)
		// issuer 也要对：否则拿另一套系统同一密钥签的令牌就能混进来。
		if err != nil || claims.Issuer != issuer {
			response.Fail(c, errcode.ErrUnauthorized)
			return
		}

		role, mustChange, err := resolveAuthRole(c.Request.Context(), store, claims)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if mustChange && !mustChangeAllowed(c.Request.Method, c.Request.URL.Path) {
			response.Fail(c, errcode.ErrMustChangePassword)
			return
		}
		c.Set(reqctx.UserID, claims.UserID)
		c.Set(reqctx.Username, claims.Username)
		c.Set(reqctx.Role, role)
		c.Next()
	}
}

// resolveAuthRole 校验令牌版本与账号状态，并返回以库为准的角色与首登改密标记。
//
// store 为 nil 时只信任令牌里的角色，供单项测试使用；生产装配总会传入仓储。
func resolveAuthRole(ctx context.Context, store UserStateStore, claims token.Claims) (string, bool, error) {
	if store == nil {
		return claims.Role, false, nil
	}
	version, role, status, mustChange, err := store.GetAuthState(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return "", false, errcode.ErrUnauthorized
		}
		return "", false, errcode.ErrDependencyUnavailable
	}
	// 版本不一致说明令牌已被吊销：改密码、停用或退出所有设备后旧令牌立刻失效。
	if version != claims.Version {
		return "", false, errcode.ErrUnauthorized
	}
	if status == model.UserStatusPending {
		return "", false, errcode.ErrUserPending
	}
	if status != model.UserStatusActive {
		return "", false, errcode.ErrUserDisabled
	}
	return role, mustChange, nil
}

// RequireRole 要求当前用户具备指定角色之一；必须挂在 Auth 之后。
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(c *gin.Context) {
		if _, ok := allowed[c.GetString(reqctx.Role)]; !ok {
			response.Fail(c, errcode.ErrForbidden)
			return
		}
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
