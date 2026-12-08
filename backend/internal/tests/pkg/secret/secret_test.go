// Package secret_test 校验落库密钥的加解密与错钥失败。
package secret_test

import (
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
