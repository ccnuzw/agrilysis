// Package migration 在服务启动时执行版本化的 SQL 迁移。
//
// 三条约束决定了实现方式：
//   - 迁移文件内嵌进二进制（backend/migrations），部署只搬一个文件，不会漏掉 SQL；
//   - 执行记录写在 schema_migrations 并带 checksum，已发布的文件被改过就拒绝启动；
//   - 多实例同时启动用 PostgreSQL advisory lock 串行化，只有一个实例真正执行。
//
// 迁移只向前，没有 down。删列 / 改名 / 改类型按 Expand–Contract 拆两个版本做（G7）。
package migration

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/migrations"
)

const (
	// recordTable 记录已执行的迁移；checksum 用来发现「已发布的文件被改过」。
	recordTable = "schema_migrations"
	// lockKey 是迁移用的 advisory lock 键，库内唯一即可，换个随机数免得和别人撞。
	lockKey int64 = 7_402_691_588_213_904_101
	// defaultLockWait 是等其他实例做完迁移的最长等待时间。
	defaultLockWait = 10 * time.Minute
	// lockPollInterval 是抢锁失败后的重试间隔。
	lockPollInterval = 200 * time.Millisecond
	// lockWarnAfter 是「等这么久还没拿到锁」就开始打警告的阈值。
	lockWarnAfter = 5 * time.Second
	// statementLockTimeout 限制单个迁移等表锁的时间，避免 ALTER TABLE 卡住启动。
	statementLockTimeout = "30s"
	// unknownVersion 是程序没注入版本号时的占位值。
	unknownVersion = "unknown"
)

// Options 是 Run / Status 的参数，零值字段取默认值。
type Options struct {
	// FS 是迁移文件来源；nil 时用内嵌的 migrations.FS。
	FS fs.FS
	// AppVersion 是当前程序版本，写进执行记录，排查时能看出「哪一版跑的迁移」。
	AppVersion string
	// AllowNewerSchema 为真时，库里存在本程序没有的迁移也照常启动。
	// 只在确认那些迁移向后兼容（例如回滚到旧版本）时打开。
	AllowNewerSchema bool
	// LockWait 是等迁移锁的上限。
	LockWait time.Duration
	// Logger 用于记录迁移过程；nil 时丢弃日志。
	Logger *slog.Logger
}

// Run 执行全部未执行的迁移。任何一步失败都返回错误，调用方应中止启动 ——
// 不能让新代码跑在没迁移完的库上。
func Run(ctx context.Context, db *gorm.DB, opts Options) error {
	opts = withDefaults(opts)
	files, err := loadFiles(opts.FS)
	if err != nil {
		return err
	}
	conn, err := singleConn(ctx, db)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	// advisory lock 是会话级的：加锁、执行、解锁必须在同一条连接上，
	// 所以下面所有操作都用 conn，不经过连接池。
	if err := acquireLock(ctx, conn, opts); err != nil {
		return err
	}
	defer releaseLock(conn)

	if _, err := conn.ExecContext(ctx, createRecordTableSQL); err != nil {
		return fmt.Errorf("创建 %s 失败: %w", recordTable, err)
	}
	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return err
	}
	if err := checkApplied(files, applied, opts); err != nil {
		return err
	}
	return applyPending(ctx, conn, files, applied, opts)
}

// singleConn 从连接池取一条独占连接，迁移全程用它。
func singleConn(ctx context.Context, db *gorm.DB) (*sql.Conn, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("取数据库连接池失败: %w", err)
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("获取迁移连接失败: %w", err)
	}
	return conn, nil
}

func withDefaults(opts Options) Options {
	if opts.FS == nil {
		opts.FS = migrations.FS
	}
	if opts.LockWait <= 0 {
		opts.LockWait = defaultLockWait
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	if opts.AppVersion == "" {
		opts.AppVersion = unknownVersion
	}
	return opts
}

// acquireLock 循环尝试拿 advisory lock：别的实例正在迁移就等它做完，最多等 opts.LockWait。
func acquireLock(ctx context.Context, conn *sql.Conn, opts Options) error {
	ctx, cancel := context.WithTimeout(ctx, opts.LockWait)
	defer cancel()

	start := time.Now()
	warned := false
	for {
		var ok bool
		if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", lockKey).Scan(&ok); err != nil {
			return fmt.Errorf("获取迁移锁失败: %w", err)
		}
		if ok {
			return nil
		}
		// 只警告一次，避免刷屏；仍然继续等。
		if !warned && time.Since(start) > lockWarnAfter {
			opts.Logger.Warn("另一个实例正在执行数据库迁移，等待它完成")
			warned = true
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("等待迁移锁超时（%s），可能有实例卡在迁移中: %w", opts.LockWait, ctx.Err())
		case <-time.After(lockPollInterval):
		}
	}
}

// releaseLock 尽力释放锁。连接关闭时锁本来也会随会话释放，这里只是让后来的实例早点开始。
func releaseLock(conn *sql.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", lockKey)
}
