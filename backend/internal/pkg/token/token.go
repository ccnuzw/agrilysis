// Package token 用标准库实现 HS256 的 JWT 签发与校验。
//
// 为什么自己写而不引 golang-jwt：只需要「签发 + 校验」两件事，约 100 行；
// 引一个库要多一条供应链与版本约束，而这里的安全点很少、但必须写对：
//   - 算法写死 HS256，校验时比对 header 里的 alg，杜绝 alg=none 与算法混淆攻击；
//   - 签名比对用 hmac.Equal，不用 bytes.Equal，避免时序侧信道；
//   - 令牌长度与段数先校验，畸形输入不进 JSON 解析；
//   - exp 必填，缺失视为非法，不给「永不过期」留后门。
package token

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// algorithm 是唯一支持的签名算法。
	algorithm = "HS256"
	// minSecretLen 是密钥最小长度（32 字节 = 256 位，与 HS256 的块长匹配）。
	minSecretLen = 32
	// maxTokenLen 是令牌长度上限，超长直接拒绝，避免把大字符串喂进解析器。
	maxTokenLen = 4096
	// segments 是 JWT 的段数：header.payload.signature。
	segments = 3
)

var (
	// ErrWeakSecret 表示密钥太短，签名强度不够。
	ErrWeakSecret = errors.New("签名密钥长度不足 32 字节")
	// ErrMalformed 表示令牌结构不合法（段数、编码、JSON 任一环节不对）。
	ErrMalformed = errors.New("令牌格式不合法")
	// ErrUnsupportedAlg 表示令牌声明的算法不是 HS256。
	ErrUnsupportedAlg = errors.New("令牌签名算法不受支持")
	// ErrSignature 表示签名校验失败（被篡改或不是本系统签发的）。
	ErrSignature = errors.New("令牌签名校验失败")
	// ErrExpired 表示令牌已过期。
	ErrExpired = errors.New("令牌已过期")
)

// Claims 是载荷。字段名用短名，token 会出现在请求头里，能省一点是一点。
type Claims struct {
	// UserID 是登录用户 ID。
	UserID uint64 `json:"uid"`
	// Username 是登录名，便于日志定位。
	Username string `json:"sub"`
	// Role 是用户角色；服务端有用户仓储时以库里的最新角色为准。
	Role string `json:"role,omitempty"`
	// Version 是令牌版本，与服务端 users.token_version 比对，用于吊销旧令牌。
	Version int64 `json:"ver,omitempty"`
	// Issuer 是签发者标识。
	Issuer string `json:"iss"`
	// IssuedAt 是签发时间（Unix 秒）。
	IssuedAt int64 `json:"iat"`
	// ExpiresAt 是过期时间（Unix 秒），必填。
	ExpiresAt int64 `json:"exp"`
}

// Sign 用 secret 签发令牌。
//
// claims 的 IssuedAt / ExpiresAt 由调用方给出：过期策略属于业务，
// 本包只负责按它签名，不替你决定有效期。
func Sign(secret string, claims Claims) (string, error) {
	if len(secret) < minSecretLen {
		return "", ErrWeakSecret
	}
	if claims.ExpiresAt == 0 {
		return "", fmt.Errorf("%w: 缺少 exp", ErrMalformed)
	}

	header := encode([]byte(`{"alg":"` + algorithm + `","typ":"JWT"}`))
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("序列化载荷失败: %w", err)
	}
	signingInput := header + "." + encode(payload)
	return signingInput + "." + encode(sign(secret, signingInput)), nil
}

// Parse 校验令牌并返回载荷。过期判断以当前时间为准。
func Parse(secret, raw string) (Claims, error) {
	return ParseAt(secret, raw, time.Now())
}

// ParseAt 是指定「当前时间」的 Parse，供测试构造过期场景。
func ParseAt(secret, raw string, now time.Time) (Claims, error) {
	var claims Claims
	if len(secret) < minSecretLen {
		return claims, ErrWeakSecret
	}
	if raw == "" || len(raw) > maxTokenLen {
		return claims, ErrMalformed
	}

	parts := strings.Split(raw, ".")
	if len(parts) != segments {
		return claims, ErrMalformed
	}

	// 1. 算法必须是我们签的那种，否则可能有 alg=none 之类的把戏
	var head struct {
		Alg string `json:"alg"`
	}
	if err := decodeInto(parts[0], &head); err != nil {
		return claims, err
	}
	if head.Alg != algorithm {
		return claims, ErrUnsupportedAlg
	}

	// 2. 签名比对用 hmac.Equal：普通比较会在第一个不同字节就返回，泄露信息
	expected := sign(secret, parts[0]+"."+parts[1])
	got, err := decode(parts[2])
	if err != nil {
		return claims, ErrMalformed
	}
	if !hmac.Equal(got, expected) {
		return claims, ErrSignature
	}

	// 3. 载荷
	if err := decodeInto(parts[1], &claims); err != nil {
		return claims, err
	}
	if claims.ExpiresAt == 0 {
		return claims, ErrMalformed
	}
	if now.Unix() >= claims.ExpiresAt {
		return claims, ErrExpired
	}
	return claims, nil
}

// sign 返回 HMAC-SHA256 摘要。
func sign(secret, signingInput string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	return mac.Sum(nil)
}

// encode 用 base64url（无填充），JWT 规定的写法。
func encode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

func decode(value string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(value)
}

// decodeInto 解码一段 base64url 并反序列化成 v，失败一律折成 ErrMalformed。
func decodeInto(segment string, v any) error {
	raw, err := decode(segment)
	if err != nil {
		return ErrMalformed
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return ErrMalformed
	}
	return nil
}
