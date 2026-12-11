package middleware_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
)

// requestIDFrom 发一次带伪造 X-Request-ID 的请求，返回上下文与响应头里的 ID。
func requestIDFrom(t *testing.T, forged string) (string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(middleware.RequestID())
	engine.GET("/id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"id": c.GetString(reqctx.RequestID)})
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/id", nil)
	if forged != "" {
		req.Header.Set(middleware.HeaderRequestID, forged)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}
	return body.ID, rec.Header().Get(middleware.HeaderRequestID)
}

func TestRequestIDIgnoresClientHeader(t *testing.T) {
	ctxID, headerID := requestIDFrom(t, "fixed-client-id")
	if ctxID == "fixed-client-id" || headerID == "fixed-client-id" {
		t.Fatalf("客户端 X-Request-ID 不该被采信: ctx=%q header=%q", ctxID, headerID)
	}
	if ctxID == "" || ctxID != headerID {
		t.Fatalf("响应头与上下文应一致: ctx=%q header=%q", ctxID, headerID)
	}
	second, _ := requestIDFrom(t, "fixed-client-id")
	if second == ctxID {
		t.Fatalf("每个请求应生成不同 ID，实际重复 %q", second)
	}
}
