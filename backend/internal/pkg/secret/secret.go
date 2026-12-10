// Package secret 用 AES-256-GCM 加密需要落库的敏感字段。
//
// 密钥由应用主密钥派生，不与被加密数据一起落库；密文格式为 nonce + ciphertext 的 base64。
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
)

// maskMinLen 是允许展示首尾片段的密钥最短长度（按字符计）。
//
// 短于这个长度时首 4 + 尾 4 会拼出太多原文，所以整体打码，不按实际长度回填星号。
const maskMinLen = 16

// maskPlaceholder 是短密钥的展示值，长度固定，不泄露密钥真实长度。
const maskPlaceholder = "********"

// DeriveKey 把任意长度的主密钥收敛成 32 字节 AES-256 密钥。
func DeriveKey(master string) []byte {
	sum := sha256.Sum256([]byte(master))
	return sum[:]
}

// Encrypt 加密明文；空明文返回空串。
func Encrypt(key []byte, plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("构造 AES 密钥失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("构造 GCM 失败: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("生成随机 nonce 失败: %w", err)
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt 解密密文；空密文返回空串。
func Decrypt(key []byte, encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("解码密文失败: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("构造 AES 密钥失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("构造 GCM 失败: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("密文长度不足")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("解密失败: %w", err)
	}
	return string(plain), nil
}

// Mask 把密钥压成展示用脱敏串：够长时露出前 4 位与后 4 位，中间固定 ****。
//
// 只给管理端回显用，任何情况下都不该把完整明文交给前端；空密钥返回空串。
func Mask(plain string) string {
	runes := []rune(plain)
	if len(runes) == 0 {
		return ""
	}
	if len(runes) < maskMinLen {
		return maskPlaceholder
	}
	return string(runes[:4]) + "****" + string(runes[len(runes)-4:])
}

// tempPasswordCharset 是临时密码字符集：去掉 0/O、1/l/I 这类易混淆字符。
const tempPasswordCharset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// GeneratePassword 用加密安全随机数生成临时密码。
//
// 只用于管理员建号与重置密码；调用方负责展示一次并通过强制改密收口。
func GeneratePassword(length int) (string, error) {
	if length < 8 {
		return "", fmt.Errorf("临时密码长度不能小于 8")
	}
	var b strings.Builder
	b.Grow(length)
	upper := big.NewInt(int64(len(tempPasswordCharset)))
	for i := 0; i < length; i++ {
		idx, err := rand.Int(rand.Reader, upper)
		if err != nil {
			return "", fmt.Errorf("生成随机字符失败: %w", err)
		}
		b.WriteByte(tempPasswordCharset[idx.Int64()])
	}
	return b.String(), nil
}
