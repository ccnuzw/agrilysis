// Package gormlog 把 GORM 的日志接到 slog。
//
// 不引第三套日志：gorm 默认会自己往 stdout 打彩色日志，那样线上会同时有两种格式、
// 两种级别，排查时对不上 request_id。这里实现 gormlogger.Interface，把 SQL 日志
// 和访问日志并到同一条流里。
package gormlog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// 日志来源标记，便于在日志系统里按 source 过滤。
const source = "gorm"

// Logger 是 gormlogger.Interface 的 slog 实现。
type Logger struct {
	l             *slog.Logger
	level         gormlogger.LogLevel
	slowThreshold time.Duration
}

// New 构造 GORM 日志适配器。
//
// level 取 silent / error / warn / info；slowThreshold <= 0 表示不报告慢查询。
func New(l *slog.Logger, level gormlogger.LogLevel, slowThreshold time.Duration) *Logger {
	if l == nil {
		l = slog.New(slog.DiscardHandler)
	}
	return &Logger{l: l, level: level, slowThreshold: slowThreshold}
}

// LogMode 返回改过级别的副本，不改动原实例（GORM 会按需临时调级别）。
func (g *Logger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	next := *g
	next.level = level
	return &next
}

// Info 记录 GORM 的普通信息。
func (g *Logger) Info(ctx context.Context, msg string, args ...any) {
	if g.level >= gormlogger.Info {
		g.l.InfoContext(ctx, fmt.Sprintf(msg, args...), slog.String("source", source))
	}
}

// Warn 记录 GORM 的警告。
func (g *Logger) Warn(ctx context.Context, msg string, args ...any) {
	if g.level >= gormlogger.Warn {
		g.l.WarnContext(ctx, fmt.Sprintf(msg, args...), slog.String("source", source))
	}
}

// Error 记录 GORM 的错误。
func (g *Logger) Error(ctx context.Context, msg string, args ...any) {
	if g.level >= gormlogger.Error {
		g.l.ErrorContext(ctx, fmt.Sprintf(msg, args...), slog.String("source", source))
	}
}

// Trace 记录单条 SQL 的执行情况，是慢查询排查的主要入口。
//
// 三档：执行出错 → error；超过慢阈值 → warn；否则在 info 级别下记 debug 明细。
// 查不到记录（ErrRecordNotFound）是正常业务分支，不当错误。
func (g *Logger) Trace(
	ctx context.Context,
	begin time.Time,
	fc func() (sql string, rowsAffected int64),
	err error,
) {
	if g.level <= gormlogger.Silent {
		return
	}
	cost := time.Since(begin)
	sql, rows := fc()
	attrs := []any{
		slog.String("source", source),
		slog.String("sql", sql),
		slog.Int64("rows", rows),
		slog.Duration("cost", cost),
	}

	switch {
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && g.level >= gormlogger.Error:
		g.l.ErrorContext(ctx, "SQL 执行失败", append(attrs, slog.String("err", err.Error()))...)
	case g.level >= gormlogger.Warn && g.slowThreshold > 0 && cost > g.slowThreshold:
		g.l.WarnContext(ctx, "慢查询", append(attrs, slog.Duration("slow_threshold", g.slowThreshold))...)
	case g.level >= gormlogger.Info:
		g.l.DebugContext(ctx, "SQL", attrs...)
	}
}
