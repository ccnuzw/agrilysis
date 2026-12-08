package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
)

// AccountRepository 是用户自助管理所需的数据能力。
type AccountRepository interface {
	// GetByID 按主键查用户，不存在返回 model.ErrNotFound。
	GetByID(ctx context.Context, id uint64) (*model.User, error)
	// UpdateProfile 更新昵称。
	UpdateProfile(ctx context.Context, id uint64, nickname string) error
	// UpdatePassword 写入新密码哈希并递增令牌版本。
	UpdatePassword(ctx context.Context, id uint64, hash string, at time.Time) error
	// IncrementTokenVersion 递增令牌版本，吊销全部旧令牌。
	IncrementTokenVersion(ctx context.Context, id uint64) error
}

// AccountService 负责登录用户对自己的资料、密码与令牌操作。
type AccountService struct {
	users AccountRepository
	opts  AuthOptions
}

// NewAccountService 构造账号自助服务。
func NewAccountService(users AccountRepository, opts AuthOptions) *AccountService {
	return &AccountService{users: users, opts: opts}
}

// UpdateProfile 修改当前用户的昵称并返回最新资料。
func (s *AccountService) UpdateProfile(ctx context.Context, userID uint64, nickname string) (*model.User, error) {
	nick, err := normalizeNickname(nickname)
	if err != nil {
		return nil, err
	}
	// 1. 先确认用户存在，避免对不存在的 ID 做一次无意义更新。
	if _, err := s.users.GetByID(ctx, userID); err != nil {
		return nil, err
	}
	// 2. 落库后重新读取，保证返回值与库一致。
	if err := s.users.UpdateProfile(ctx, userID, nick); err != nil {
		return nil, err
	}
	return s.users.GetByID(ctx, userID)
}

// ChangePassword 校验原密码后修改密码，并返回使用新令牌版本签发的令牌。
func (s *AccountService) ChangePassword(ctx context.Context, userID uint64, oldPassword, newPassword string) (*LoginResult, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	// 1. 原密码必须正确：这是「本人操作」的唯一凭据。
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(oldPassword)); err != nil {
		return nil, errcode.ErrOldPasswordWrong
	}
	// 2. 新密码规则与注册一致，且不能与原密码相同。
	if err := validatePassword(newPassword); err != nil {
		return nil, errcode.ErrWeakPassword.WithMsg(err.Error())
	}
	if newPassword == oldPassword {
		return nil, errcode.ErrWeakPassword.WithMsg("新密码不能与原密码相同")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("生成密码哈希失败: %w", err)
	}
	// 3. 更新哈希时递增令牌版本，旧令牌立刻失效；再读一次拿到新版本签发新令牌。
	if err := s.users.UpdatePassword(ctx, userID, string(hash), time.Now()); err != nil {
		return nil, err
	}
	updated, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return issueToken(s.opts, updated)
}

// LogoutAll 吊销当前用户的全部令牌。
func (s *AccountService) LogoutAll(ctx context.Context, userID uint64) error {
	// 1. 递增版本即可：鉴权中间件每个请求都会比对 token_version。
	return s.users.IncrementTokenVersion(ctx, userID)
}

// normalizeNickname 去掉首尾空白并校验长度。
func normalizeNickname(nickname string) (string, error) {
	nick := strings.TrimSpace(nickname)
	if len([]rune(nick)) > 32 {
		return "", errcode.ErrBadRequest.WithMsg("昵称不能超过 32 个字符")
	}
	return nick, nil
}
