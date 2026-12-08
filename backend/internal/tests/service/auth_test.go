// Package service_test 覆盖认证服务的业务分支：注册、登录、当前用户。
package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
	"github.com/ccnuzw/agrilysis/internal/service"
)

const testSecret = "0123456789abcdef0123456789abcdef"

// fakeUserRepo 用内存表代替数据库：service 只依赖它声明的接口，不知道背后是 GORM 还是 map。
type fakeUserRepo struct {
	users     map[string]*model.User
	nextID    uint64
	createErr error
	touchedID uint64
}

func newFakeRepo() *fakeUserRepo {
	return &fakeUserRepo{users: map[string]*model.User{}}
}

func (f *fakeUserRepo) Create(_ context.Context, u *model.User) error {
	if f.createErr != nil {
		return f.createErr
	}
	if _, ok := f.users[u.Username]; ok {
		return model.ErrConflict
	}
	f.nextID++
	u.ID = f.nextID
	f.users[u.Username] = u
	return nil
}

func (f *fakeUserRepo) GetByUsername(_ context.Context, username string) (*model.User, error) {
	u, ok := f.users[username]
	if !ok {
		return nil, model.ErrNotFound
	}
	return u, nil
}

func (f *fakeUserRepo) GetByID(_ context.Context, id uint64) (*model.User, error) {
	for _, u := range f.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, model.ErrNotFound
}

func (f *fakeUserRepo) TouchLogin(_ context.Context, id uint64, _ time.Time) error {
	f.touchedID = id
	return nil
}

func newAuthSvc(repo *fakeUserRepo) *service.AuthService {
	return service.NewAuthService(repo, service.AuthOptions{
		Secret: testSecret,
		TTL:    time.Hour,
		Issuer: "agrilysis",
	})
}

// wantCode 断言业务错误码：只比 Code，不比指针（WithMsg 会返回副本）。
func wantCode(t *testing.T, err error, code int) {
	t.Helper()
	var e *errcode.Error
	if !errors.As(err, &e) {
		t.Fatalf("应为业务错误，实际: %v", err)
	}
	if e.Code != code {
		t.Fatalf("错误码应为 %d，实际 %d（%s）", code, e.Code, e.Msg)
	}
}

func TestRegisterIssuesUsableToken(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)

	result, err := svc.Register(context.Background(), "  Alice  ", "secret123", "小爱")
	if err != nil {
		t.Fatalf("注册不该失败: %v", err)
	}

	// 登录名统一小写，避免 Admin 和 admin 是两个号
	if result.User.Username != "alice" {
		t.Errorf("用户名应规范化为 alice，实际 %s", result.User.Username)
	}
	if result.Token == "" {
		t.Fatal("注册应直接返回令牌")
	}
	claims, err := token.Parse(testSecret, result.Token)
	if err != nil {
		t.Fatalf("返回的令牌不可用: %v", err)
	}
	if claims.UserID != result.User.ID {
		t.Errorf("令牌里的用户 ID 应为 %d，实际 %d", result.User.ID, claims.UserID)
	}
	// 密码只存哈希，任何字段都不能是明文
	if result.User.PasswordHash == "secret123" {
		t.Error("密码被明文存进了模型")
	}
}

func TestRegisterRejectsDuplicate(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	if _, err := svc.Register(context.Background(), "bob", "secret123", ""); err != nil {
		t.Fatalf("首次注册不该失败: %v", err)
	}
	_, err := svc.Register(context.Background(), "bob", "secret123", "")
	wantCode(t, err, errcode.ErrUsernameTaken.Code)
}

func TestRegisterValidation(t *testing.T) {
	svc := newAuthSvc(newFakeRepo())

	cases := map[string]struct {
		username string
		password string
		want     int
	}{
		"用户名太短":     {"ab", "secret123", errcode.ErrBadRequest.Code},
		"用户名带中文":    {"张三", "secret123", errcode.ErrBadRequest.Code},
		"用户名带横线":    {"zhang-san", "secret123", errcode.ErrBadRequest.Code},
		"密码太短":      {"alice", "short", errcode.ErrWeakPassword.Code},
		"密码超 72 字节": {"alice", string(make([]byte, 80)), errcode.ErrWeakPassword.Code},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Register(context.Background(), tc.username, tc.password, "")
			wantCode(t, err, tc.want)
		})
	}
}

func TestLogin(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	if _, err := svc.Register(context.Background(), "carol", "secret123", ""); err != nil {
		t.Fatalf("准备数据失败: %v", err)
	}

	result, err := svc.Login(context.Background(), "CAROL", "secret123")
	if err != nil {
		t.Fatalf("登录不该失败: %v", err)
	}
	if result.Token == "" {
		t.Fatal("登录应返回令牌")
	}
	if repo.touchedID != result.User.ID {
		t.Error("登录成功后应刷新最后登录时间")
	}
	if result.User.LastLoginAt == nil {
		t.Error("返回值里应带上最后登录时间")
	}
}

// 用户不存在与密码错误必须是同一个错误码，否则等于告诉攻击者账号存在与否。
func TestLoginDoesNotLeakAccountExistence(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	if _, err := svc.Register(context.Background(), "dave", "secret123", ""); err != nil {
		t.Fatalf("准备数据失败: %v", err)
	}

	_, errNoUser := svc.Login(context.Background(), "nobody", "secret123")
	_, errBadPass := svc.Login(context.Background(), "dave", "wrongpass")
	wantCode(t, errNoUser, errcode.ErrInvalidCredentials.Code)
	wantCode(t, errBadPass, errcode.ErrInvalidCredentials.Code)
}

func TestLoginRejectsDisabledUser(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	result, err := svc.Register(context.Background(), "erin", "secret123", "")
	if err != nil {
		t.Fatalf("准备数据失败: %v", err)
	}
	repo.users["erin"].Status = model.UserStatusDisabled

	_, err = svc.Login(context.Background(), "erin", "secret123")
	wantCode(t, err, errcode.ErrUserDisabled.Code)
	if result.Token == "" {
		t.Error("注册时的令牌不该为空")
	}
}

func TestProfile(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	created, err := svc.Register(context.Background(), "frank", "secret123", "")
	if err != nil {
		t.Fatalf("准备数据失败: %v", err)
	}

	got, err := svc.Profile(context.Background(), created.User.ID)
	if err != nil {
		t.Fatalf("查询当前用户不该失败: %v", err)
	}
	if got.Username != "frank" {
		t.Errorf("用户名不对: %s", got.Username)
	}

	// 令牌还“有效”，但指向的用户已经被删：按未登录处理
	_, err = svc.Profile(context.Background(), 9999)
	wantCode(t, err, errcode.ErrUnauthorized.Code)
}
