// Command migrate 是独立的迁移工具。
//
// 服务启动时也会自动迁移（database.auto_migrate），这个命令用于两种场景：
//   - 部署前先把库升好，再滚动更新程序，缩容窗口里新老代码都能跑；
//   - 排查时只看状态：migrate status 是只读的，可以对着生产库随时跑。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/initialize"
	"github.com/ccnuzw/agrilysis/internal/migration"
	"github.com/ccnuzw/agrilysis/internal/pkg/logger"
	"github.com/ccnuzw/agrilysis/internal/pkg/version"
)

// runTimeout 是整个命令的总时限，防止卡在等锁上无人值守。
const runTimeout = 15 * time.Minute

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "迁移失败：%v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfgPath := flag.String("c", "configs/config.example.yaml", "配置文件路径")
	flag.Parse()

	action := flag.Arg(0)
	if action != "up" && action != "status" {
		return fmt.Errorf("用法：migrate [-c 配置文件] up|status（收到 %q）", action)
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if cfg.Database.DSN == "" {
		return fmt.Errorf("database.dsn 未配置：检查 %s 或环境变量 APP_DATABASE_DSN", *cfgPath)
	}

	log := logger.New(cfg.Log.Level, cfg.Log.Format)
	logger.SetDefault(log)

	// 这里用 OpenDB 而不是 NewDB：迁移由本命令自己控制，不让启动逻辑再跑一遍。
	db, err := initialize.OpenDB(cfg.Database, log)
	if err != nil {
		return err
	}
	defer closeDB(db)

	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()

	opts := migration.Options{
		AppVersion:       version.Version,
		AllowNewerSchema: cfg.Database.AllowNewerSchema,
		Logger:           log,
	}
	if action == "status" {
		return printStatus(ctx, db, opts)
	}
	return migration.Run(ctx, db, opts)
}

// printStatus 按迁移顺序列出状态；只读，不建记录表、不加锁。
func printStatus(ctx context.Context, db *gorm.DB, opts migration.Options) error {
	items, err := migration.Status(ctx, db, opts)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "%-8s %-40s %-10s %s\n", "状态", "文件", "执行版本", "耗时") //nolint:errcheck // 终端输出失败不需要处理
	for _, item := range items {
		state := statusText(item)
		fmt.Fprintf(os.Stdout, "%-8s %-40s %-10s %dms\n", //nolint:errcheck // 同上
			state, item.Filename, item.AppVersion, item.DurationMs)
	}
	return nil
}

// statusText 把布尔标志翻成人能读的四个状态。
//
// 「被改过」和「库里比程序新」是最危险的两种，单独用词标出来，
// 因为这两种都会导致启动被拒绝，却不是「没跑过」那么简单。
func statusText(item migration.FileStatus) string {
	switch {
	case item.Unknown:
		return "库更新"
	case item.Modified:
		return "被改过"
	case item.Applied:
		return "已执行"
	default:
		return "未执行"
	}
}

// closeDB 关闭连接池，失败也不影响退出码。
func closeDB(db *gorm.DB) {
	sqlDB, err := db.DB()
	if err != nil {
		return
	}
	_ = sqlDB.Close()
}
