// Package logger 提供结构化日志。
//
// 只用标准库 log/slog，不引第三方日志库：结构化字段、JSON 输出、级别过滤都是内置的。
// 需要日志切割时，只在本包加 lumberjack，不要把输出目标散到业务代码里。
package logger

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// New 按配置创建 logger。
//
// level 取 debug / info / warn / error，无法识别时用 info；
// format 取 json / text，无法识别时用 json。
func New(level, format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(level)}
	var handler slog.Handler
	if strings.EqualFold(format, "text") {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(handler)
}

// SetDefault 把 logger 设为进程默认值，供日志边界（中间件、response）使用。
//
// 只允许在启动期调用一次；业务代码一律用注入的 *slog.Logger，不要读全局。
func SetDefault(log *slog.Logger) {
	slog.SetDefault(log)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "", "info":
		return slog.LevelInfo
	default:
		// 配置写错时不阻断启动，退回 info 并在首次日志里能看出级别是默认值。
		fmt.Fprintf(os.Stderr, "未知日志级别 %q，已回退为 info\n", level)
		return slog.LevelInfo
	}
}
