// Package token_test 校验 JWT 的签发与验签，重点覆盖各类伪造与过期。
package token_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/pkg/token"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func newClaims(now time.Time) token.Claims {
	return token.Claims{
		UserID:    42,
		Username:  "alice",
		Issuer:    "agrilysis",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(time.Hour).Unix(),
	}
}

func TestSignAndParse(t *testing.T) {
	now := time.Now()
	raw, err := token.Sign(testSecret, newClaims(now))
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}

	claims, err := token.ParseAt(testSecret, raw, now)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if claims.UserID != 42 || claims.Username != "alice" || claims.Issuer != "agrilysis" {
		t.Errorf("载荷不对: %+v", claims)
	}
}

func TestParseRejectsExpired(t *testing.T) {
	now := time.Now()
	raw, err := token.Sign(testSecret, newClaims(now))
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	// 两小时后才来用，令牌只活一小时
	if _, err := token.ParseAt(testSecret, raw, now.Add(2*time.Hour)); !errors.Is(err, token.ErrExpired) {
		t.Fatalf("过期令牌应被拒绝，实际: %v", err)
	}
}

// 换密钥解析必须失败：否则拿到别处签的令牌就能进门。
func TestParseRejectsWrongSecret(t *testing.T) {
	raw, err := token.Sign(testSecret, newClaims(time.Now()))
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	other := "ffffffffffffffffffffffffffffffff"
	if _, err := token.Parse(other, raw); !errors.Is(err, token.ErrSignature) {
		t.Fatalf("换密钥应验签失败，实际: %v", err)
	}
}

// 改动载荷但沿用旧签名：签名对不上，必须拒绝。
func TestParseRejectsTamperedPayload(t *testing.T) {
	raw, err := token.Sign(testSecret, newClaims(time.Now()))
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	parts := strings.Split(raw, ".")
	tamperedPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"uid":1,"sub":"root","iss":"agrilysis","iat":1,"exp":9999999999}`))
	forged := parts[0] + "." + tamperedPayload + "." + parts[2]

	if _, err := token.Parse(testSecret, forged); !errors.Is(err, token.ErrSignature) {
		t.Fatalf("篡改载荷应验签失败，实际: %v", err)
	}
}

// alg 改成 none 是最经典的绕过手法，必须在校验算法时就拦住。
func TestParseRejectsAlgNone(t *testing.T) {
	now := time.Now()
	raw, err := token.Sign(testSecret, newClaims(now))
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	parts := strings.Split(raw, ".")
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	forged := noneHeader + "." + parts[1] + "."

	if _, err := token.Parse(testSecret, forged); !errors.Is(err, token.ErrUnsupportedAlg) {
		t.Fatalf("alg=none 应被拒绝，实际: %v", err)
	}
}

func TestParseRejectsMalformed(t *testing.T) {
	cases := map[string]string{
		"空串":   "",
		"段数不足": "a.b",
		"段数过多": "a.b.c.d",
		"非法编码": "!!!.@@@.###",
		"超长令牌": strings.Repeat("a", 5000),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := token.Parse(testSecret, raw); !errors.Is(err, token.ErrMalformed) {
				t.Fatalf("应判为格式不合法，实际: %v", err)
			}
		})
	}
}

func TestSignRejectsWeakSecret(t *testing.T) {
	if _, err := token.Sign("short", newClaims(time.Now())); !errors.Is(err, token.ErrWeakSecret) {
		t.Fatalf("短密钥应被拒绝，实际: %v", err)
	}
}

func TestSignRejectsMissingExp(t *testing.T) {
	claims := newClaims(time.Now())
	claims.ExpiresAt = 0
	if _, err := token.Sign(testSecret, claims); err == nil {
		t.Fatal("没有 exp 的令牌不该签发成功")
	}
}
