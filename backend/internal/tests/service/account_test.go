// Package service_test 覆盖账号自助管理：资料、改密码与退出所有设备。
package service_test

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// fakeAccountRepo 用内存用户表实现账号仓储。
type fakeAccountRepo struct {
	users       map[uint64]*model.User
	incremented uint64
	audits      []*model.UserAuditLog
}

func (f *fakeAccountRepo) GetByID(_ context.Context, id uint64) (*model.User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return u, nil
}

func (f *fakeAccountRepo) UpdateProfile(_ context.Context, id uint64, nickname, email string) error {
	u, ok := f.users[id]
	if !ok {
		return model.ErrNotFound
	}
	u.Nickname = nickname
	u.Email = email
	return nil
}

func (f *fakeAccountRepo) UpdatePassword(_ context.Context, id uint64, hash string, at time.Time, mustChange bool, audit *model.UserAuditLog) error {
	u, ok := f.users[id]
	if !ok {
		return model.ErrNotFound
	}
	u.PasswordHash = hash
	u.PasswordChangedAt = &at
	u.MustChangePassword = mustChange
	u.TokenVersion++
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

func (f *fakeAccountRepo) IncrementTokenVersion(_ context.Context, id uint64, audit *model.UserAuditLog) error {
	u, ok := f.users[id]
	if !ok {
		return model.ErrNotFound
	}
	u.TokenVersion++
	f.incremented = id
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

func newAccountFixture(t *testing.T) (*fakeAccountRepo, *service.AccountService) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("生成哈希失败: %v", err)
	}
	repo := &fakeAccountRepo{users: map[uint64]*model.User{
		1: {
			BaseModel:    model.BaseModel{ID: 1},
			Username:     "alice",
			Nickname:     "小爱",
			PasswordHash: string(hash),
			Status:       model.UserStatusActive,
			Role:         model.RoleUser,
			TokenVersion: 1,
		},
	}}
	svc := service.NewAccountService(repo, service.AuthOptions{
		Secret: testSecret,
		TTL:    time.Hour,
		Issuer: "agrilysis",
	})
	return repo, svc
}

func TestUpdateProfileTrimsAndRejectsLong(t *testing.T) {
	repo, svc := newAccountFixture(t)
	updated, err := svc.UpdateProfile(context.Background(), 1, "  新昵称  ", "alice@example.com")
	if err != nil {
		t.Fatalf("改昵称失败: %v", err)
	}
	if updated.Nickname != "新昵称" {
		t.Errorf("昵称应去掉空白，实际 %q", updated.Nickname)
	}
	if repo.users[1].Nickname != "新昵称" {
		t.Error("昵称没有落库")
	}

	if _, err := svc.UpdateProfile(context.Background(), 1, strings32(), "alice@example.com"); err == nil {
		t.Error("超长昵称应失败")
	}
}

// strings32 返回 33 个字符的昵称。
func strings32() string {
	runes := make([]rune, 33)
	for i := range runes {
		runes[i] = 'a'
	}
	return string(runes)
}

func TestChangePasswordWrongOld(t *testing.T) {
	_, svc := newAccountFixture(t)
	_, err := svc.ChangePassword(context.Background(), 1, "wrongpass", "newsecret")
	wantCode(t, err, errcode.ErrOldPasswordWrong.Code)
}

func TestChangePasswordSameRejected(t *testing.T) {
	_, svc := newAccountFixture(t)
	_, err := svc.ChangePassword(context.Background(), 1, "secret123", "secret123")
	wantCode(t, err, errcode.ErrWeakPassword.Code)
}

func TestChangePasswordRotatesVersionAndIssuesToken(t *testing.T) {
	repo, svc := newAccountFixture(t)
	result, err := svc.ChangePassword(context.Background(), 1, "secret123", "newsecret")
	if err != nil {
		t.Fatalf("改密码失败: %v", err)
	}
	if repo.users[1].TokenVersion != 2 {
		t.Errorf("令牌版本应递增到 2，实际 %d", repo.users[1].TokenVersion)
	}
	claims, err := token.Parse(testSecret, result.Token)
	if err != nil {
		t.Fatalf("新令牌不可用: %v", err)
	}
	if claims.Version != 2 {
		t.Errorf("新令牌版本应为 2，实际 %d", claims.Version)
	}
	if bcrypt.CompareHashAndPassword([]byte(repo.users[1].PasswordHash), []byte("newsecret")) != nil {
		t.Error("新密码哈希不对")
	}
}

func TestLogoutAllIncrements(t *testing.T) {
	repo, svc := newAccountFixture(t)
	if err := svc.LogoutAll(context.Background(), 1); err != nil {
		t.Fatalf("退出所有设备失败: %v", err)
	}
	if repo.incremented != 1 || repo.users[1].TokenVersion != 2 {
		t.Errorf("应递增令牌版本: id=%d version=%d", repo.incremented, repo.users[1].TokenVersion)
	}
}

func TestChangePasswordWritesAuditMetadata(t *testing.T) {
	repo, svc := newAccountFixture(t)
	actor := service.Actor{ID: 1, Name: "alice", Role: model.RoleUser, IP: "10.0.0.3", RequestID: "pwd-1", UserAgent: "ua-3"}
	if _, err := svc.ChangePassword(context.Background(), 1, "secret123", "newsecret", actor); err != nil {
		t.Fatalf("改密码失败: %v", err)
	}
	if len(repo.audits) != 1 {
		t.Fatalf("应写 1 条改密审计，实际 %d", len(repo.audits))
	}
	got := repo.audits[0]
	if got.Action != model.AuditUserPasswordChange || got.Result != model.AuditResultSuccess {
		t.Fatalf("改密审计动作/结果不对: %+v", got)
	}
	if got.TargetType != model.AuditTargetUser || got.TargetID != 1 || got.TargetName != "alice" {
		t.Errorf("改密审计目标不对: %+v", got)
	}
	if got.IP != actor.IP || got.RequestID != actor.RequestID || got.UserAgent != actor.UserAgent {
		t.Errorf("改密审计请求元数据不对: %+v", got)
	}
}

func TestLogoutAllWritesAudit(t *testing.T) {
	repo, svc := newAccountFixture(t)
	actor := service.Actor{ID: 1, Name: "alice", Role: model.RoleUser, IP: "10.0.0.4", RequestID: "logout-1", UserAgent: "ua-4"}
	if err := svc.LogoutAll(context.Background(), 1, actor); err != nil {
		t.Fatalf("退出所有设备失败: %v", err)
	}
	if len(repo.audits) != 1 {
		t.Fatalf("应写 1 条退出审计，实际 %d", len(repo.audits))
	}
	got := repo.audits[0]
	if got.Action != model.AuditAuthLogoutAll || got.Result != model.AuditResultSuccess {
		t.Fatalf("退出审计动作/结果不对: %+v", got)
	}
	if got.TargetID != 1 || got.TargetName != "alice" {
		t.Errorf("退出审计目标不对: %+v", got)
	}
	if got.RequestID != "logout-1" || got.UserAgent != "ua-4" {
		t.Errorf("退出审计请求元数据不对: %+v", got)
	}
}
