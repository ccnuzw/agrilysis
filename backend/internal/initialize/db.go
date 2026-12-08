package initialize

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/migration"
	"github.com/ccnuzw/agrilysis/internal/pkg/gormlog"
	"github.com/ccnuzw/agrilysis/internal/pkg/version"
)

// migrateTimeout 是启动时执行迁移的总时限，包含等其它实例释放迁移锁的时间。
const migrateTimeout = 15 * time.Minute

// NewDB 连接 PostgreSQL 并按配置执行迁移。
//
// 三种情况：
//   - 没配 DSN：返回 (nil, nil)，数据能力不可用但服务照常起（本地只调接口时用得上）；
//   - 配了 DSN 但连不上：直接失败，别让服务带病运行；
//   - auto_migrate 关闭：只检查并提醒有没有待执行的迁移，不动结构。
func NewDB(cfg config.Database, log *slog.Logger) (*gorm.DB, error) {
	if cfg.DSN == "" {
		log.Warn("未配置 database.dsn，数据库相关能力不可用")
		return nil, nil
	}
	db, err := OpenDB(cfg, log)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), migrateTimeout)
	defer cancel()

	if !cfg.AutoMigrate {
		warnPendingMigrations(ctx, db, cfg, log)
		return db, nil
	}
	if err := migration.Run(ctx, db, migrationOptions(cfg, log)); err != nil {
		return nil, fmt.Errorf("数据库迁移失败: %w", err)
	}
	return db, nil
}

// OpenDB 连接 PostgreSQL 并设置连接池，不执行迁移。
func OpenDB(cfg config.Database, log *slog.Logger) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{
		Logger: gormlog.New(log, parseGormLogLevel(cfg.LogLevel), cfg.SlowThreshold),
		// 把驱动的原生错误翻译成 GORM 的哨兵（ErrDuplicatedKey 等），
		// 否则数据层只能按 pgx 的错误码判断，换驱动就要改业务。
		TranslateError: true,
	})
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("取数据库连接池失败: %w", err)
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	// gorm.Open 是懒连接，这里 PING 一次，让「连不上」在启动时就暴露。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("数据库 ping 失败: %w", err)
	}
	return db, nil
}

// migrationOptions 由数据库配置得到迁移参数。
func migrationOptions(cfg config.Database, log *slog.Logger) migration.Options {
	return migration.Options{
		AppVersion:       version.Version,
		AllowNewerSchema: cfg.AllowNewerSchema,
		Logger:           log,
	}
}

// warnPendingMigrations 在关了自动迁移时提醒「库还差几步」，
// 免得新代码跑在旧结构上，报一堆看不懂的 SQL 错误。
func warnPendingMigrations(ctx context.Context, db *gorm.DB, cfg config.Database, log *slog.Logger) {
	status, err := migration.Status(ctx, db, migrationOptions(cfg, log))
	if err != nil {
		log.Warn("读取迁移状态失败，无法确认数据库结构是否最新", slog.String("err", err.Error()))
		return
	}
	pending := make([]string, 0, len(status))
	for _, item := range status {
		if !item.Applied {
			pending = append(pending, item.Filename)
		}
	}
	if len(pending) > 0 {
		log.Warn("有未执行的数据库迁移，请先跑 make migrate-up",
			slog.Any("pending", pending), slog.Int("count", len(pending)))
	}
}

func parseGormLogLevel(level string) gormlogger.LogLevel {
	switch level {
	case "silent":
		return gormlogger.Silent
	case "error":
		return gormlogger.Error
	case "info":
		return gormlogger.Info
	default:
		// warn 是默认档：只报错误和慢查询，不刷全量 SQL。
		return gormlogger.Warn
	}
}
