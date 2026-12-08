package initialize

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ccnuzw/agrilysis/internal/config"
)

// minAuthSecretLen 是 HS256 密钥的最小长度（256 位）。
const minAuthSecretLen = 32

// resolveAuthSecret 决定本次进程用哪个密钥签发令牌，并把结果写回 cfg。
//
// 三条规则：
//   - 配了且够长 → 用它；
//   - 配了但太短 → 拒绝启动，短密钥的签名可以被暴力破解；
//   - 没配：生产（非 debug）直接拒绝启动，本地生成临时密钥并告警 ——
//     重启后旧令牌全失效，这是可接受的开发体验，但不能带进生产。
func resolveAuthSecret(cfg *config.Config, log *slog.Logger) error {
	if cfg.Auth.Secret != "" {
		if len(cfg.Auth.Secret) < minAuthSecretLen {
			return fmt.Errorf("auth.secret 至少 %d 字节，当前 %d 字节", minAuthSecretLen, len(cfg.Auth.Secret))
		}
		return nil
	}
	if cfg.Server.Mode != "debug" {
		return errors.New("生产环境必须注入 auth.secret（APP_AUTH_SECRET），至少 32 字节")
	}

	secret, err := randomSecret()
	if err != nil {
		return err
	}
	cfg.Auth.Secret = secret
	log.Warn("未配置 auth.secret，已生成本次进程的临时密钥：重启后所有令牌失效")
	return nil
}

// randomSecret 生成 32 字节随机密钥的十六进制串。
func randomSecret() (string, error) {
	buf := make([]byte, minAuthSecretLen)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成临时密钥失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
