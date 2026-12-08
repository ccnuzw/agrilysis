package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/token"
)

const (
	// minUsernameLen 是最短登录名。
	minUsernameLen = 3
	// maxUsernameLen 是最长登录名。
	maxUsernameLen = 32
	// minPasswordLen 是最短密码（按字符）。
	minPasswordLen = 8
	// maxPasswordLen 是最长密码（按字符）。
	maxPasswordLen = 64
	// maxNicknameLen 是昵称最长字符数。
	maxNicknameLen = 32
	// maxPasswordBytes 是 bcrypt 的硬上限：超过 72 字节它会直接报错，
	// 而中文一个字占 3 字节，所以必须按字节再判一次，不能只数字符。
	maxPasswordBytes = 72
)

// UserRepository 是认证所需的数据能力，由 service 声明（A2）。
type UserRepository interface {
	// Create 插入用户，重名返回 model.ErrConflict。
	Create(ctx context.Context, u *model.User) error
	// GetByUsername 按登录名查用户，不存在返回 model.ErrNotFound。
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	// GetByID 按主键查用户，不存在返回 model.ErrNotFound。
	GetByID(ctx context.Context, id uint64) (*model.User, error)
	// TouchLogin 刷新最后登录时间。
	TouchLogin(ctx context.Context, id uint64, at time.Time) error
}

// Limiter 是登录/注册按用户名限流所需的能力，与 pkg/ratelimit.Limiter 同形。
type Limiter interface {
	Allow(ctx context.Context, key string) (bool, time.Duration, error)
}

// AuthOptions 是签发令牌所需的参数。
type AuthOptions struct {
	// Secret 是 HS256 密钥，至少 32 字节。
	Secret string
	// TTL 是令牌有效期。
	TTL time.Duration
	// Issuer 是本系统的签发者标识。
	Issuer string
	// Limiter 可选：按用户名限制登录/注册尝试次数。
	Limiter Limiter
}

// LoginResult 是注册 / 登录成功后返回的数据。
type LoginResult struct {
	// Token 是访问令牌，前端放进 Authorization: Bearer。
	Token string `json:"token"`
	// ExpiresAt 是过期时间，前端可据此提前续期。
	ExpiresAt time.Time `json:"expires_at"`
	// User 是登录用户（不含密码哈希）。
	User *model.User `json:"user"`
}

// AuthService 负责注册、登录与令牌签发。
type AuthService struct {
	users UserRepository
	opts  AuthOptions
}

// NewAuthService 构造认证服务。
func NewAuthService(users UserRepository, opts AuthOptions) *AuthService {
	return &AuthService{users: users, opts: opts}
}

// Register 注册并直接签发令牌。
//
// 注册即登录，少一次往返；重名靠数据库唯一索引兜底，不靠「先查再插」——
// 那样在并发下会漏。
func (s *AuthService) Register(ctx context.Context, username, password, nickname string) (*LoginResult, error) {
	name := normalizeUsername(username)
	if err := validateUsername(name); err != nil {
		return nil, errcode.ErrBadRequest.WithMsg(err.Error())
	}
	if err := checkLimit(ctx, s.opts.Limiter, "auth:register:"+name); err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, errcode.ErrWeakPassword.WithMsg(err.Error())
	}
	nick := strings.TrimSpace(nickname)
	if len([]rune(nick)) > maxNicknameLen {
		return nil, errcode.ErrBadRequest.WithMsg("昵称不能超过 32 个字符")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("生成密码哈希失败: %w", err)
	}

	u := &model.User{
		Username:     name,
		PasswordHash: string(hash),
		Nickname:     nick,
		Status:       model.UserStatusActive,
		Role:         model.RoleUser,
		TokenVersion: 1,
	}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, model.ErrConflict) {
			return nil, errcode.ErrUsernameTaken
		}
		return nil, err
	}
	return s.issue(u)
}

// Login 校验凭证并签发令牌。
//
// 用户不存在与密码错误返回同一个错误：区分它们等于告诉攻击者「这个账号存在」。
func (s *AuthService) Login(ctx context.Context, username, password string) (*LoginResult, error) {
	name := normalizeUsername(username)
	if err := checkLimit(ctx, s.opts.Limiter, "auth:login:"+name); err != nil {
		return nil, err
	}
	u, err := s.users.GetByUsername(ctx, name)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrInvalidCredentials
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, errcode.ErrInvalidCredentials
	}
	if u.Status != model.UserStatusActive {
		return nil, errcode.ErrUserDisabled
	}

	now := time.Now()
	// 登录成功是主流程，刷新登录时间失败不该把登录打回去，所以显式忽略。
	_ = s.users.TouchLogin(ctx, u.ID, now)
	u.LastLoginAt = &now
	return s.issue(u)
}

// Profile 取当前登录用户。
//
// 令牌里的用户已被删除时按未登录处理：令牌还“有效”，但它指向的人已经没有了。
func (s *AuthService) Profile(ctx context.Context, userID uint64) (*model.User, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrUnauthorized
		}
		return nil, err
	}
	return u, nil
}

// issue 按当前时间签发令牌。
func (s *AuthService) issue(u *model.User) (*LoginResult, error) {
	return issueToken(s.opts, u)
}

// issueToken 用给定参数为群众签发令牌；认证与改密码后重新签发共用这一处。
func issueToken(opts AuthOptions, u *model.User) (*LoginResult, error) {
	now := time.Now()
	claims := token.Claims{
		UserID:    u.ID,
		Username:  u.Username,
		Role:      u.Role,
		Version:   u.TokenVersion,
		Issuer:    opts.Issuer,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(opts.TTL).Unix(),
	}
	raw, err := token.Sign(opts.Secret, claims)
	if err != nil {
		return nil, fmt.Errorf("签发令牌失败: %w", err)
	}
	return &LoginResult{
		Token:     raw,
		ExpiresAt: time.Unix(claims.ExpiresAt, 0),
		User:      u,
	}, nil
}

// checkLimit 询问限流器是否放行；限流器不可用时放行，避免依赖故障挡住正常登录。
func checkLimit(ctx context.Context, limiter Limiter, key string) error {
	if limiter == nil {
		return nil
	}
	allowed, _, err := limiter.Allow(ctx, key)
	if err != nil || allowed {
		return nil
	}
	return errcode.ErrTooManyRequests
}

// normalizeUsername 统一成小写并去空白：登录名不区分大小写，避免「Admin」和「admin」是两个号。
func normalizeUsername(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// validateUsername 校验登录名：长度与字符集。
//
// 只允许字母、数字、下划线：登录名会进日志与 URL，放开中文和特殊字符只会制造编码麻烦。
func validateUsername(name string) error {
	if len(name) < minUsernameLen || len(name) > maxUsernameLen {
		return fmt.Errorf("用户名长度需在 %d-%d 位之间", minUsernameLen, maxUsernameLen)
	}
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_'
		if !ok {
			return errors.New("用户名只能包含小写字母、数字和下划线")
		}
	}
	return nil
}

// validatePassword 校验密码：字符数 8-64，字节数不超过 bcrypt 上限。
func validatePassword(password string) error {
	if len([]rune(password)) < minPasswordLen || len([]rune(password)) > maxPasswordLen {
		return fmt.Errorf("密码长度需在 %d-%d 位之间", minPasswordLen, maxPasswordLen)
	}
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("密码过长（不能超过 %d 字节，中文一个字算 3 字节）", maxPasswordBytes)
	}
	return nil
}
