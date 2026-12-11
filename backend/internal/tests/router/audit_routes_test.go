package router_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/ccnuzw/agrilysis/internal/config"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/router"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// TestAuditRouteCoverage 保证所有需要审计的管理端写路由都有动作映射。
//
// 新增管理端写接口但忘记接审计时，这个测试会先失败，而不是上线后才发现查不到。
func TestAuditRouteCoverage(t *testing.T) {
	engine := router.New(router.Deps{
		Logger: slog.Default(),
		Config: &config.Config{
			Server: config.Server{Mode: "release"},
			Auth:   config.Auth{Secret: "0123456789abcdef0123456789abcdef", Issuer: "agrilysis"},
		},
		Auth:           service.NewAuthService(nil, nil, service.AuthOptions{}),
		Account:        service.NewAccountService(nil, service.AuthOptions{}),
		UserAdmin:      service.NewUserService(nil, nil, nil),
		ModelProviders: service.NewModelProviderService(nil, nil, nil, nil, nil),
		Audit:          service.NewAuditService(nil),
	})

	routes := map[string]struct{}{}
	for _, route := range engine.Routes() {
		routes[route.Method+" "+route.Path] = struct{}{}
	}

	required := []string{
		"POST /api/v1/auth/password",
		"POST /api/v1/auth/logout-all",
		"POST /api/v1/admin/users",
		"PATCH /api/v1/admin/users/:id/role",
		"PATCH /api/v1/admin/users/:id/status",
		"POST /api/v1/admin/users/:id/approve",
		"POST /api/v1/admin/users/:id/reject",
		"POST /api/v1/admin/users/:id/reset-password",
		"POST /api/v1/admin/users/:id/logout",
		"PUT /api/v1/admin/settings/registration",
		"POST /api/v1/admin/model-providers",
		"PUT /api/v1/admin/model-providers/order",
		"PATCH /api/v1/admin/model-providers/:id",
		"DELETE /api/v1/admin/model-providers/:id",
		"POST /api/v1/admin/model-providers/:id/sync",
		"PATCH /api/v1/admin/model-providers/:id/models/:modelID",
		"POST /api/v1/admin/audit-logs/export",
	}
	for _, key := range required {
		if _, ok := routes[key]; !ok {
			t.Errorf("路由未注册: %s", key)
		}
		parts := strings.SplitN(key, " ", 2)
		if _, ok := model.AuditActionForRoute(parts[0], parts[1]); !ok {
			t.Errorf("受审计路由缺少动作映射: %s", key)
		}
	}

	exempt := map[string]struct{}{
		"POST /api/v1/admin/model-providers/:id/test": {},
	}
	for key := range routes {
		parts := strings.SplitN(key, " ", 2)
		if len(parts) != 2 || parts[0] == "GET" || parts[0] == "HEAD" || parts[0] == "OPTIONS" {
			continue
		}
		if !strings.HasPrefix(parts[1], "/api/v1/admin/") {
			continue
		}
		if _, ok := exempt[key]; ok {
			continue
		}
		if _, ok := model.AuditActionForRoute(parts[0], parts[1]); !ok {
			t.Errorf("管理端写路由未接审计: %s", key)
		}
	}

	// 只读接口不应误入审计映射。
	for _, key := range []string{
		"GET /api/v1/admin/audit-logs",
		"GET /api/v1/admin/users",
		"GET /api/v1/admin/model-providers",
	} {
		parts := strings.SplitN(key, " ", 2)
		if _, ok := model.AuditActionForRoute(parts[0], parts[1]); ok {
			t.Errorf("只读路由不该映射审计动作: %s", key)
		}
	}
}
