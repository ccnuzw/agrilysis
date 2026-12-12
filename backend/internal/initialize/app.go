// Package initialize 负责初始化服务并组装依赖。
//
// 依赖组装只允许发生在这里（A4）：不引入 DI 框架，也没有包级可变单例。
package initialize

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/agent/llm"
	"github.com/ccnuzw/agrilysis/internal/cache"
	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/pkg/logger"
	"github.com/ccnuzw/agrilysis/internal/pkg/ratelimit"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
	"github.com/ccnuzw/agrilysis/internal/repository"
	"github.com/ccnuzw/agrilysis/internal/router"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// shutdownTimeout 是优雅关闭的最长等待时间，超时后强制断开。
const shutdownTimeout = 10 * time.Second

// App 持有应用运行所需的组件。
type App struct {
	cfg    *config.Config
	log    *slog.Logger
	db     *gorm.DB
	rdb    *redis.Client
	server *http.Server
}

// New 按配置创建应用：初始化日志 → 连数据库（含迁移）→ 连缓存 → 组装路由 → 创建 HTTP 服务。
//
// 任一步失败都直接返回错误，不带病启动：连不上库的服务对外只会一直报错，
// 早失败反而更容易定位。
func New(cfg *config.Config) (*App, error) {
	log := logger.New(cfg.Log.Level, cfg.Log.Format)
	logger.SetDefault(log)

	// 密钥先定下来：配错或生产环境缺失都要在连库之前失败，省得排查时怀疑数据库。
	if err := resolveAuthSecret(cfg, log); err != nil {
		return nil, err
	}

	// 数据加密主密钥与 JWT 签名密钥解耦：单独校验，轮换令牌密钥不影响已落库密文。
	if err := resolveEncryptionKey(cfg, log); err != nil {
		return nil, err
	}

	db, err := NewDB(cfg.Database, log)
	if err != nil {
		return nil, err
	}
	rdb, err := NewRedis(cfg.Redis, log)
	if err != nil {
		// 已经开出来的连接池要关掉，别在启动失败路径上泄漏连接。
		closeDB(db)
		return nil, err
	}

	// 数据访问入口只包一次：就绪探活与业务仓储共用同一个连接池。
	var repoDB *repository.DB
	if db != nil {
		repoDB = repository.NewDB(db)
	}

	authLimiter := newAuthLimiter(cfg.Auth.RateLimit, rdb)
	var auditRepo *repository.AuditRepo
	var auditSvc *service.AuditService
	if repoDB != nil {
		auditRepo = repository.NewAuditRepo(repoDB)
		auditSvc = service.NewAuditService(auditRepo)
	}
	authSvc, accountSvc, userAdminSvc := newUserServices(repoDB, cfg.Auth, authLimiter, auditRepo, auditSvc)
	providerSvc, err := newModelProviderService(repoDB, cfg.Security.EncryptionKey)
	if err != nil {
		closeDB(db)
		return nil, err
	}
	if providerSvc != nil {
		// 历史版本用 auth.secret 派生密钥加密供应商 API Key；启动时显式校验并幂等升级到独立数据密钥。
		// 无数据库时 providerSvc 为 nil，因此不会触碰迁移路径。
		if err := providerSvc.UpgradeAPIKeyEncryption(context.Background(), secret.DeriveKey(cfg.Auth.Secret)); err != nil {
			closeDB(db)
			return nil, fmt.Errorf("升级供应商 API Key 加密失败: %w", err)
		}
	}

	// 农产品决策切片：没有数据库时不注册（repo 需要连接池）。
	var agriSvc *service.AgriService
	if repoDB != nil {
		agriSvc = service.NewAgriService(repository.NewAgriRepo(repoDB))
	}

	engine := router.New(router.Deps{
		Logger:         log,
		Config:         cfg,
		Readiness:      newReadiness(repoDB, rdb),
		Auth:           authSvc,
		Account:        accountSvc,
		UserAdmin:      userAdminSvc,
		ModelProviders: providerSvc,
		Agri:           agriSvc,
		Audit:          auditSvc,
		AuthStore:      newAuthStore(repoDB),
		AuthLimiter:    authLimiter,
	})

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: engine,
		// 显式设置头部超时，避免慢连接长期占用连接数。
		ReadHeaderTimeout: 10 * time.Second,
	}
	return &App{cfg: cfg, log: log, db: db, rdb: rdb, server: srv}, nil
}

// newReadiness 组装就绪检查的依赖清单。
//
// 用 interface 变量 + 判空赋值，避免「nil 指针装进 interface 变成非 nil」那个经典坑：
// 直接写 Pinger: repoDB 在 repoDB 为 nil 时会得到一个非 nil 的 interface，
// 探活时就会 panic 而不是报「未配置」。
func newReadiness(repoDB *repository.DB, rdb *redis.Client) *service.ReadinessService {
	var dbPinger service.Pinger
	if repoDB != nil {
		dbPinger = repoDB
	}
	var cachePinger service.Pinger
	if rdb != nil {
		cachePinger = cache.NewRedisPinger(rdb)
	}
	return service.NewReadinessService(
		service.Dependency{Name: "db", Pinger: dbPinger},
		service.Dependency{Name: "cache", Pinger: cachePinger},
	)
}

// newUserServices 组装认证、账号自助与用户管理服务；没有数据库时全部返回 nil，相关路由不注册。
func newUserServices(repoDB *repository.DB, cfg config.Auth, limiter service.Limiter, auditRepo *repository.AuditRepo, auditSvc *service.AuditService) (*service.AuthService, *service.AccountService, *service.UserService) {
	if repoDB == nil {
		return nil, nil, nil
	}
	repo := repository.NewUserRepo(repoDB)
	opts := service.AuthOptions{
		Secret:  cfg.Secret,
		TTL:     cfg.AccessTTL,
		Issuer:  cfg.Issuer,
		Limiter: limiter,
	}
	settingRepo := repository.NewSystemSettingRepo(repoDB)
	return service.NewAuthService(repo, settingRepo, opts, auditSvc),
		service.NewAccountService(repo, opts),
		service.NewUserService(repo, auditRepo, settingRepo)
}

// newAuthStore 返回鉴权中间件使用的用户状态仓储；没有数据库时返回 nil，只验签。
func newAuthStore(repoDB *repository.DB) middleware.UserStateStore {
	if repoDB == nil {
		return nil
	}
	return repository.NewUserRepo(repoDB)
}

// newModelProviderService 组装 模型管理服务；没有数据库时返回 nil。
// 供应商密钥用主密钥派生出的 AES-256 密钥加密后落库，密钥本身不进数据库。
func newModelProviderService(repoDB *repository.DB, masterSecret string) (*service.ModelProviderService, error) {
	if repoDB == nil {
		return nil, nil
	}
	catalog, err := llm.LoadFactsCatalog("")
	if err != nil {
		return nil, err
	}
	return service.NewModelProviderService(
		repository.NewModelProviderRepo(repoDB),
		repository.NewProviderModelRepo(repoDB),
		repository.NewUserModelPreferenceRepo(repoDB),
		secret.DeriveKey(masterSecret),
		catalog,
	), nil
}

// newAuthLimiter 按配置构造限流器：Redis 可用时跨实例共享，否则进程内。
func newAuthLimiter(cfg config.RateLimit, rdb *redis.Client) middleware.Limiter {
	if !cfg.Enabled {
		return nil
	}
	if rdb != nil {
		return ratelimit.NewRedis(rdb, cfg.Window, cfg.MaxAttempts)
	}
	return ratelimit.NewMemory(cfg.Window, cfg.MaxAttempts)
}

// Run 启动 HTTP 服务并阻塞，收到 SIGINT / SIGTERM 后优雅关闭。
func (a *App) Run() error {
	errCh := make(chan error, 1)
	go func() {
		a.log.Info("服务启动", "addr", a.server.Addr, "env", a.cfg.Env)
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return fmt.Errorf("服务异常退出: %w", err)
	case sig := <-quit:
		a.log.Info("收到退出信号，开始关闭", "signal", sig.String())
	}

	// 关闭用独立的 ctx：请求的 ctx 在收到信号时可能已被取消，拿它做超时会立即失败。
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := a.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("优雅关闭失败: %w", err)
	}

	// 顺序：先停止接收请求，再关缓存，最后关数据库 —— 反过来的话停在处理中的请求会拿到空连接。
	if a.rdb != nil {
		if err := a.rdb.Close(); err != nil {
			a.log.Warn("关闭 Redis 失败", "err", err.Error())
		}
	}
	closeDB(a.db)
	a.log.Info("服务已关闭")
	return nil
}

// closeDB 关闭数据库连接池，nil 时安全返回。
func closeDB(db *gorm.DB) {
	if db == nil {
		return
	}
	sqlDB, err := db.DB()
	if err != nil {
		return
	}
	_ = sqlDB.Close()
}
