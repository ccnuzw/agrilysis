// Package service_test 覆盖管理端用户管理：列表、角色、状态与重置密码。
package service_test

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// fakeAdminRepo 用内存表实现管理端仓储。
type fakeAdminRepo struct {
	users          map[uint64]*model.User
	superAdmins    int64
	listPage       int
	listSize       int
	incrementedIDs []uint64
}

func newFakeAdminRepo() *fakeAdminRepo {
	return &fakeAdminRepo{users: map[uint64]*model.User{
		1: {BaseModel: model.BaseModel{ID: 1}, Username: "root", Role: model.RoleSuperAdmin, Status: model.UserStatusActive, TokenVersion: 1},
		2: {BaseModel: model.BaseModel{ID: 2}, Username: "admin", Role: model.RoleAdmin, Status: model.UserStatusActive, TokenVersion: 1},
		3: {BaseModel: model.BaseModel{ID: 3}, Username: "user", Role: model.RoleUser, Status: model.UserStatusActive, TokenVersion: 1},
	}, superAdmins: 1}
}

func (f *fakeAdminRepo) GetByID(_ context.Context, id uint64) (*model.User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return u, nil
}

func (f *fakeAdminRepo) List(_ context.Context, filter model.UserListFilter) ([]model.User, int64, error) {
	f.listPage = filter.Page
	f.listSize = filter.Size
	items := make([]model.User, 0, len(f.users))
	for _, u := range f.users {
		items = append(items, *u)
	}
	return items, int64(len(items)), nil
}

func (f *fakeAdminRepo) SetRole(_ context.Context, id uint64, role string) error {
	f.users[id].Role = role
	return nil
}

func (f *fakeAdminRepo) SetStatus(_ context.Context, id uint64, status int16) error {
	f.users[id].Status = status
	if f.users[id].Role == model.RoleSuperAdmin && status == model.UserStatusDisabled {
		f.superAdmins--
	}
	return nil
}

func (f *fakeAdminRepo) UpdatePassword(_ context.Context, id uint64, hash string, at time.Time) error {
	f.users[id].PasswordHash = hash
	f.users[id].PasswordChangedAt = &at
	f.users[id].TokenVersion++
	return nil
}

func (f *fakeAdminRepo) IncrementTokenVersion(_ context.Context, id uint64) error {
	f.users[id].TokenVersion++
	f.incrementedIDs = append(f.incrementedIDs, id)
	return nil
}

func (f *fakeAdminRepo) CountActiveSuperAdmins(context.Context) (int64, error) {
	return f.superAdmins, nil
}

func TestUserListNormalizesFilter(t *testing.T) {
	repo := newFakeAdminRepo()
	svc := service.NewUserService(repo)
	result, err := svc.List(context.Background(), model.UserListFilter{Page: 0, Size: 1000})
	if err != nil {
		t.Fatalf("列表失败: %v", err)
	}
	if repo.listPage != 1 || repo.listSize != 100 {
		t.Errorf("分页应收敛为 1/100，实际 %d/%d", repo.listPage, repo.listSize)
	}
	if result.Total != 3 {
		t.Errorf("总数应为 3，实际 %d", result.Total)
	}
}

func TestUserListRejectsInvalidRole(t *testing.T) {
	_, err := service.NewUserService(newFakeAdminRepo()).List(context.Background(), model.UserListFilter{Role: "owner"})
	wantCode(t, err, errcode.ErrInvalidRole.Code)
}

func TestSetRoleRequiresSuperAdmin(t *testing.T) {
	_, err := service.NewUserService(newFakeAdminRepo()).SetRole(context.Background(), 2, model.RoleAdmin, 3, model.RoleAdmin)
	wantCode(t, err, errcode.ErrForbidden.Code)
}

func TestSetRoleCannotChangeSelf(t *testing.T) {
	_, err := service.NewUserService(newFakeAdminRepo()).SetRole(context.Background(), 1, model.RoleSuperAdmin, 1, model.RoleAdmin)
	wantCode(t, err, errcode.ErrBadRequest.Code)
}

func TestSetRoleProtectsLastSuperAdmin(t *testing.T) {
	// 只留一个正常超管，另一个超管试图把它降级时必须被拦。
	repo := newFakeAdminRepo()
	repo.users[9] = &model.User{BaseModel: model.BaseModel{ID: 9}, Username: "root2", Role: model.RoleSuperAdmin, Status: model.UserStatusActive}
	_, err := service.NewUserService(repo).SetRole(context.Background(), 9, model.RoleSuperAdmin, 1, model.RoleUser)
	wantCode(t, err, errcode.ErrLastSuperAdmin.Code)
}

func TestSetRoleUpdatesAndRevokes(t *testing.T) {
	repo := newFakeAdminRepo()
	updated, err := service.NewUserService(repo).SetRole(context.Background(), 1, model.RoleSuperAdmin, 3, model.RoleAdmin)
	if err != nil {
		t.Fatalf("改角色失败: %v", err)
	}
	if updated.Role != model.RoleAdmin {
		t.Errorf("角色不对: %s", updated.Role)
	}
	if repo.users[3].TokenVersion != 2 {
		t.Errorf("改角色应吊销旧令牌，版本为 %d", repo.users[3].TokenVersion)
	}
}

func TestSetStatusAdminCannotManageAdmin(t *testing.T) {
	_, err := service.NewUserService(newFakeAdminRepo()).SetStatus(context.Background(), 2, model.RoleAdmin, 1, model.UserStatusDisabled)
	wantCode(t, err, errcode.ErrForbidden.Code)
}

func TestSetStatusDisableRevokes(t *testing.T) {
	repo := newFakeAdminRepo()
	updated, err := service.NewUserService(repo).SetStatus(context.Background(), 2, model.RoleAdmin, 3, model.UserStatusDisabled)
	if err != nil {
		t.Fatalf("停用失败: %v", err)
	}
	if updated.Status != model.UserStatusDisabled {
		t.Errorf("状态不对: %d", updated.Status)
	}
	if repo.users[3].TokenVersion != 2 {
		t.Errorf("停用应吊销旧令牌，版本为 %d", repo.users[3].TokenVersion)
	}
}

func TestResetPasswordRules(t *testing.T) {
	repo := newFakeAdminRepo()
	svc := service.NewUserService(repo)
	if err := svc.ResetPassword(context.Background(), 1, model.RoleSuperAdmin, 3, "short"); err == nil {
		t.Error("弱密码应失败")
	}
	if err := svc.ResetPassword(context.Background(), 2, model.RoleAdmin, 2, "secret123"); err == nil {
		t.Error("不能通过管理端改自己密码")
	}
	if err := svc.ResetPassword(context.Background(), 2, model.RoleAdmin, 1, "secret123"); err == nil {
		t.Error("管理员不能重置超级管理员密码")
	}
	if err := svc.ResetPassword(context.Background(), 1, model.RoleSuperAdmin, 3, "newsecret"); err != nil {
		t.Fatalf("超管重置普通用户密码应成功: %v", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(repo.users[3].PasswordHash), []byte("newsecret")) != nil {
		t.Error("新密码没有落库")
	}
	if repo.users[3].TokenVersion != 2 {
		t.Errorf("重置密码应递增版本，实际 %d", repo.users[3].TokenVersion)
	}
}
