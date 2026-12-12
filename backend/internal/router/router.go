// Package router 注册路由与中间件。
package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/handler"
	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/model"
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
	// Account 提供登录用户的自助管理。
	Account *service.AccountService
	// UserAdmin 提供管理端用户管理。
	UserAdmin *service.UserService
	// ModelProviders 提供模型供应商、模型目录与用户偏好。
	ModelProviders *service.ModelProviderService
	// Audit 提供操作审计查询、目录与导出；为 nil 时不注册审计路由。
	Audit *service.AuditService
	// Agri 提供农产品决策切片接口（观测→指标→观点→决策→一页纸）；为 nil 时不注册。
	Agri *service.AgriService
	// AuthStore 供鉴权中间件校验 token_version、状态与角色；为 nil 时只验签。
	AuthStore middleware.UserStateStore
	// AuthLimiter 按 IP 限制登录/注册；为 nil 时跳过。
	AuthLimiter middleware.Limiter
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

	registerAuthRoutes(v1, d)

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

// registerAuthRoutes 注册公开鉴权接口、登录后自助接口与管理端分组。
func registerAuthRoutes(v1 *gin.RouterGroup, d Deps) {
	if d.Auth == nil {
		return
	}
	authHandler := handler.NewAuthHandler(d.Auth)
	rateLimited := middleware.RateLimit(d.AuthLimiter, "auth:ip")
	v1.POST("/auth/register", rateLimited, authHandler.Register)
	v1.POST("/auth/login", rateLimited, authHandler.Login)
	v1.GET("/auth/registration-policy", authHandler.RegistrationPolicy)

	var auditRecorder middleware.AuditRecorder
	if d.Audit != nil {
		auditRecorder = d.Audit
	}
	authed := v1.Group("", middleware.Auth(d.Config.Auth.Secret, d.Config.Auth.Issuer, d.AuthStore), middleware.AuditFailure(auditRecorder))
	authed.GET("/auth/profile", authHandler.Profile)
	registerAccountRoutes(authed, d)
	registerModelProviderRoutes(authed, d)
	registerAdminRoutes(authed, d)
	registerAuditRoutes(authed, d)
	registerAgriRoutes(authed, d)
}

// registerAccountRoutes 注册登录用户的自助管理接口。
func registerAccountRoutes(authed *gin.RouterGroup, d Deps) {
	if d.Account == nil {
		return
	}
	accountHandler := handler.NewAccountHandler(d.Account)
	authed.PATCH("/auth/profile", accountHandler.UpdateProfile)
	authed.POST("/auth/password", accountHandler.ChangePassword)
	authed.POST("/auth/logout-all", accountHandler.LogoutAll)
}

// registerModelProviderRoutes 注册用户模型选择与管理端供应商/模型接口。
//
// 用户侧只暴露「可选模型」与自己的偏好；供应商与模型开关都挂在 admin 分组下。
func registerModelProviderRoutes(authed *gin.RouterGroup, d Deps) {
	if d.ModelProviders == nil {
		return
	}
	providerHandler := handler.NewModelProviderHandler(d.ModelProviders)
	authed.GET("/models", providerHandler.AvailableModels)
	authed.GET("/auth/model-preference", providerHandler.GetPreference)
	authed.PUT("/auth/model-preference", providerHandler.SavePreference)
	authed.DELETE("/auth/model-preference", providerHandler.ClearPreference)

	admin := authed.Group("/admin", middleware.RequireRole(model.RoleAdmin, model.RoleSuperAdmin))
	admin.GET("/model-providers", providerHandler.List)
	admin.POST("/model-providers", providerHandler.Create)
	admin.PUT("/model-providers/order", providerHandler.Reorder)
	admin.GET("/model-providers/:id", providerHandler.Get)
	admin.PATCH("/model-providers/:id", providerHandler.Update)
	admin.DELETE("/model-providers/:id", providerHandler.Delete)
	admin.POST("/model-providers/:id/sync", providerHandler.Sync)
	admin.GET("/model-providers/:id/models", providerHandler.Models)
	admin.PATCH("/model-providers/:id/models/:modelID", providerHandler.UpdateModel)
	admin.POST("/model-providers/:id/test", providerHandler.Test)
}

// registerAdminRoutes 注册管理端接口；具体权限由 service 再按目标角色判断。
func registerAdminRoutes(authed *gin.RouterGroup, d Deps) {
	if d.UserAdmin == nil {
		return
	}
	admin := authed.Group("/admin", middleware.RequireRole(model.RoleAdmin, model.RoleSuperAdmin))
	userAdminHandler := handler.NewUserAdminHandler(d.UserAdmin)
	admin.GET("/users", userAdminHandler.List)
	admin.GET("/users/stats", userAdminHandler.Stats)
	admin.POST("/users", userAdminHandler.Create)
	admin.GET("/users/:id", userAdminHandler.Get)
	admin.PATCH("/users/:id/role", userAdminHandler.UpdateRole)
	admin.PATCH("/users/:id/status", userAdminHandler.UpdateStatus)
	admin.POST("/users/:id/approve", userAdminHandler.Approve)
	admin.POST("/users/:id/reject", userAdminHandler.Reject)
	admin.POST("/users/:id/reset-password", userAdminHandler.ResetPassword)
	admin.POST("/users/:id/logout", userAdminHandler.ForceLogout)
	admin.GET("/users/:id/audit", userAdminHandler.Audit)
	admin.GET("/settings/registration", userAdminHandler.GetRegistration)
	admin.PUT("/settings/registration", userAdminHandler.UpdateRegistration)
}

// registerAuditRoutes 注册操作审计接口；meta 对管理员开放，全局列表/详情/导出只给超管。
func registerAuditRoutes(authed *gin.RouterGroup, d Deps) {
	if d.Audit == nil {
		return
	}
	auditHandler := handler.NewAuditHandler(d.Audit)
	admin := authed.Group("/admin", middleware.RequireRole(model.RoleAdmin, model.RoleSuperAdmin))
	admin.GET("/audit-logs/meta", auditHandler.Meta)

	superAdmin := authed.Group("/admin", middleware.RequireRole(model.RoleSuperAdmin))
	superAdmin.GET("/audit-logs", auditHandler.List)
	superAdmin.GET("/audit-logs/:id", auditHandler.Get)
	superAdmin.POST("/audit-logs/export", auditHandler.Export)
}

// registerAgriRoutes 注册农产品决策切片接口（全部需要登录）。
func registerAgriRoutes(authed *gin.RouterGroup, d Deps) {
	if d.Agri == nil {
		return
	}
	agriHandler := handler.NewAgriHandler(d.Agri)
	authed.POST("/agri/observations", agriHandler.IngestObservation)
	authed.GET("/agri/observations", agriHandler.ListObservations)
	authed.POST("/agri/indicators/region-spread", agriHandler.ComputeSpread)
	authed.POST("/agri/copilot/views/draft", agriHandler.DraftView)
	authed.POST("/agri/views", agriHandler.CreateView)
	authed.GET("/agri/views", agriHandler.ListViews)
	authed.GET("/agri/views/:id", agriHandler.GetView)
	authed.POST("/agri/decisions", agriHandler.CreateDecision)
	authed.GET("/agri/decisions/:id/one-pager", agriHandler.OnePager)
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
