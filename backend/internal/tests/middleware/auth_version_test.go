package middleware_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/middleware"
	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
)

// authState 是内存状态。
type authState struct {
	version    int64
	role       string
	status     int16
	mustChange bool
	err        error
}

func (s authState) GetAuthState(context.Context, uint64) (int64, string, int16, bool, error) {
	return s.version, s.role, s.status, s.mustChange, s.err
}

// signVersion 签发带角色与版本号的令牌。
func signVersion(t *testing.T) string {
	t.Helper()
	raw, err := token.Sign(testSecret, token.Claims{
		UserID:    7,
		Username:  "alice",
		Role:      model.RoleUser,
		Version:   1,
		Issuer:    "agrilysis",
		IssuedAt:  time.Now().Unix(),
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	return raw
}

// requestWith 用指定状态中间件请求探针接口。
func requestWith(t *testing.T, state authState, header string) (int, int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(middleware.Auth(testSecret, "agrilysis", state))
	engine.GET("/me", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"uid":  c.GetUint64(reqctx.UserID),
			"role": c.GetString(reqctx.Role),
		})
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", header)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	var body struct {
		Code int
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.Code
}

func TestAuthRejectsRevokedVersion(t *testing.T) {
	code, biz := requestWith(t, authState{version: 2, role: model.RoleUser, status: model.UserStatusActive},
		"Bearer "+signVersion(t))
	if code != http.StatusUnauthorized || biz != errcode.ErrUnauthorized.Code {
		t.Fatalf("旧版本令牌应 401/10002，实际 %d/%d", code, biz)
	}
}

func TestAuthRejectsDisabledUser(t *testing.T) {
	code, biz := requestWith(t, authState{version: 1, role: model.RoleUser, status: model.UserStatusDisabled},
		"Bearer "+signVersion(t))
	if code != http.StatusForbidden || biz != errcode.ErrUserDisabled.Code {
		t.Fatalf("停用用户应 403/20003，实际 %d/%d", code, biz)
	}
}

func TestAuthUsesLatestRole(t *testing.T) {
	code, biz := requestWith(t, authState{version: 1, role: model.RoleAdmin, status: model.UserStatusActive},
		"Bearer "+signVersion(t))
	if code != http.StatusOK || biz != 0 {
		t.Fatalf("角色以库为准应放行，实际 %d/%d", code, biz)
	}
}

func TestAuthRequiresPasswordChange(t *testing.T) {
	code, biz := requestWith(t, authState{version: 1, role: model.RoleUser, status: model.UserStatusActive, mustChange: true},
		"Bearer "+signVersion(t))
	if code != http.StatusForbidden || biz != errcode.ErrMustChangePassword.Code {
		t.Fatalf("未改密应 403/20011，实际 %d/%d", code, biz)
	}
}
