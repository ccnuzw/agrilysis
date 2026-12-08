// Package middleware_test 校验鉴权中间件：无令牌、坏令牌、issuer 不符都要拦，好令牌要放行并注入身份。
package middleware_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
)

const testSecret = "0123456789abcdef0123456789abcdef"

// newRouter 挂上鉴权中间件，并暴露一个只回显上下文的探针接口。
func newRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.Auth(testSecret, "agrilysis"))
	r.GET("/me", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"uid": c.GetUint64(reqctx.UserID), "name": c.GetString(reqctx.Username)})
	})
	return r
}

func sign(t *testing.T, issuer string) string {
	t.Helper()
	now := time.Now()
	raw, err := token.Sign(testSecret, token.Claims{
		UserID:    7,
		Username:  "alice",
		Issuer:    issuer,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	return raw
}

// do 发一次请求，返回状态码与响应体。
func do(t *testing.T, header string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/me", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	w := httptest.NewRecorder()
	newRouter().ServeHTTP(w, req)

	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON: %v（%s）", err, w.Body.String())
	}
	return w.Code, body
}

func TestAuthRejectsMissingToken(t *testing.T) {
	code, body := do(t, "")
	if code != http.StatusUnauthorized {
		t.Fatalf("期望 401，实际 %d", code)
	}
	if body["code"] != float64(10002) {
		t.Errorf("期望业务码 10002，实际 %v", body["code"])
	}
}

func TestAuthRejectsBadToken(t *testing.T) {
	for name, header := range map[string]string{
		"格式不对":      "Bearer not-a-token",
		"没有 Bearer": "abcdef",
		"签名被改":      "Bearer " + sign(t, "agrilysis") + "x",
	} {
		t.Run(name, func(t *testing.T) {
			if code, _ := do(t, header); code != http.StatusUnauthorized {
				t.Fatalf("期望 401，实际 %d", code)
			}
		})
	}
}

// 同一密钥、别的签发者：不认，否则 A 系统的令牌能在 B 系统用。
func TestAuthRejectsWrongIssuer(t *testing.T) {
	if code, _ := do(t, "Bearer "+sign(t, "someone-else")); code != http.StatusUnauthorized {
		t.Fatalf("issuer 不符时期望 401，实际 %d", code)
	}
}

func TestAuthPassesIdentity(t *testing.T) {
	code, body := do(t, "Bearer "+sign(t, "agrilysis"))
	if code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", code)
	}
	// 探针接口故意不走 response.OK：这里要看的就是中间件有没有把身份塞进上下文
	if body["uid"] != float64(7) || body["name"] != "alice" {
		t.Errorf("身份没注进上下文: %v", body)
	}
}
