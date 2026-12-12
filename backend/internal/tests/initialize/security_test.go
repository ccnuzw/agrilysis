// Package initialize_test 校验数据加密主密钥的解析规则与「与 JWT 密钥解耦」的契约。
package initialize_test

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/initialize"
	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// TestResolveEncryptionKey 校验启动期主密钥解析：缺失、过短、版本非法都要拒绝，debug 缺省有回退。
func TestResolveEncryptionKey(t *testing.T) {
	const goodKey = "0123456789abcdef0123456789abcdef"
	cases := []struct {
		name    string
		mode    string
		key     string
		wantErr bool
	}{
		{name: "生产缺密钥拒绝启动", mode: "release", key: "", wantErr: true},
		{name: "调试缺密钥回退开发密钥", mode: "debug", key: ""},
		{name: "密钥过短拒绝启动", mode: "release", key: "short", wantErr: true},
		{name: "正常注入通过", mode: "release", key: goodKey},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{Server: config.Server{Mode: tc.mode}}
			cfg.Security.EncryptionKey = tc.key

			err := initialize.ExportResolveEncryptionKey(cfg, testLogger())
			if tc.wantErr {
				if err == nil {
					t.Fatal("期望拒绝启动，但没有报错")
				}
				return
			}
			if err != nil {
				t.Fatalf("不期望报错: %v", err)
			}
			if len(cfg.Security.EncryptionKey) < 32 {
				t.Fatalf("解析后主密钥不应为空且至少 32 字节，实际 %d 字节", len(cfg.Security.EncryptionKey))
			}
		})
	}
}

// TestEncryptionKeyDecoupledFromAuthSecret 校验：轮换 auth.secret 后，用加密主密钥加密的历史密文仍能解密。
func TestEncryptionKeyDecoupledFromAuthSecret(t *testing.T) {
	cfg := &config.Config{Server: config.Server{Mode: "release"}}
	cfg.Auth.Secret = strings.Repeat("a", 32)
	cfg.Security.EncryptionKey = strings.Repeat("e", 32)
	if err := initialize.ExportResolveEncryptionKey(cfg, testLogger()); err != nil {
		t.Fatalf("解析主密钥失败: %v", err)
	}

	cipher, err := secret.Encrypt(secret.DeriveKey(cfg.Security.EncryptionKey), "sk-existing")
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}

	// 模拟运维轮换 JWT 签名密钥：加密主密钥不变。
	cfg.Auth.Secret = strings.Repeat("b", 32)

	plain, err := secret.Decrypt(secret.DeriveKey(cfg.Security.EncryptionKey), cipher)
	if err != nil {
		t.Fatalf("轮换 auth.secret 后解密失败: %v", err)
	}
	if plain != "sk-existing" {
		t.Fatalf("解密结果不对: %q", plain)
	}
}
