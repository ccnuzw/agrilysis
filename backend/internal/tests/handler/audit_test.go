package handler_test

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/router"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// fakeAuditStore 是审计路由测试用的内存仓储。
type fakeAuditStore struct {
	items []model.AuditLog
}

func (f *fakeAuditStore) Create(_ context.Context, entry *model.AuditLog) error {
	f.items = append(f.items, *entry)
	return nil
}

func (f *fakeAuditStore) List(_ context.Context, _ model.AuditFilter) ([]model.AuditLog, int64, error) {
	return f.items, int64(len(f.items)), nil
}

func (f *fakeAuditStore) GetByID(_ context.Context, id uint64) (*model.AuditLog, error) {
	for i := range f.items {
		if f.items[i].ID == id {
			return &f.items[i], nil
		}
	}
	return nil, model.ErrNotFound
}

func (f *fakeAuditStore) ListForExport(_ context.Context, _ model.AuditFilter, _ int) ([]model.AuditLog, error) {
	return f.items, nil
}

// auditEngineFor 按真实 router 注册审计接口，用于权限与参数测试。
func auditEngineFor(t *testing.T, role string) *gin.Engine {
	t.Helper()
	opts := service.AuthOptions{Secret: authTestSecret, TTL: time.Hour, Issuer: "agrilysis"}
	return router.New(router.Deps{
		Logger: slog.Default(),
		Config: &config.Config{
			Server: config.Server{Mode: "release"},
			Auth:   config.Auth{Secret: authTestSecret, Issuer: "agrilysis"},
		},
		Auth:  service.NewAuthService(nil, nil, opts),
		Audit: service.NewAuditService(&fakeAuditStore{items: []model.AuditLog{{ID: 1, Action: model.AuditUserRoleChange}}}),
		AuthStore: &stateStore{
			role: role, version: 1, status: model.UserStatusActive,
		},
	})
}

func TestAuditRoutesPermissions(t *testing.T) {
	adminEngine := auditEngineFor(t, model.RoleAdmin)
	adminToken := signAs(t, 1, model.RoleAdmin)

	rec := doJSON(adminEngine, http.MethodGet, "/api/v1/admin/audit-logs", "", bearer(adminToken))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("admin 看全局应 403，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrForbidden.Code)

	rec = doJSON(adminEngine, http.MethodGet, "/api/v1/admin/audit-logs/meta", "", bearer(adminToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin 读 meta 应 200，实际 %d", rec.Code)
	}

	rec = doJSON(adminEngine, http.MethodPost, "/api/v1/admin/audit-logs/export", `{"format":"csv"}`, bearer(adminToken))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("admin 导出应 403，实际 %d", rec.Code)
	}

	superEngine := auditEngineFor(t, model.RoleSuperAdmin)
	superToken := signAs(t, 1, model.RoleSuperAdmin)
	rec = doJSON(superEngine, http.MethodGet, "/api/v1/admin/audit-logs", "", bearer(superToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("超管看全局应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(superEngine, http.MethodGet, "/api/v1/admin/audit-logs/1", "", bearer(superToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("超管看详情应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAuditListRejectsBadTime(t *testing.T) {
	engine := auditEngineFor(t, model.RoleSuperAdmin)
	token := signAs(t, 1, model.RoleSuperAdmin)
	rec := doJSON(engine, http.MethodGet, "/api/v1/admin/audit-logs?from=bad", "", bearer(token))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法时间应 400，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrBadRequest.Code)
}

// bearer 生成 Authorization 头。
func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}
