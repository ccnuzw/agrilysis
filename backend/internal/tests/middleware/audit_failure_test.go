package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/response"
)

// recordingAudit 捕获审计写入。
type recordingAudit struct {
	entries []*model.AuditLog
	err     error
}

func (r *recordingAudit) Write(_ context.Context, entry *model.AuditLog) error {
	copied := *entry
	r.entries = append(r.entries, &copied)
	return r.err
}

// auditEngine 模拟鉴权后的管理端路由；withActor 控制上下文是否有身份。
func auditEngine(rec *recordingAudit, withActor bool, path string, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if withActor {
			c.Set(reqctx.UserID, uint64(7))
			c.Set(reqctx.Username, "alice")
			c.Set(reqctx.Role, model.RoleSuperAdmin)
			c.Set(reqctx.RequestID, "req-1")
		}
		c.Next()
	}, middleware.AuditFailure(rec))
	engine.PATCH(path, handler)
	return engine
}

// doAuditRequest 发起一次管理端请求。
func doAuditRequest(t *testing.T, engine *gin.Engine, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPatch, path, nil)
	req.Header.Set("User-Agent", "audit-test")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestAuditFailureSkipsSuccess(t *testing.T) {
	rec := &recordingAudit{}
	engine := auditEngine(rec, true, "/api/v1/admin/users/:id/role", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	if code := doAuditRequest(t, engine, "/api/v1/admin/users/12/role").Code; code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", code)
	}
	if len(rec.entries) != 0 {
		t.Fatalf("成功请求不该写失败审计: %+v", rec.entries)
	}
}

func TestAuditFailureRecordsForbidden(t *testing.T) {
	rec := &recordingAudit{}
	engine := auditEngine(rec, true, "/api/v1/admin/users/:id/role", func(c *gin.Context) {
		response.Fail(c, errcode.ErrForbidden)
	})
	if code := doAuditRequest(t, engine, "/api/v1/admin/users/12/role").Code; code != http.StatusForbidden {
		t.Fatalf("期望 403，实际 %d", code)
	}
	if len(rec.entries) != 1 {
		t.Fatalf("应写 1 条失败审计，实际 %d", len(rec.entries))
	}
	got := rec.entries[0]
	if got.Action != model.AuditUserRoleChange || got.Result != model.AuditResultFailure {
		t.Fatalf("动作/结果不对: %+v", got)
	}
	if got.Module != model.AuditModuleUser || got.Severity != model.AuditSeverityCritical {
		t.Errorf("模块/严重级不对: %+v", got)
	}
	if got.ActorID != 7 || got.ActorName != "alice" || got.ActorRole != model.RoleSuperAdmin {
		t.Errorf("操作者不对: %+v", got)
	}
	if got.TargetType != model.AuditTargetUser || got.TargetID != 12 {
		t.Errorf("目标不对: %+v", got)
	}
	if got.ErrorCode != errcode.ErrForbidden.Code || got.ErrorMsg != errcode.ErrForbidden.Msg {
		t.Errorf("错误码/文案不对: %+v", got)
	}
	if got.RequestID != "req-1" || got.UserAgent != "audit-test" {
		t.Errorf("请求元数据不对: %+v", got)
	}
	if !strings.Contains(got.Detail, "/api/v1/admin/users/12/role") {
		t.Errorf("detail 应记录实际路径: %s", got.Detail)
	}
}

func TestAuditFailureSkipsUnmappedAndAnonymous(t *testing.T) {
	rec := &recordingAudit{}
	unmapped := auditEngine(rec, true, "/api/v1/admin/read", func(c *gin.Context) {
		response.Fail(c, errcode.ErrForbidden)
	})
	doAuditRequest(t, unmapped, "/api/v1/admin/read")
	if len(rec.entries) != 0 {
		t.Fatalf("未映射路由不该写审计: %+v", rec.entries)
	}

	anonymous := auditEngine(rec, false, "/api/v1/admin/users/:id/role", func(c *gin.Context) {
		response.Fail(c, errcode.ErrForbidden)
	})
	doAuditRequest(t, anonymous, "/api/v1/admin/users/12/role")
	if len(rec.entries) != 0 {
		t.Fatalf("没有操作者不该写审计: %+v", rec.entries)
	}
}

func TestAuditFailureWriterErrorDoesNotChangeResponse(t *testing.T) {
	rec := &recordingAudit{err: errors.New("db down")}
	engine := auditEngine(rec, true, "/api/v1/admin/users/:id/role", func(c *gin.Context) {
		response.Fail(c, errcode.ErrForbidden)
	})
	if code := doAuditRequest(t, engine, "/api/v1/admin/users/12/role").Code; code != http.StatusForbidden {
		t.Fatalf("审计写入失败不应改变响应，实际 %d", code)
	}
}
