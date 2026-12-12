package initialize

import (
	"fmt"
	"log/slog"

	"github.com/ccnuzw/agrilysis/internal/config"
)

// minEncryptionKeyLen 是数据加密主密钥的最小长度（256 位）。
const minEncryptionKeyLen = 32

// devEncryptionKey 是本地 debug 环境未配置主密钥时的兜底值。
//
// 与 auth.secret 不同，这里不能用每次进程随机生成的密钥：加密密钥一变，
// 库里已存的供应商 APIKey 就再也解不开。开发期固定一个公开的占位密钥即可，
// 生产由 APP_SECURITY_ENCRYPTION_KEY 覆盖（非 debug 缺失直接拒绝启动）。
const devEncryptionKey = "agrilysis-dev-only-encryption-key-do-not-use-in-prod-0123456789"

// resolveEncryptionKey 决定本次进程用哪个数据加密主密钥，并把结果写回 cfg。
//
// 规则与 auth.secret 对齐，但密钥必须唯一且稳定，且与 JWT 签名密钥解耦：
//   - 配了且够长 → 用它；
//   - 配了但太短 → 拒绝启动；
//   - 没配：生产（非 debug）直接拒绝启动，本地回退到固定开发密钥并告警。
func resolveEncryptionKey(cfg *config.Config, log *slog.Logger) error {
	if cfg.Security.EncryptionKey != "" {
		if len(cfg.Security.EncryptionKey) < minEncryptionKeyLen {
			return fmt.Errorf("security.encryption_key 至少 %d 字节，当前 %d 字节", minEncryptionKeyLen, len(cfg.Security.EncryptionKey))
		}
		return nil
	}
	if cfg.Server.Mode != "debug" {
		return fmt.Errorf("生产环境必须注入 security.encryption_key（APP_SECURITY_ENCRYPTION_KEY），至少 %d 字节", minEncryptionKeyLen)
	}
	cfg.Security.EncryptionKey = devEncryptionKey
	log.Warn("未配置 security.encryption_key，已回退到内置开发密钥：仅限本地，生产必须注入 APP_SECURITY_ENCRYPTION_KEY")
	return nil
}
