// Package secret_test 校验落库密钥的加解密、脱敏与错钥失败。
package secret_test

import (
	"strings"
	"testing"

	"github.com/ccnuzw/agrilysis/internal/pkg/secret"
)

func TestEncryptDecrypt(t *testing.T) {
	key := secret.DeriveKey("0123456789abcdef0123456789abcdef")
	encrypted, err := secret.Encrypt(key, "sk-secret")
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if encrypted == "sk-secret" || encrypted == "" {
		t.Fatalf("密文不应是明文或空串: %q", encrypted)
	}
	plain, err := secret.Decrypt(key, encrypted)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if plain != "sk-secret" {
		t.Errorf("解密结果不对: %q", plain)
	}
}

func TestDecryptWithWrongKey(t *testing.T) {
	encrypted, err := secret.Encrypt(secret.DeriveKey("key-one"), "sk-secret")
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if _, err := secret.Decrypt(secret.DeriveKey("key-two"), encrypted); err == nil {
		t.Fatal("错钥必须解密失败")
	}
}

func TestEmpty(t *testing.T) {
	key := secret.DeriveKey("key")
	if encrypted, err := secret.Encrypt(key, ""); err != nil || encrypted != "" {
		t.Fatalf("空明文应返回空串: %q %v", encrypted, err)
	}
	if plain, err := secret.Decrypt(key, ""); err != nil || plain != "" {
		t.Fatalf("空密文应返回空串: %q %v", plain, err)
	}
}

// TestMaskKey 校验展示用脱敏：够长的密钥只露前 4 位与后 4 位，短密钥不露任何字符。
func TestMaskKey(t *testing.T) {
	cases := []struct {
		name  string
		plain string
		want  string
	}{
		{name: "长密钥", plain: "sk-ant-api03-abcdefghijklmnop", want: "sk-a****mnop"},
		{name: "最小可展示长度", plain: "1234567890abcdef", want: "1234****cdef"},
		{name: "差一位到下限", plain: "1234567890abcde", want: "********"},
		{name: "短密钥", plain: "sk-test", want: "********"},
		{name: "单字符", plain: "k", want: "********"},
		{name: "空密钥", plain: "", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := secret.Mask(tc.plain); got != tc.want {
				t.Fatalf("Mask(%q) = %q，期望 %q", tc.plain, got, tc.want)
			}
		})
	}
}

// TestMaskKeyNeverLeaksShortKey 校验短密钥的任意片段都不会出现在脱敏结果里。
func TestMaskKeyNeverLeaksShortKey(t *testing.T) {
	const plain = "abcdEFGH12"
	masked := secret.Mask(plain)
	if strings.Contains(masked, "abcd") || strings.Contains(masked, "GH12") {
		t.Fatalf("短密钥不应暴露头尾: %q", masked)
	}
}
