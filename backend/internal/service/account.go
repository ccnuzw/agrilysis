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
)

// AccountRepository 是用户自助管理所需的数据能力。
type AccountRepository interface {
	// GetByID 按主键查用户，不存在返回 model.ErrNotFound。
	GetByID(ctx context.Context, id uint64) (*model.User, error)
	// UpdateProfile 更新昵称与邮箱，邮箱冲突返回 model.ErrEmailTaken。
	UpdateProfile(ctx context.Context, id uint64, nickname, email string) error
	// UpdatePassword 写入新密码哈希、递增令牌版本，并设置是否仍需改密。
	UpdatePassword(ctx context.Context, id uint64, hash string, at time.Time, mustChange bool, audit *model.UserAuditLog) error
	// IncrementTokenVersion 递增令牌版本，吊销全部旧令牌。
	IncrementTokenVersion(ctx context.Context, id uint64, audit *model.UserAuditLog) error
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

// UpdateProfile 修改当前用户的昵称与邮箱并返回最新资料。
func (s *AccountService) UpdateProfile(ctx context.Context, userID uint64, nickname, email string) (*model.User, error) {
	nick, err := normalizeNickname(nickname)
	if err != nil {
		return nil, err
	}
	mail, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	// 1. 先确认用户存在，避免对不存在的 ID 做一次无意义更新。
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	// 2. 落库后重新读取，保证返回值与库一致。
	if err := s.users.UpdateProfile(ctx, userID, nick, mail); err != nil {
		if errors.Is(err, model.ErrEmailTaken) {
			return nil, errcode.ErrEmailTaken
		}
		return nil, err
	}
	updated, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	// 3. 保留最后登录时间等只读字段，避免调用方拿到零值。
	if updated.LastLoginAt == nil {
		updated.LastLoginAt = u.LastLoginAt
	}
	return updated, nil
}

// ChangePassword 校验原密码后修改密码，并返回使用新令牌版本签发的令牌。
func (s *AccountService) ChangePassword(ctx context.Context, userID uint64, oldPassword, newPassword string, actors ...Actor) (*LoginResult, error) {
	actor := firstActor(actors)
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
	// 3. 更新哈希时清除首登改密标记并递增令牌版本；审计与更新同事务。
	changeSpec, _ := model.AuditSpec(model.AuditUserPasswordChange)
	audit := &model.UserAuditLog{
		ActorID:        u.ID,
		ActorName:      u.Username,
		ActorRole:      u.Role,
		Module:         changeSpec.Module,
		Action:         model.AuditUserPasswordChange,
		Severity:       changeSpec.Severity,
		TargetType:     changeSpec.TargetType,
		TargetID:       u.ID,
		TargetName:     u.Username,
		Result:         model.AuditResultSuccess,
		TargetUserID:   u.ID,
		TargetUsername: u.Username,
		IP:             actor.IP,
		UserAgent:      actor.UserAgent,
		RequestID:      actor.RequestID,
		Detail:         auditDetail(map[string]any{"self": true}),
	}
	if err := s.users.UpdatePassword(ctx, userID, string(hash), time.Now(), false, audit); err != nil {
		return nil, err
	}
	updated, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return issueToken(s.opts, updated)
}

// LogoutAll 吊销当前用户的全部令牌；审计与更新同事务。
func (s *AccountService) LogoutAll(ctx context.Context, userID uint64, actors ...Actor) error {
	actor := firstActor(actors)
	spec, _ := model.AuditSpec(model.AuditAuthLogoutAll)
	audit := &model.UserAuditLog{
		ActorID:    actor.ID,
		ActorName:  actor.Name,
		ActorRole:  actor.Role,
		Module:     spec.Module,
		Action:     model.AuditAuthLogoutAll,
		Severity:   spec.Severity,
		TargetType: model.AuditTargetUser,
		TargetID:   userID,
		TargetName: actor.Name,
		Result:     model.AuditResultSuccess,
		IP:         actor.IP,
		UserAgent:  actor.UserAgent,
		RequestID:  actor.RequestID,
		Detail:     auditDetail(map[string]any{"token_version": "incremented"}),
	}
	// 1. 递增版本即可：鉴权中间件每个请求都会比对 token_version。
	return s.users.IncrementTokenVersion(ctx, userID, audit)
}

// normalizeNickname 去掉首尾空白并校验长度。
func normalizeNickname(nickname string) (string, error) {
	nick := strings.TrimSpace(nickname)
	if len([]rune(nick)) > 32 {
		return "", errcode.ErrBadRequest.WithMsg("昵称不能超过 32 个字符")
	}
	return nick, nil
}
