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
	audits    []*model.UserAuditLog
}

func newFakeRepo() *fakeUserRepo {
	return &fakeUserRepo{users: map[string]*model.User{}}
}

func (f *fakeUserRepo) Create(_ context.Context, u *model.User, audit *model.UserAuditLog, allowBootstrap bool) error {
	if f.createErr != nil {
		return f.createErr
	}
	if _, ok := f.users[u.Username]; ok {
		return model.ErrConflict
	}
	for _, item := range f.users {
		if item.Email != "" && item.Email == u.Email {
			return model.ErrEmailTaken
		}
	}
	f.nextID++
	u.ID = f.nextID
	if allowBootstrap && len(f.users) == 0 {
		u.Role = model.RoleSuperAdmin
	}
	f.users[u.Username] = u
	if audit != nil {
		f.audits = append(f.audits, audit)
	}
	return nil
}

func (f *fakeUserRepo) CountUsers(context.Context) (int64, error) {
	return int64(len(f.users)), nil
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

// fakeRegistrationSettings 是注册策略的内存实现，默认开放。
type fakeRegistrationSettings struct {
	mode string
}

func (f *fakeRegistrationSettings) GetRegistrationMode(context.Context) (string, error) {
	if f.mode == "" {
		return model.RegistrationOpen, nil
	}
	return f.mode, nil
}

func newAuthSvc(repo *fakeUserRepo) *service.AuthService {
	return service.NewAuthService(repo, &fakeRegistrationSettings{mode: model.RegistrationOpen}, service.AuthOptions{
		Secret: testSecret,
		TTL:    time.Hour,
		Issuer: "agrilysis",
	})
}

// fakeAuthAuditWriter 捕获登录审计。
type fakeAuthAuditWriter struct {
	entries []*model.AuditLog
}

func (f *fakeAuthAuditWriter) Write(_ context.Context, entry *model.AuditLog) error {
	copied := *entry
	f.entries = append(f.entries, &copied)
	return nil
}

func newAuthSvcWithAudit(repo *fakeUserRepo, writer service.AuditWriter) *service.AuthService {
	return service.NewAuthService(repo, &fakeRegistrationSettings{mode: model.RegistrationOpen}, service.AuthOptions{
		Secret: testSecret,
		TTL:    time.Hour,
		Issuer: "agrilysis",
	}, writer)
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

	result, err := svc.Register(context.Background(), "  Alice  ", "alice@example.com", "secret123", "小爱")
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
	if _, err := svc.Register(context.Background(), "bob", "bob@example.com", "secret123", ""); err != nil {
		t.Fatalf("首次注册不该失败: %v", err)
	}
	_, err := svc.Register(context.Background(), "bob", "bob@example.com", "secret123", "")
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
			_, err := svc.Register(context.Background(), tc.username, tc.username+"@example.com", tc.password, "")
			wantCode(t, err, tc.want)
		})
	}
}

func TestLogin(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	if _, err := svc.Register(context.Background(), "carol", "carol@example.com", "secret123", ""); err != nil {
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
	if _, err := svc.Register(context.Background(), "dave", "dave@example.com", "secret123", ""); err != nil {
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
	result, err := svc.Register(context.Background(), "erin", "erin@example.com", "secret123", "")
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
	created, err := svc.Register(context.Background(), "frank", "frank@example.com", "secret123", "")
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

func newAuthSvcWithMode(repo *fakeUserRepo, mode string) *service.AuthService {
	return service.NewAuthService(repo, &fakeRegistrationSettings{mode: mode}, service.AuthOptions{
		Secret: testSecret,
		TTL:    time.Hour,
		Issuer: "agrilysis",
	})
}

func TestRegisterClosedPolicy(t *testing.T) {
	repo := newFakeRepo()
	repo.users["existing"] = &model.User{BaseModel: model.BaseModel{ID: 1}, Username: "existing", Email: "existing@example.com", Role: model.RoleUser, Status: model.UserStatusActive, TokenVersion: 1}
	repo.nextID = 1
	svc := newAuthSvcWithMode(repo, model.RegistrationClosed)
	_, err := svc.Register(context.Background(), "newbie", "newbie@example.com", "secret123", "")
	wantCode(t, err, errcode.ErrRegistrationClosed.Code)
}

func TestRegisterReviewCreatesPendingWithoutToken(t *testing.T) {
	repo := newFakeRepo()
	repo.users["existing"] = &model.User{BaseModel: model.BaseModel{ID: 1}, Username: "existing", Email: "existing@example.com", Role: model.RoleUser, Status: model.UserStatusActive, TokenVersion: 1}
	repo.nextID = 1
	svc := newAuthSvcWithMode(repo, model.RegistrationReview)
	result, err := svc.Register(context.Background(), "pending", "pending@example.com", "secret123", "")
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	if !result.Pending || result.Token != "" {
		t.Fatalf("review 模式应待审核且不发令牌: %+v", result)
	}
	if result.User.Status != model.UserStatusPending {
		t.Errorf("状态应为待审核: %d", result.User.Status)
	}
	_, err = svc.Login(context.Background(), "pending", "secret123")
	wantCode(t, err, errcode.ErrUserPending.Code)
}

func TestRegisterDuplicateEmail(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	if _, err := svc.Register(context.Background(), "alice", "same@example.com", "secret123", ""); err != nil {
		t.Fatalf("首次注册失败: %v", err)
	}
	_, err := svc.Register(context.Background(), "bob", "same@example.com", "secret123", "")
	wantCode(t, err, errcode.ErrEmailTaken.Code)
}

func TestRegisterRejectsBadEmail(t *testing.T) {
	svc := newAuthSvc(newFakeRepo())
	for _, email := range []string{"", "not-an-email", "a@b", "@example.com"} {
		_, err := svc.Register(context.Background(), "alice", email, "secret123", "")
		wantCode(t, err, errcode.ErrBadRequest.Code)
	}
}

func TestRegisterBootstrapIgnoresClosedPolicy(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvcWithMode(repo, model.RegistrationClosed)
	result, err := svc.Register(context.Background(), "first", "first@example.com", "secret123", "")
	if err != nil {
		t.Fatalf("空库首个注册应放行: %v", err)
	}
	if result.User.Role != model.RoleSuperAdmin {
		t.Errorf("首个用户应为超管: %s", result.User.Role)
	}
	_, err = svc.Register(context.Background(), "second", "second@example.com", "secret123", "")
	wantCode(t, err, errcode.ErrRegistrationClosed.Code)
}

func TestRegisterAuditMetadata(t *testing.T) {
	repo := newFakeRepo()
	svc := newAuthSvc(repo)
	meta := service.RequestMeta{IP: "10.0.0.1", UserAgent: "ua-1", RequestID: "reg-1"}
	if _, err := svc.Register(context.Background(), "zoe", "zoe@example.com", "secret123", "", meta); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	if len(repo.audits) != 1 {
		t.Fatalf("应写 1 条注册审计，实际 %d", len(repo.audits))
	}
	got := repo.audits[0]
	if got.Action != model.AuditUserRegister || got.Result != model.AuditResultSuccess {
		t.Fatalf("注册审计动作/结果不对: %+v", got)
	}
	if got.IP != meta.IP || got.UserAgent != meta.UserAgent || got.RequestID != meta.RequestID {
		t.Fatalf("注册审计请求元数据不对: %+v", got)
	}
}

func TestLoginWritesAuditEvents(t *testing.T) {
	repo := newFakeRepo()
	writer := &fakeAuthAuditWriter{}
	svc := newAuthSvcWithAudit(repo, writer)
	if _, err := svc.Register(context.Background(), "carol", "carol@example.com", "secret123", ""); err != nil {
		t.Fatalf("准备数据失败: %v", err)
	}
	meta := service.RequestMeta{IP: "10.0.0.2", UserAgent: "ua-2", RequestID: "login-1"}

	_, err := svc.Login(context.Background(), "carol", "wrong", meta)
	wantCode(t, err, errcode.ErrInvalidCredentials.Code)
	if _, err := svc.Login(context.Background(), "carol", "secret123", meta); err != nil {
		t.Fatalf("登录失败: %v", err)
	}

	if len(writer.entries) != 2 {
		t.Fatalf("应写 2 条登录审计，实际 %d", len(writer.entries))
	}
	failed := writer.entries[0]
	if failed.Action != model.AuditAuthLoginFailed || failed.Result != model.AuditResultFailure {
		t.Errorf("失败事件不对: %+v", failed)
	}
	if failed.ErrorCode != errcode.ErrInvalidCredentials.Code || failed.ActorName != "carol" {
		t.Errorf("失败事件错误码/操作者不对: %+v", failed)
	}
	success := writer.entries[1]
	if success.Action != model.AuditAuthLogin || success.Result != model.AuditResultSuccess {
		t.Errorf("成功事件不对: %+v", success)
	}
	if failed.RequestID != "login-1" || success.UserAgent != "ua-2" {
		t.Errorf("登录审计请求元数据不对: failed=%+v success=%+v", failed, success)
	}
}
