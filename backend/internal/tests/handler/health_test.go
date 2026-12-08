// Package handler_test 是 handler 层的外部测试包（T2）：只通过 HTTP 接口观察行为。
//
// 探针接口没有入参，T1 里的「参数校验失败」分支不适用；这里覆盖成功与依赖失败两条路径。
package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/handler"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/version"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// stubPinger 是可控的探活器：err 为 nil 表示组件可用。
type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error { return s.err }

// newEngine 返回只挂测试路由的 gin 引擎，不引入路由级中间件。
func newEngine(register func(*gin.Engine)) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	register(engine)
	return engine
}

// discardLogger 让 handler 的失败日志不污染测试输出。
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// serve 发一次 GET 请求并返回响应记录。
func serve(engine *gin.Engine, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	engine.ServeHTTP(rec, req)
	return rec
}

func TestHealthGetOK(t *testing.T) {
	engine := newEngine(func(e *gin.Engine) {
		e.GET("/health", handler.NewHealthHandler().Get)
	})

	rec := serve(engine, "/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}

	var body struct {
		Code int
		Msg  string
		Data handler.HealthResponse
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Code != 0 {
		t.Errorf("成功响应 code 应为 0，实际 %d", body.Code)
	}
	if body.Data.Status != "ok" {
		t.Errorf("status 应为 ok，实际 %q", body.Data.Status)
	}
	if body.Data.Version != version.Version {
		t.Errorf("version 应为 %q，实际 %q", version.Version, body.Data.Version)
	}
}

func TestReadinessGetOK(t *testing.T) {
	svc := service.NewReadinessService(
		service.Dependency{Name: "db", Pinger: stubPinger{}},
		service.Dependency{Name: "cache", Pinger: stubPinger{}},
	)
	engine := newEngine(func(e *gin.Engine) {
		e.GET("/ready", handler.NewReadinessHandler(svc, discardLogger()).Get)
	})

	rec := serve(engine, "/ready")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}

	var body struct {
		Code int
		Data service.Report
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Code != 0 {
		t.Errorf("成功响应 code 应为 0，实际 %d", body.Code)
	}
	if !body.Data.OK() {
		t.Errorf("依赖全部可用时应为 ok，实际 %s", body.Data.Status)
	}
	if len(body.Data.Components) != 2 {
		t.Errorf("期望 2 路结果，实际 %d", len(body.Data.Components))
	}
}

// 依赖失败必须返回 503 + 10008，且 msg 只点名依赖，不把内部报错透给前端（E2）。
func TestReadinessGetDegraded(t *testing.T) {
	const internal = "dial tcp 127.0.0.1:15432: connect: connection refused"
	svc := service.NewReadinessService(
		service.Dependency{Name: "db", Pinger: stubPinger{err: errors.New(internal)}},
	)
	engine := newEngine(func(e *gin.Engine) {
		e.GET("/ready", handler.NewReadinessHandler(svc, discardLogger()).Get)
	})

	rec := serve(engine, "/ready")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("期望 503，实际 %d", rec.Code)
	}

	var body struct {
		Code int
		Msg  string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Code != errcode.ErrDependencyUnavailable.Code {
		t.Errorf("期望业务码 %d，实际 %d", errcode.ErrDependencyUnavailable.Code, body.Code)
	}
	if body.Msg != "依赖不可用：db" {
		t.Errorf("msg 应只点名依赖，实际 %q", body.Msg)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Errorf("内部错误不应出现在响应里：%s", rec.Body.String())
	}
}
