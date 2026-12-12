package initialize

import (
	"log/slog"

	"github.com/ccnuzw/agrilysis/internal/config"
)

// ExportResolveEncryptionKey 暴露 resolveEncryptionKey，供 internal/tests/initialize 断言密钥解析规则。
//
// 与其它 export_testing.go 一样，业务代码不得引用本文件里的符号（T3）。
func ExportResolveEncryptionKey(cfg *config.Config, log *slog.Logger) error {
	return resolveEncryptionKey(cfg, log)
}
