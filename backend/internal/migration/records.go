package migration

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sort"
	"time"
)

// createRecordTableSQL 由迁移器自己建，所以它不在 migrations/ 里：
// 记录表必须先于任何迁移存在，否则没法记「跑过哪些」。
const createRecordTableSQL = `CREATE TABLE IF NOT EXISTS ` + recordTable + ` (
	filename    TEXT PRIMARY KEY,
	checksum    TEXT NOT NULL,
	app_version TEXT NOT NULL,
	duration_ms BIGINT NOT NULL DEFAULT 0,
	applied_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`

// appliedRecord 是 schema_migrations 里的一行。
type appliedRecord struct {
	filename   string
	checksum   string
	appVersion string
	durationMs int64
	appliedAt  time.Time
}

// execer 让「连接」和「事务」都能用来写执行记录。
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// loadApplied 读取已执行的迁移记录。
func loadApplied(ctx context.Context, conn *sql.Conn) (map[string]appliedRecord, error) {
	rows, err := conn.QueryContext(ctx,
		"SELECT filename, checksum, app_version, duration_ms, applied_at FROM "+recordTable)
	if err != nil {
		return nil, fmt.Errorf("读取迁移记录失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	applied := make(map[string]appliedRecord)
	for rows.Next() {
		var r appliedRecord
		if err := rows.Scan(&r.filename, &r.checksum, &r.appVersion, &r.durationMs, &r.appliedAt); err != nil {
			return nil, fmt.Errorf("解析迁移记录失败: %w", err)
		}
		applied[r.filename] = r
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取迁移记录失败: %w", err)
	}
	return applied, nil
}

// checkApplied 在动手之前先把「不能跑」的情况挑出来：
// 已执行的文件被改过（checksum 不一致）；或库里有本程序不认识的迁移（库比程序新）。
func checkApplied(files []migrationFile, applied map[string]appliedRecord, opts Options) error {
	known := make(map[string]bool, len(files))
	for _, f := range files {
		known[f.name] = true
		if r, ok := applied[f.name]; ok && r.checksum != f.checksum {
			return fmt.Errorf("迁移文件 %s 在执行后被修改过（checksum 不一致）；"+
				"已发布的迁移不能改，要修正请新增一个迁移文件", f.name)
		}
	}
	return checkUnknownMigrations(known, applied, opts)
}

// checkUnknownMigrations 处理「库里有、程序里没有」的迁移：默认拒绝启动，
// 因为很可能把旧程序接到了已经升级过的库上。
func checkUnknownMigrations(known map[string]bool, applied map[string]appliedRecord, opts Options) error {
	for _, name := range sortedNames(applied) {
		if known[name] {
			continue
		}
		if !opts.AllowNewerSchema {
			return fmt.Errorf("数据库已执行过本程序没有的迁移 %s（由 v%s 执行），当前程序是 v%s；"+
				"请升级程序，或在确认这些迁移向后兼容后设置 database.allow_newer_schema=true",
				name, applied[name].appVersion, opts.AppVersion)
		}
		opts.Logger.Warn("数据库有本程序没有的迁移，已按 allow_newer_schema 放行",
			slog.String("file", name), slog.String("applied_by", applied[name].appVersion))
	}
	return nil
}

// applyPending 按顺序执行还没跑过的迁移。中途失败立即返回，剩下的不动。
func applyPending(
	ctx context.Context,
	conn *sql.Conn,
	files []migrationFile,
	applied map[string]appliedRecord,
	opts Options,
) error {
	for _, f := range files {
		if _, done := applied[f.name]; done {
			continue
		}
		start := time.Now()
		if err := applyOne(ctx, conn, f, opts.AppVersion); err != nil {
			return fmt.Errorf("执行迁移 %s 失败: %w", f.name, err)
		}
		opts.Logger.Info("数据库迁移完成",
			slog.String("file", f.name),
			slog.Duration("cost", time.Since(start)),
		)
	}
	return nil
}

// applyOne 执行一个迁移文件并写记录。
//
// 普通文件整体包在一个事务里，失败全回滚 —— 半截结构最要命。
// .notx.sql 不包事务（CREATE INDEX CONCURRENTLY 这类语句不能进事务），
// 所以写这种文件时必须自己保证幂等。
func applyOne(ctx context.Context, conn *sql.Conn, f migrationFile, appVersion string) error {
	start := time.Now()
	if f.noTx {
		if _, err := conn.ExecContext(ctx, f.content); err != nil {
			return err
		}
		return insertRecord(ctx, conn, f, appVersion, time.Since(start))
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 迁移动不动就 ALTER TABLE，卡在别人的长事务上会把整个启动拖死，给个上限。
	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '"+statementLockTimeout+"'"); err != nil {
		return fmt.Errorf("设置锁超时失败: %w", err)
	}
	// 没有参数时 pgx 走简单查询协议，一个文件里可以放多条语句。
	if _, err := tx.ExecContext(ctx, f.content); err != nil {
		return err
	}
	if err := insertRecord(ctx, tx, f, appVersion, time.Since(start)); err != nil {
		return err
	}
	return tx.Commit()
}

func insertRecord(ctx context.Context, conn execer, f migrationFile, appVersion string, cost time.Duration) error {
	_, err := conn.ExecContext(ctx,
		"INSERT INTO "+recordTable+" (filename, checksum, app_version, duration_ms) VALUES ($1, $2, $3, $4)",
		f.name, f.checksum, appVersion, cost.Milliseconds())
	if err != nil {
		return fmt.Errorf("写入迁移记录 %s 失败: %w", f.name, err)
	}
	return nil
}

// sortedNames 让输出顺序稳定，报错和 status 都按文件名排。
func sortedNames(applied map[string]appliedRecord) []string {
	names := make([]string, 0, len(applied))
	for name := range applied {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
