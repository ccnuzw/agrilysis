// Package handler_test 通过 HTTP 接口观察鉴权行为：成功、参数错误、业务错误与鉴权失败。
package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/handler"
	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/service"
)

const authTestSecret = "0123456789abcdef0123456789abcdef"

// memoryUserRepo 用内存表代替数据库，只实现 AuthService 声明的接口。
type memoryUserRepo struct {
	byName map[string]*model.User
	nextID uint64
}

func newMemoryUserRepo() *memoryUserRepo {
	return &memoryUserRepo{byName: map[string]*model.User{}}
}

func (r *memoryUserRepo) Create(_ context.Context, u *model.User, _ *model.UserAuditLog, allowBootstrap bool) error {
	if _, ok := r.byName[u.Username]; ok {
		return model.ErrConflict
	}
	for _, item := range r.byName {
		if item.Email != "" && item.Email == u.Email {
			return model.ErrEmailTaken
		}
	}
	r.nextID++
	u.ID = r.nextID
	if allowBootstrap && len(r.byName) == 0 {
		u.Role = model.RoleSuperAdmin
	}
	r.byName[u.Username] = u
	return nil
}

func (r *memoryUserRepo) CountUsers(context.Context) (int64, error) {
	return int64(len(r.byName)), nil
}

func (r *memoryUserRepo) GetByUsername(_ context.Context, username string) (*model.User, error) {
	u, ok := r.byName[username]
	if !ok {
		return nil, model.ErrNotFound
	}
	return u, nil
}

func (r *memoryUserRepo) GetByID(_ context.Context, id uint64) (*model.User, error) {
	for _, u := range r.byName {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, model.ErrNotFound
}

func (r *memoryUserRepo) TouchLogin(_ context.Context, _ uint64, _ time.Time) error {
	return nil
}

// memorySettings 是注册策略的内存实现，默认开放。
type memorySettings struct{ mode string }

func (m *memorySettings) GetRegistrationMode(context.Context) (string, error) {
	if m.mode == "" {
		return model.RegistrationOpen, nil
	}
	return m.mode, nil
}

// newAuthEngine 按 router 的真实挂载方式注册公开接口与鉴权分组。
func newAuthEngine(repo *memoryUserRepo) *gin.Engine {
	svc := service.NewAuthService(repo, &memorySettings{mode: model.RegistrationOpen}, service.AuthOptions{
		Secret: authTestSecret,
		TTL:    time.Hour,
		Issuer: "agrilysis",
	})
	h := handler.NewAuthHandler(svc)

	engine := newEngine(func(e *gin.Engine) {
		v1 := e.Group("/api/v1")
		v1.POST("/auth/register", h.Register)
		v1.POST("/auth/login", h.Login)

		authed := v1.Group("", middleware.Auth(authTestSecret, "agrilysis"))
		authed.GET("/auth/profile", h.Profile)
	})
	return engine
}

// doJSON 发一次 JSON 请求；body 为空时表示不带请求体。
func doJSON(engine *gin.Engine, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

// authBody 是注册 / 登录成功响应的可断言部分。
type authBody struct {
	Code int
	Msg  string
	Data struct {
		Token string     `json:"token"`
		User  model.User `json:"user"`
	} `json:"data"`
}

func TestAuthRegisterSuccess(t *testing.T) {
	engine := newAuthEngine(newMemoryUserRepo())

	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register",
		`{"username":" Alice ","email":"alice@example.com","password":"secret123","nickname":"小爱"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d：%s", rec.Code, rec.Body.String())
	}

	var body authBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Code != 0 {
		t.Errorf("成功响应 code 应为 0，实际 %d", body.Code)
	}
	if body.Data.Token == "" {
		t.Error("注册成功应直接返回令牌")
	}
	if body.Data.User.Username != "alice" {
		t.Errorf("用户名应规范化为 alice，实际 %q", body.Data.User.Username)
	}
	if strings.Contains(rec.Body.String(), "secret123") {
		t.Error("响应里不能出现明文密码")
	}
}

func TestAuthRegisterBadRequest(t *testing.T) {
	engine := newAuthEngine(newMemoryUserRepo())

	cases := map[string]string{
		"缺少用户名":   `{"password":"secret123"}`,
		"缺少密码":    `{"username":"alice","email":"alice@example.com"}`,
		"不是 JSON": `not-json`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register", payload, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("期望 400，实际 %d", rec.Code)
			}
			wantBizCode(t, rec, errcode.ErrBadRequest.Code)
		})
	}
}

func TestAuthRegisterDuplicate(t *testing.T) {
	engine := newAuthEngine(newMemoryUserRepo())
	payload := `{"username":"bob","email":"bob@example.com","password":"secret123"}`

	if rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register", payload, nil); rec.Code != http.StatusOK {
		t.Fatalf("首次注册应成功，实际 %d", rec.Code)
	}
	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register", payload, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("重名应返回 409，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrUsernameTaken.Code)
}

func TestAuthRegisterWeakPassword(t *testing.T) {
	engine := newAuthEngine(newMemoryUserRepo())

	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register",
		`{"username":"carol","email":"carol@example.com","password":"short"}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("弱密码应返回 400，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrWeakPassword.Code)
}

func TestAuthLoginSuccess(t *testing.T) {
	repo := newMemoryUserRepo()
	engine := newAuthEngine(repo)
	if rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register",
		`{"username":"dave","email":"dave@example.com","password":"secret123"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("准备数据失败：%d", rec.Code)
	}

	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/login",
		`{"username":"DAVE","password":"secret123"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("登录应成功，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body authBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Data.Token == "" {
		t.Error("登录成功应返回令牌")
	}
}

func TestAuthLoginInvalidCredentials(t *testing.T) {
	engine := newAuthEngine(newMemoryUserRepo())
	if rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register",
		`{"username":"erin","email":"erin@example.com","password":"secret123"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("准备数据失败：%d", rec.Code)
	}

	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/login",
		`{"username":"erin","password":"wrongpass"}`, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("凭证错误应返回 401，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrInvalidCredentials.Code)
}

func TestAuthLoginDisabledUser(t *testing.T) {
	repo := newMemoryUserRepo()
	engine := newAuthEngine(repo)
	if rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register",
		`{"username":"frank","email":"frank@example.com","password":"secret123"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("准备数据失败：%d", rec.Code)
	}
	repo.byName["frank"].Status = model.UserStatusDisabled

	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/login",
		`{"username":"frank","email":"frank@example.com","password":"secret123"}`, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("停用账号应返回 403，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrUserDisabled.Code)
}

func TestAuthProfile(t *testing.T) {
	engine := newAuthEngine(newMemoryUserRepo())
	rec := doJSON(engine, http.MethodPost, "/api/v1/auth/register",
		`{"username":"grace","email":"grace@example.com","password":"secret123","nickname":"Grace"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("准备数据失败：%d", rec.Code)
	}
	var registered authBody
	if err := json.Unmarshal(rec.Body.Bytes(), &registered); err != nil {
		t.Fatalf("解析注册响应失败：%v", err)
	}

	rec = doJSON(engine, http.MethodGet, "/api/v1/auth/profile", "",
		map[string]string{"Authorization": "Bearer " + registered.Data.Token})
	if rec.Code != http.StatusOK {
		t.Fatalf("带令牌应成功，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Code int
		Data model.User
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Data.Username != "grace" {
		t.Errorf("应返回当前用户 grace，实际 %q", body.Data.Username)
	}

	rec = doJSON(engine, http.MethodGet, "/api/v1/auth/profile", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("不带令牌应返回 401，实际 %d", rec.Code)
	}
	wantBizCode(t, rec, errcode.ErrUnauthorized.Code)
}

// wantBizCode 只断言响应体里的业务码（T6：比 Code，不比错误指针）。
func wantBizCode(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	var body struct {
		Code int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON：%v", err)
	}
	if body.Code != code {
		t.Fatalf("业务码应为 %d，实际 %d：%s", code, body.Code, rec.Body.String())
	}
}
