// Package service_test 覆盖管理端用户管理：列表、审核、角色、状态、建号与重置密码。
package service_test

import (
	"context"
	"encoding/json"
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
	nextID         uint64
	listPage       int
	listSize       int
	incrementedIDs []uint64
	audits         []*model.UserAuditLog
}

func newFakeAdminRepo() *fakeAdminRepo {
	return &fakeAdminRepo{users: map[uint64]*model.User{
		1: {BaseModel: model.BaseModel{ID: 1}, Username: "root", Email: "root@example.com", Role: model.RoleSuperAdmin, Status: model.UserStatusActive, TokenVersion: 1},
		2: {BaseModel: model.BaseModel{ID: 2}, Username: "admin", Email: "admin@example.com", Role: model.RoleAdmin, Status: model.UserStatusActive, TokenVersion: 1},
		3: {BaseModel: model.BaseModel{ID: 3}, Username: "user", Email: "user@example.com", Role: model.RoleUser, Status: model.UserStatusActive, TokenVersion: 1},
	}, superAdmins: 1, nextID: 9}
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

func (f *fakeAdminRepo) Stats(context.Context) (model.UserStats, error) {
	stats := model.UserStats{Total: int64(len(f.users))}
	for _, u := range f.users {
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

func (f *fakeAdminRepo) Create(_ context.Context, u *model.User, audit *model.UserAuditLog, allowBootstrap bool) error {
	for _, item := range f.users {
		if item.Username == u.Username {
			return model.ErrConflict
		}
		if item.Email != "" && item.Email == u.Email {
			return model.ErrEmailTaken
		}
	}
	f.nextID++
	u.ID = f.nextID
	if allowBootstrap && len(f.users) == 0 {
		u.Role = model.RoleSuperAdmin
	}
	f.users[u.ID] = u
	f.record(audit, u)
	return nil
}

func (f *fakeAdminRepo) SetRole(_ context.Context, id uint64, role string, audit *model.UserAuditLog) error {
	u, ok := f.users[id]
	if !ok {
		return model.ErrNotFound
	}
	u.Role = role
	u.TokenVersion++
	f.record(audit, u)
	return nil
}

func (f *fakeAdminRepo) SetStatus(_ context.Context, id uint64, status int16, audit *model.UserAuditLog) error {
	u, ok := f.users[id]
	if !ok {
		return model.ErrNotFound
	}
	u.Status = status
	if u.Role == model.RoleSuperAdmin && status == model.UserStatusDisabled {
		f.superAdmins--
	}
	if status == model.UserStatusDisabled {
		u.TokenVersion++
	}
	f.record(audit, u)
	return nil
}

func (f *fakeAdminRepo) UpdatePassword(_ context.Context, id uint64, hash string, at time.Time, mustChange bool, audit *model.UserAuditLog) error {
	u, ok := f.users[id]
	if !ok {
		return model.ErrNotFound
	}
	u.PasswordHash = hash
	u.PasswordChangedAt = &at
	u.MustChangePassword = mustChange
	u.TokenVersion++
	f.record(audit, u)
	return nil
}

func (f *fakeAdminRepo) IncrementTokenVersion(_ context.Context, id uint64, audit *model.UserAuditLog) error {
	u, ok := f.users[id]
	if !ok {
		return model.ErrNotFound
	}
	u.TokenVersion++
	f.incrementedIDs = append(f.incrementedIDs, id)
	f.record(audit, u)
	return nil
}

func (f *fakeAdminRepo) CountActiveSuperAdmins(context.Context) (int64, error) {
	return f.superAdmins, nil
}

func (f *fakeAdminRepo) record(audit *model.UserAuditLog, target *model.User) {
	if audit == nil {
		return
	}
	audit.TargetUserID = target.ID
	audit.TargetUsername = target.Username
	f.audits = append(f.audits, audit)
}

// fakeAuditRepo 是审计查询的内存实现。
type fakeAuditRepo struct {
	items []model.UserAuditLog
}

func (f *fakeAuditRepo) ListByTarget(_ context.Context, userID uint64, page, size int) ([]model.UserAuditLog, int64, error) {
	items := make([]model.UserAuditLog, 0, len(f.items))
	for _, item := range f.items {
		if item.TargetUserID == userID {
			items = append(items, item)
		}
	}
	total := int64(len(items))
	start := (page - 1) * size
	if start >= len(items) {
		return nil, total, nil
	}
	end := start + size
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, nil
}

// fakeSettingsRepo 是注册策略的内存实现。
type fakeSettingsRepo struct {
	mode      string
	updates   []string
	lastAudit *model.UserAuditLog
}

func (f *fakeSettingsRepo) GetRegistrationMode(context.Context) (string, error) {
	if f.mode == "" {
		return model.RegistrationClosed, nil
	}
	return f.mode, nil
}

func (f *fakeSettingsRepo) SetRegistrationMode(_ context.Context, mode string, _ uint64, audit *model.UserAuditLog) error {
	f.mode = mode
	f.updates = append(f.updates, mode)
	f.lastAudit = audit
	return nil
}

func newUserSvc(repo *fakeAdminRepo) (*fakeSettingsRepo, *service.UserService) {
	settings := &fakeSettingsRepo{mode: model.RegistrationClosed}
	return settings, service.NewUserService(repo, &fakeAuditRepo{}, settings)
}

func superActor() service.Actor {
	return service.Actor{ID: 1, Name: "root", Role: model.RoleSuperAdmin, IP: "127.0.0.1"}
}

func adminActor() service.Actor {
	return service.Actor{ID: 2, Name: "admin", Role: model.RoleAdmin, IP: "127.0.0.1"}
}

func TestUserListNormalizesFilter(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)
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
	_, svc := newUserSvc(newFakeAdminRepo())
	_, err := svc.List(context.Background(), model.UserListFilter{Role: "owner"})
	wantCode(t, err, errcode.ErrInvalidRole.Code)
}

func TestUserStats(t *testing.T) {
	repo := newFakeAdminRepo()
	repo.users[4] = &model.User{BaseModel: model.BaseModel{ID: 4}, Username: "pending", Role: model.RoleUser, Status: model.UserStatusPending}
	_, svc := newUserSvc(repo)
	stats, err := svc.Stats(context.Background())
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if stats.Total != 4 || stats.Active != 3 || stats.Pending != 1 {
		t.Fatalf("统计不对: %+v", stats)
	}
}

func TestCreateUserRules(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)

	if _, _, err := svc.Create(context.Background(), adminActor(), model.AdminCreateUserReq{
		Username: "newadmin", Email: "newadmin@example.com", Role: model.RoleAdmin,
	}); err == nil {
		t.Error("管理员不能创建管理员")
	}
	if _, _, err := svc.Create(context.Background(), superActor(), model.AdminCreateUserReq{
		Username: "super", Email: "super@example.com", Role: model.RoleSuperAdmin,
	}); err == nil {
		t.Error("不能直接创建超级管理员")
	}
	if _, _, err := svc.Create(context.Background(), superActor(), model.AdminCreateUserReq{
		Username: "new", Email: "root@example.com", Role: model.RoleUser,
	}); err == nil {
		t.Error("重复邮箱应失败")
	}

	user, temp, err := svc.Create(context.Background(), superActor(), model.AdminCreateUserReq{
		Username: "new", Nickname: "新人", Email: "new@example.com", Role: model.RoleUser,
	})
	if err != nil {
		t.Fatalf("建号失败: %v", err)
	}
	if temp == "" || len(temp) < 8 {
		t.Fatalf("应返回临时密码: %q", temp)
	}
	if !user.MustChangePassword {
		t.Error("新账号必须强制改密")
	}
	if user.Status != model.UserStatusActive {
		t.Errorf("新账号应为正常状态: %d", user.Status)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != model.AuditUserCreate {
		t.Fatalf("应写入建号审计: %+v", repo.audits)
	}
}

func TestApproveAndRejectPending(t *testing.T) {
	repo := newFakeAdminRepo()
	repo.users[4] = &model.User{BaseModel: model.BaseModel{ID: 4}, Username: "p1", Email: "p1@example.com", Role: model.RoleUser, Status: model.UserStatusPending}
	repo.users[5] = &model.User{BaseModel: model.BaseModel{ID: 5}, Username: "p2", Email: "p2@example.com", Role: model.RoleUser, Status: model.UserStatusPending}
	_, svc := newUserSvc(repo)

	approved, err := svc.Approve(context.Background(), adminActor(), 4)
	if err != nil {
		t.Fatalf("审核通过失败: %v", err)
	}
	if approved.Status != model.UserStatusActive {
		t.Errorf("审核后应为正常: %d", approved.Status)
	}
	rejected, err := svc.Reject(context.Background(), adminActor(), 5)
	if err != nil {
		t.Fatalf("审核拒绝失败: %v", err)
	}
	if rejected.Status != model.UserStatusDisabled {
		t.Errorf("拒绝后应停用: %d", rejected.Status)
	}
	if _, err := svc.Approve(context.Background(), adminActor(), 3); err == nil {
		t.Error("非待审核账号应被拒绝")
	}
}

func TestSetRoleRules(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)

	if _, err := svc.SetRole(context.Background(), adminActor(), 3, model.RoleAdmin); err == nil {
		t.Error("管理员不能改角色")
	}
	if _, err := svc.SetRole(context.Background(), superActor(), 1, model.RoleAdmin); err == nil {
		t.Error("不能改自己的角色")
	}
	repo.users[9] = &model.User{BaseModel: model.BaseModel{ID: 9}, Username: "root2", Role: model.RoleSuperAdmin, Status: model.UserStatusActive}
	if _, err := svc.SetRole(context.Background(), service.Actor{ID: 9, Role: model.RoleSuperAdmin}, 1, model.RoleUser); err == nil {
		t.Error("不能降级最后一个超级管理员")
	}
	updated, err := svc.SetRole(context.Background(), superActor(), 3, model.RoleAdmin)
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

func TestSetStatusRules(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)

	if _, err := svc.SetStatus(context.Background(), adminActor(), 1, model.UserStatusDisabled); err == nil {
		t.Error("管理员不能停用超级管理员")
	}
	if _, err := svc.SetStatus(context.Background(), adminActor(), 2, model.UserStatusDisabled); err == nil {
		t.Error("不能停用自己")
	}
	updated, err := svc.SetStatus(context.Background(), adminActor(), 3, model.UserStatusDisabled)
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
	_, svc := newUserSvc(repo)

	if _, err := svc.ResetPassword(context.Background(), adminActor(), 2); err == nil {
		t.Error("不能通过管理端改自己密码")
	}
	if _, err := svc.ResetPassword(context.Background(), adminActor(), 1); err == nil {
		t.Error("管理员不能重置超级管理员密码")
	}
	temp, err := svc.ResetPassword(context.Background(), superActor(), 3)
	if err != nil {
		t.Fatalf("超管重置普通用户密码应成功: %v", err)
	}
	if temp == "" {
		t.Fatal("应返回临时密码")
	}
	if bcrypt.CompareHashAndPassword([]byte(repo.users[3].PasswordHash), []byte(temp)) != nil {
		t.Error("临时密码没有落库")
	}
	if !repo.users[3].MustChangePassword {
		t.Error("重置后必须强制改密")
	}
	if repo.users[3].TokenVersion != 2 {
		t.Errorf("重置密码应递增版本，实际 %d", repo.users[3].TokenVersion)
	}
}

func TestForceLogout(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)
	if err := svc.ForceLogout(context.Background(), adminActor(), 3); err != nil {
		t.Fatalf("强制下线失败: %v", err)
	}
	if repo.users[3].TokenVersion != 2 {
		t.Errorf("强制下线应递增版本，实际 %d", repo.users[3].TokenVersion)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != model.AuditUserForceLogout {
		t.Fatalf("应写入强制下线审计: %+v", repo.audits)
	}
}

func TestRegistrationSettingRequiresSuperAdmin(t *testing.T) {
	repo := newFakeAdminRepo()
	settings, svc := newUserSvc(repo)
	if err := svc.SetRegistrationMode(context.Background(), adminActor(), model.RegistrationReview); err == nil {
		t.Error("管理员不能改注册策略")
	}
	if err := svc.SetRegistrationMode(context.Background(), superActor(), "invalid"); err == nil {
		t.Error("非法策略应失败")
	}
	if err := svc.SetRegistrationMode(context.Background(), superActor(), model.RegistrationReview); err != nil {
		t.Fatalf("超管改策略失败: %v", err)
	}
	if settings.mode != model.RegistrationReview {
		t.Errorf("策略未更新: %s", settings.mode)
	}
}

// decodeAuditJSON 把审计 before/after 解析成 map，解析失败直接结束用例。
func decodeAuditJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("审计 JSON 解析失败: %q (%v)", raw, err)
	}
	return value
}

// TestUserAuditRoleChangeBeforeAfter 覆盖设计 6.4：改角色写角色前后值。
func TestUserAuditRoleChangeBeforeAfter(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)
	if _, err := svc.SetRole(context.Background(), superActor(), 3, model.RoleAdmin); err != nil {
		t.Fatalf("改角色失败: %v", err)
	}
	got := repo.audits[0]
	before := decodeAuditJSON(t, got.Before)
	after := decodeAuditJSON(t, got.After)
	if before["role"] != model.RoleUser || after["role"] != model.RoleAdmin {
		t.Errorf("角色前后值不对: before=%v after=%v", before, after)
	}
}

// TestUserAuditStatusChangeBeforeAfter 覆盖设计 6.4：改状态写状态前后值。
func TestUserAuditStatusChangeBeforeAfter(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)
	if _, err := svc.SetStatus(context.Background(), adminActor(), 3, model.UserStatusDisabled); err != nil {
		t.Fatalf("改状态失败: %v", err)
	}
	got := repo.audits[0]
	before := decodeAuditJSON(t, got.Before)
	after := decodeAuditJSON(t, got.After)
	if before["status"] != float64(model.UserStatusActive) || after["status"] != float64(model.UserStatusDisabled) {
		t.Errorf("状态前后值不对: before=%v after=%v", before, after)
	}
}

// TestUserAuditCreateAfter 覆盖设计 6.4：管理员建号写 after 快照。
func TestUserAuditCreateAfter(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)
	if _, _, err := svc.Create(context.Background(), superActor(), model.AdminCreateUserReq{
		Username: "created", Email: "created@example.com", Nickname: "新用户", Role: model.RoleAdmin,
	}); err != nil {
		t.Fatalf("建号失败: %v", err)
	}
	got := repo.audits[0]
	after := decodeAuditJSON(t, got.After)
	if after["username"] != "created" || after["role"] != model.RoleAdmin || after["email"] != "created@example.com" {
		t.Errorf("建号 after 字段不对: %v", after)
	}
	if got.Before != "null" {
		t.Errorf("建号 before 应为 null，实际 %q", got.Before)
	}
}

// TestUserAuditApproveBeforeAfter 覆盖设计 6.4：审核通过写状态前后值。
func TestUserAuditApproveBeforeAfter(t *testing.T) {
	repo := newFakeAdminRepo()
	repo.users[4] = &model.User{BaseModel: model.BaseModel{ID: 4}, Username: "pending", Role: model.RoleUser, Status: model.UserStatusPending}
	_, svc := newUserSvc(repo)
	if _, err := svc.Approve(context.Background(), adminActor(), 4); err != nil {
		t.Fatalf("审核失败: %v", err)
	}
	got := repo.audits[0]
	before := decodeAuditJSON(t, got.Before)
	after := decodeAuditJSON(t, got.After)
	if before["status"] != float64(model.UserStatusPending) || after["status"] != float64(model.UserStatusActive) {
		t.Errorf("审核前后值不对: before=%v after=%v", before, after)
	}
}

// TestUserAuditRegistrationSettingBeforeAfter 覆盖设计 6.4：注册策略写模式前后值。
func TestUserAuditRegistrationSettingBeforeAfter(t *testing.T) {
	repo := newFakeAdminRepo()
	settings, svc := newUserSvc(repo)
	if err := svc.SetRegistrationMode(context.Background(), superActor(), model.RegistrationOpen); err != nil {
		t.Fatalf("改注册策略失败: %v", err)
	}
	if settings.lastAudit == nil {
		t.Fatal("没有写审计")
	}
	before := decodeAuditJSON(t, settings.lastAudit.Before)
	after := decodeAuditJSON(t, settings.lastAudit.After)
	if before["mode"] != model.RegistrationClosed || after["mode"] != model.RegistrationOpen {
		t.Errorf("注册策略前后值不对: before=%v after=%v", before, after)
	}
}

// TestUserAuditFillsRegistryFields 覆盖 Phase 1 的兼容填充：新字段必须写全。
func TestUserAuditFillsRegistryFields(t *testing.T) {
	repo := newFakeAdminRepo()
	_, svc := newUserSvc(repo)
	actor := superActor()
	actor.RequestID = "role-1"
	actor.UserAgent = "ua-role"
	if _, err := svc.SetRole(context.Background(), actor, 3, model.RoleAdmin); err != nil {
		t.Fatalf("改角色失败: %v", err)
	}
	if len(repo.audits) != 1 {
		t.Fatalf("应写入 1 条审计，实际 %d", len(repo.audits))
	}
	got := repo.audits[0]
	if got.Module != model.AuditModuleUser || got.Severity != model.AuditSeverityCritical {
		t.Errorf("模块/严重级不对: %+v", got)
	}
	if got.TargetType != model.AuditTargetUser || got.TargetID != 3 || got.TargetName != "user" {
		t.Errorf("目标字段不对: %+v", got)
	}
	if got.Result != model.AuditResultSuccess {
		t.Errorf("结果应为 success，实际 %q", got.Result)
	}
	if got.RequestID != "role-1" || got.UserAgent != "ua-role" {
		t.Errorf("请求元数据不对: %+v", got)
	}
}
