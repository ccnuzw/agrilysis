// Package router 注册路由与中间件。
package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/handler"
	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// Deps 是构造路由所需的依赖，由 initialize 组装后传入（A4）。
type Deps struct {
	// Logger 是注入的日志器，中间件用它记录访问日志。
	Logger *slog.Logger
	// Config 提供运行模式、跨域来源等路由级配置。
	Config *config.Config
	// Readiness 用于 /ready 探活；为 nil 时不注册该路由。
	Readiness *service.ReadinessService
	// Auth 提供注册、登录与当前用户；为 nil 时（没配数据库）不注册鉴权路由。
	Auth *service.AuthService
}

// New 构造 gin 引擎并注册全部路由。
//
// 中间件顺序有依赖：RequestID 必须最前（后面都要用它），Recovery 要在 Logger 之后，
// 这样 panic 转成的 500 也能被访问日志记到。
func New(d Deps) *gin.Engine {
	gin.SetMode(ginMode(d.Config.Server.Mode))

	engine := gin.New()
	engine.Use(
		middleware.RequestID(),
		middleware.Logger(d.Logger),
		middleware.Recovery(d.Logger),
		middleware.CORS(d.Config.Server.AllowOrigins),
	)

	health := handler.NewHealthHandler()
	engine.GET("/health", health.Get)

	// 业务接口统一挂在 /api/v1 下；新增模块时在这里注册，依赖由 initialize 组装后传进 Deps。
	v1 := engine.Group("/api/v1")
	v1.GET("/health", health.Get)

	// 就绪检查与 liveness 分开：/health 只证明进程活着，/ready 才碰依赖。
	// 两个前缀都挂，负载均衡直接用 /ready，前端走 /api/v1/ready。
	if d.Readiness != nil {
		ready := handler.NewReadinessHandler(d.Readiness, d.Logger)
		engine.GET("/ready", ready.Get)
		v1.GET("/ready", ready.Get)
	}

	// 鉴权：注册与登录是公开的，其余接口挂在 authed 分组下，由中间件校验令牌。
	// 新增需要登录的接口，一律注册到 authed 上——这是默认值，别反过来。
	if d.Auth != nil {
		authHandler := handler.NewAuthHandler(d.Auth)
		v1.POST("/auth/register", authHandler.Register)
		v1.POST("/auth/login", authHandler.Login)

		authed := v1.Group("", middleware.Auth(d.Config.Auth.Secret, d.Config.Auth.Issuer))
		authed.GET("/auth/profile", authHandler.Profile)
	}

	// 找不到路由时也走统一响应：gin 默认返回纯文本，前端没法按 code 处理（A6）。
	engine.NoRoute(func(c *gin.Context) {
		response.Fail(c, errcode.ErrNotFound)
	})
	// 方法不允许时返回 405，而不是 404：路径存在、只是动词不对，说清楚才能让调用方改对。
	engine.HandleMethodNotAllowed = true
	engine.NoMethod(func(c *gin.Context) {
		response.Fail(c, errcode.ErrMethodNotAllowed)
	})

	return engine
}

// ginMode 把配置里的模式转成 gin 常量。
//
// 只有显式写 debug 才开调试输出，其余（含拼错的值）都按 release 处理，避免线上误开。
func ginMode(mode string) string {
	if mode == gin.DebugMode {
		return gin.DebugMode
	}
	return gin.ReleaseMode
}
