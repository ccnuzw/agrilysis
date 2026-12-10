// Package handler_test 覆盖账号自助与管理端用户接口的 HTTP 行为。
package handler_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/handler"
	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// stateStore 是鉴权中间件的内存状态。
type stateStore struct {
	role       string
	version    int64
	status     int16
	mustChange bool
}

func (s *stateStore) GetAuthState(context.Context, uint64) (int64, string, int16, bool, error) {
	return s.version, s.role, s.status, s.mustChange, nil
}

// adminUserRepo 同时实现账号自助与管理端仓储。
type adminUserRepo struct {
	users map[uint64]*model.User
}

func newAdminUserRepo(t *testing.T) *adminUserRepo {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("生成哈希失败: %v", err)
	}
	return &adminUserRepo{users: map[uint64]*model.User{
		1: {BaseModel: model.BaseModel{ID: 1}, Username: "root", Role: model.RoleSuperAdmin, Status: model.UserStatusActive, TokenVersion: 1, PasswordHash: string(hash)},
		2: {BaseModel: model.BaseModel{ID: 2}, Username: "user", Role: model.RoleUser, Status: model.UserStatusActive, TokenVersion: 1, PasswordHash: string(hash)},
	}}
}

// handlerAuditRepo 是审计查询的内存实现。
type handlerAuditRepo struct{}

func (handlerAuditRepo) ListByTarget(context.Context, uint64, int, int) ([]model.UserAuditLog, int64, error) {
	return nil, 0, nil
}

// handlerSettings 是注册策略的内存实现。
type handlerSettings struct{ mode string }

func (s *handlerSettings) GetRegistrationMode(context.Context) (string, error) { return s.mode, nil }

func (s *handlerSettings) SetRegistrationMode(_ context.Context, mode string, _ uint64, _ *model.UserAuditLog) error {
	s.mode = mode
	return nil
}

func (r *adminUserRepo) GetByID(_ context.Context, id uint64) (*model.User, error) {
	u, ok := r.users[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return u, nil
}

func (r *adminUserRepo) UpdateProfile(_ context.Context, id uint64, nickname, email string) error {
	r.users[id].Nickname = nickname
	r.users[id].Email = email
	return nil
}

func (r *adminUserRepo) UpdatePassword(_ context.Context, id uint64, hash string, at time.Time, mustChange bool, _ *model.UserAuditLog) error {
	r.users[id].PasswordHash = hash
	r.users[id].PasswordChangedAt = &at
	r.users[id].MustChangePassword = mustChange
	r.users[id].TokenVersion++
	return nil
}

func (r *adminUserRepo) IncrementTokenVersion(_ context.Context, id uint64, _ *model.UserAuditLog) error {
	r.users[id].TokenVersion++
	return nil
}

func (r *adminUserRepo) List(context.Context, model.UserListFilter) ([]model.User, int64, error) {
	items := make([]model.User, 0, len(r.users))
	for _, u := range r.users {
		items = append(items, *u)
	}
	return items, int64(len(items)), nil
}

func (r *adminUserRepo) SetRole(_ context.Context, id uint64, role string, _ *model.UserAuditLog) error {
	r.users[id].Role = role
	r.users[id].TokenVersion++
	return nil
}

func (r *adminUserRepo) SetStatus(_ context.Context, id uint64, status int16, _ *model.UserAuditLog) error {
	r.users[id].Status = status
	if status == model.UserStatusDisabled {
		r.users[id].TokenVersion++
	}
	return nil
}

func (r *adminUserRepo) Stats(context.Context) (model.UserStats, error) {
	stats := model.UserStats{Total: int64(len(r.users))}
	for _, u := range r.users {
		switch u.Status {
		case model.UserStatusActive:
			stats.Active++
		case model.UserStatusDisabled:
			stats.Disabled++
		case model.UserStatusPending:
			stats.Pending++
		}
	}
	return stats, nil
}

func (r *adminUserRepo) Create(_ context.Context, u *model.User, _ *model.UserAuditLog, allowBootstrap bool) error {
	for _, item := range r.users {
		if item.Username == u.Username {
			return model.ErrConflict
		}
		if item.Email != "" && item.Email == u.Email {
			return model.ErrEmailTaken
		}
	}
	u.ID = uint64(len(r.users) + 10)
	if allowBootstrap && len(r.users) == 0 {
		u.Role = model.RoleSuperAdmin
	}
	r.users[u.ID] = u
	return nil
}

func (r *adminUserRepo) CountActiveSuperAdmins(context.Context) (int64, error) {
	var count int64
	for _, u := range r.users {
		if u.Role == model.RoleSuperAdmin && u.Status == model.UserStatusActive {
			count++
		}
	}
	return count, nil
}

// signAs 签发带角色与版本号的令牌。
func signAs(t *testing.T, userID uint64, role string, version int64) string {
	t.Helper()
	raw, err := token.Sign(authTestSecret, token.Claims{
		UserID:    userID,
		Username:  "tester",
		Role:      role,
		Version:   version,
		Issuer:    "agrilysis",
		IssuedAt:  time.Now().Unix(),
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("签发令牌失败: %v", err)
	}
	return raw
}

// newUserEngine 按 router 的真实分组注册账号与管理端接口。
func newUserEngine(t *testing.T, repo *adminUserRepo, store *stateStore) (*gin.Engine, string, string) {
	t.Helper()
	opts := service.AuthOptions{Secret: authTestSecret, TTL: time.Hour, Issuer: "agrilysis"}
	account := handler.NewAccountHandler(service.NewAccountService(repo, opts))
	settings := &handlerSettings{mode: model.RegistrationClosed}
	adminSvc := service.NewUserService(repo, &handlerAuditRepo{}, settings)
	admin := handler.NewUserAdminHandler(adminSvc)

	engine := newEngine(func(e *gin.Engine) {
		v1 := e.Group("/api/v1")
		authed := v1.Group("", middleware.Auth(authTestSecret, "agrilysis", store))
		authed.PATCH("/auth/profile", account.UpdateProfile)
		authed.POST("/auth/password", account.ChangePassword)
		authed.POST("/auth/logout-all", account.LogoutAll)

		adminGroup := authed.Group("/admin", middleware.RequireRole(model.RoleAdmin, model.RoleSuperAdmin))
		adminGroup.GET("/users", admin.List)
		adminGroup.GET("/users/stats", admin.Stats)
		adminGroup.POST("/users", admin.Create)
		adminGroup.GET("/users/:id", admin.Get)
		adminGroup.PATCH("/users/:id/role", admin.UpdateRole)
		adminGroup.PATCH("/users/:id/status", admin.UpdateStatus)
		adminGroup.POST("/users/:id/approve", admin.Approve)
		adminGroup.POST("/users/:id/reject", admin.Reject)
		adminGroup.POST("/users/:id/reset-password", admin.ResetPassword)
		adminGroup.POST("/users/:id/logout", admin.ForceLogout)
		adminGroup.GET("/users/:id/audit", admin.Audit)
		adminGroup.GET("/settings/registration", admin.GetRegistration)
		adminGroup.PUT("/settings/registration", admin.UpdateRegistration)
	})
	return engine, signAs(t, 1, model.RoleSuperAdmin, 1), signAs(t, 2, model.RoleUser, 1)
}

func TestAccountUpdateProfile(t *testing.T) {
	repo := newAdminUserRepo(t)
	engine, superToken, _ := newUserEngine(t, repo, &stateStore{role: model.RoleSuperAdmin, version: 1, status: model.UserStatusActive})

	rec := doJSON(engine, http.MethodPatch, "/api/v1/auth/profile", `{"nickname":"新昵称","email":"root@example.com"}`,
		map[string]string{"Authorization": "Bearer " + superToken})
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if repo.users[1].Nickname != "新昵称" {
		t.Errorf("昵称没落库: %q", repo.users[1].Nickname)
	}
	if repo.users[1].Email != "root@example.com" {
		t.Errorf("邮箱没落库: %q", repo.users[1].Email)
	}
}

func TestAccountChangePasswordWrongOld(t *testing.T) {
	repo := newAdminUserRepo(t)
	engine, token, _ := newUserEngine(t, repo, &stateStore{role: model.RoleSuperAdmin, version: 1, status: model.UserStatusActive})

	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/password",
		`{"old_password":"wrongpass","new_password":"newsecret"}`,
		map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("期望 400，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrOldPasswordWrong.Code)
}

func TestAdminListRequiresRole(t *testing.T) {
	repo := newAdminUserRepo(t)
	engine, _, userToken := newUserEngine(t, repo, &stateStore{role: model.RoleUser, version: 1, status: model.UserStatusActive})

	rec := doJSON(engine, http.MethodGet, "/api/v1/admin/users", "",
		map[string]string{"Authorization": "Bearer " + userToken})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("普通用户应 403，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrForbidden.Code)
}

func TestAdminListAndUpdateRole(t *testing.T) {
	repo := newAdminUserRepo(t)
	engine, superToken, _ := newUserEngine(t, repo, &stateStore{role: model.RoleSuperAdmin, version: 1, status: model.UserStatusActive})

	rec := doJSON(engine, http.MethodGet, "/api/v1/admin/users", "",
		map[string]string{"Authorization": "Bearer " + superToken})
	if rec.Code != http.StatusOK {
		t.Fatalf("超管列表应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(engine, http.MethodPatch, "/api/v1/admin/users/2/role", `{"role":"admin"}`,
		map[string]string{"Authorization": "Bearer " + superToken})
	if rec.Code != http.StatusOK {
		t.Fatalf("改角色应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if repo.users[2].Role != model.RoleAdmin {
		t.Errorf("角色没落库: %s", repo.users[2].Role)
	}
}

func TestAdminResetPassword(t *testing.T) {
	repo := newAdminUserRepo(t)
	engine, superToken, _ := newUserEngine(t, repo, &stateStore{role: model.RoleSuperAdmin, version: 1, status: model.UserStatusActive})

	rec := doJSON(engine, http.MethodPost, "/api/v1/admin/users/2/reset-password", "",
		map[string]string{"Authorization": "Bearer " + superToken})
	if rec.Code != http.StatusOK {
		t.Fatalf("重置密码应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "temporary_password") {
		t.Fatalf("应返回一次性临时密码：%s", rec.Body.String())
	}
	if repo.users[2].TokenVersion != 2 {
		t.Errorf("重置密码应递增版本，实际 %d", repo.users[2].TokenVersion)
	}
	if !repo.users[2].MustChangePassword {
		t.Error("重置后应强制改密")
	}
}

func TestAdminStatsCreateApproveAndSettings(t *testing.T) {
	repo := newAdminUserRepo(t)
	repo.users[3] = &model.User{BaseModel: model.BaseModel{ID: 3}, Username: "pending", Email: "pending@example.com", Role: model.RoleUser, Status: model.UserStatusPending, TokenVersion: 1}
	engine, superToken, _ := newUserEngine(t, repo, &stateStore{role: model.RoleSuperAdmin, version: 1, status: model.UserStatusActive})
	headers := map[string]string{"Authorization": "Bearer " + superToken}

	if rec := doJSON(engine, http.MethodGet, "/api/v1/admin/users/stats", "", headers); rec.Code != http.StatusOK {
		t.Fatalf("统计应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	rec := doJSON(engine, http.MethodPost, "/api/v1/admin/users",
		`{"username":"newbie","nickname":"新人","email":"newbie@example.com","role":"user"}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("建号应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "temporary_password") {
		t.Fatalf("建号应返回临时密码：%s", rec.Body.String())
	}
	if rec := doJSON(engine, http.MethodPost, "/api/v1/admin/users/3/approve", "", headers); rec.Code != http.StatusOK {
		t.Fatalf("审核应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if repo.users[3].Status != model.UserStatusActive {
		t.Errorf("审核后应为正常: %d", repo.users[3].Status)
	}
	if rec := doJSON(engine, http.MethodGet, "/api/v1/admin/settings/registration", "", headers); rec.Code != http.StatusOK {
		t.Fatalf("读取注册策略应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
}
