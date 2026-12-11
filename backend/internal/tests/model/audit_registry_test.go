package model_test

import (
	"testing"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// TestAuditRegistryIsComplete 校验动作注册表本身。
func TestAuditRegistryIsComplete(t *testing.T) {
	actions := model.AuditActions()
	if len(actions) == 0 {
		t.Fatal("动作注册表为空")
	}

	seen := map[string]struct{}{}
	for _, spec := range actions {
		if spec.Action == "" || spec.Module == "" || spec.Label == "" {
			t.Errorf("动作缺少必填字段: %+v", spec)
		}
		if _, ok := seen[spec.Action]; ok {
			t.Errorf("动作重复: %s", spec.Action)
		}
		seen[spec.Action] = struct{}{}

		if _, ok := model.AuditSpec(spec.Action); !ok {
			t.Errorf("AuditSpec 查不到动作: %s", spec.Action)
		}
		if !isValidModule(spec.Module) {
			t.Errorf("未知模块: %s", spec.Module)
		}
		if !isValidSeverity(spec.Severity) {
			t.Errorf("未知严重级: %s", spec.Severity)
		}
		if !isValidTargetType(spec.TargetType) {
			t.Errorf("未知目标类型: %s", spec.TargetType)
		}
	}

	if _, ok := model.AuditSpec("unknown.action"); ok {
		t.Error("未知动作不应命中注册表")
	}
}

// TestAuditRouteMapCoversSensitiveRoutes 校验失败中间件依赖的路由映射。
func TestAuditRouteMapCoversSensitiveRoutes(t *testing.T) {
	cases := []struct {
		method string
		path   string
		action string
	}{
		{"POST", "/api/v1/auth/password", model.AuditUserPasswordChange},
		{"POST", "/api/v1/auth/logout-all", model.AuditAuthLogoutAll},
		{"POST", "/api/v1/admin/users", model.AuditUserCreate},
		{"PATCH", "/api/v1/admin/users/:id/role", model.AuditUserRoleChange},
		{"PATCH", "/api/v1/admin/users/:id/status", model.AuditUserStatusChange},
		{"POST", "/api/v1/admin/users/:id/approve", model.AuditUserApprove},
		{"POST", "/api/v1/admin/users/:id/reject", model.AuditUserReject},
		{"POST", "/api/v1/admin/users/:id/reset-password", model.AuditUserPasswordReset},
		{"POST", "/api/v1/admin/users/:id/logout", model.AuditUserForceLogout},
		{"PUT", "/api/v1/admin/settings/registration", model.AuditRegistrationSetting},
		{"POST", "/api/v1/admin/model-providers", model.AuditProviderCreate},
		{"PUT", "/api/v1/admin/model-providers/order", model.AuditProviderReorder},
		{"PATCH", "/api/v1/admin/model-providers/:id", model.AuditProviderUpdate},
		{"DELETE", "/api/v1/admin/model-providers/:id", model.AuditProviderDelete},
		{"POST", "/api/v1/admin/model-providers/:id/sync", model.AuditProviderSync},
		{"PATCH", "/api/v1/admin/model-providers/:id/models/:modelID", model.AuditProviderModelToggle},
		{"POST", "/api/v1/admin/audit-logs/export", model.AuditAuditExport},
	}

	for _, tc := range cases {
		got, ok := model.AuditActionForRoute(tc.method, tc.path)
		if !ok {
			t.Errorf("路由未映射: %s %s", tc.method, tc.path)
			continue
		}
		if got != tc.action {
			t.Errorf("%s %s 应映射为 %s，实际 %s", tc.method, tc.path, tc.action, got)
		}
	}

	// 只读与明确不审计的路由不应命中。
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/audit-logs"},
		{"GET", "/api/v1/admin/users/:id/audit"},
		{"POST", "/api/v1/admin/model-providers/:id/test"},
		{"POST", "/api/v1/auth/login"},
		{"POST", "/api/v1/auth/register"},
		{"PATCH", "/api/v1/auth/profile"},
	} {
		if _, ok := model.AuditActionForRoute(tc.method, tc.path); ok {
			t.Errorf("不该映射的路由被映射: %s %s", tc.method, tc.path)
		}
	}
}

func isValidModule(value string) bool {
	for _, item := range model.AuditModuleList() {
		if item.Key == value {
			return true
		}
	}
	return false
}

func isValidSeverity(value string) bool {
	return value == model.AuditSeverityInfo || value == model.AuditSeverityWarning || value == model.AuditSeverityCritical
}

func isValidTargetType(value string) bool {
	switch value {
	case model.AuditTargetUser, model.AuditTargetProvider, model.AuditTargetModel,
		model.AuditTargetSetting, model.AuditTargetAudit:
		return true
	default:
		return false
	}
}
