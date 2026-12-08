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

// UserAdminRepository 是管理端用户管理所需的数据能力。
type UserAdminRepository interface {
	// GetByID 按主键查用户，不存在返回 model.ErrNotFound。
	GetByID(ctx context.Context, id uint64) (*model.User, error)
	// List 按条件分页查询用户。
	List(ctx context.Context, filter model.UserListFilter) ([]model.User, int64, error)
	// SetRole 修改用户角色。
	SetRole(ctx context.Context, id uint64, role string) error
	// SetStatus 修改用户状态。
	SetStatus(ctx context.Context, id uint64, status int16) error
	// UpdatePassword 写入新密码哈希并递增令牌版本。
	UpdatePassword(ctx context.Context, id uint64, hash string, at time.Time) error
	// IncrementTokenVersion 吊销用户全部令牌。
	IncrementTokenVersion(ctx context.Context, id uint64) error
	// CountActiveSuperAdmins 统计正常状态下的超级管理员数量。
	CountActiveSuperAdmins(ctx context.Context) (int64, error)
}

// UserListResult 是管理端用户列表的返回值。
type UserListResult struct {
	// Items 是当前页用户。
	Items []model.User
	// Total 是满足条件的总条数。
	Total int64
	// Page 是当前页码。
	Page int
	// Size 是每页条数。
	Size int
}

// UserService 负责管理端用户列表、角色与状态管理。
type UserService struct {
	users UserAdminRepository
}

// NewUserService 构造用户管理服务。
func NewUserService(users UserAdminRepository) *UserService {
	return &UserService{users: users}
}

// List 按筛选条件分页返回用户。
func (s *UserService) List(ctx context.Context, filter model.UserListFilter) (*UserListResult, error) {
	normalized, err := normalizeUserFilter(filter)
	if err != nil {
		return nil, err
	}
	users, total, err := s.users.List(ctx, normalized)
	if err != nil {
		return nil, err
	}
	return &UserListResult{Items: users, Total: total, Page: normalized.Page, Size: normalized.Size}, nil
}

// SetRole 修改用户角色。
//
// 只有超级管理员能改角色；不能改自己；不能移除最后一个正常状态的超级管理员。
func (s *UserService) SetRole(ctx context.Context, actorID uint64, actorRole string, targetID uint64, role string) (*model.User, error) {
	if actorRole != model.RoleSuperAdmin {
		return nil, errcode.ErrForbidden
	}
	if !model.IsValidRole(role) {
		return nil, errcode.ErrInvalidRole
	}
	if actorID == targetID {
		return nil, errcode.ErrBadRequest.WithMsg("不能修改自己的角色")
	}
	target, err := s.getTarget(ctx, targetID)
	if err != nil {
		return nil, err
	}
	// 只保护仍处于正常状态的超管：降级一个已停用的超管不会影响可用管理员数量。
	if target.Role == model.RoleSuperAdmin && role != model.RoleSuperAdmin && target.Status == model.UserStatusActive {
		if err := s.ensureNotLastSuperAdmin(ctx); err != nil {
			return nil, err
		}
	}
	// 1. 改角色后递增令牌版本，旧令牌立即失效，目标用户需重新登录。
	if err := s.users.SetRole(ctx, targetID, role); err != nil {
		return nil, err
	}
	if err := s.users.IncrementTokenVersion(ctx, targetID); err != nil {
		return nil, err
	}
	return s.users.GetByID(ctx, targetID)
}

// SetStatus 停用或启用用户。
//
// 管理员只能操作普通用户；超级管理员可操作管理员与普通用户，但不能停用自己或最后一个超级管理员。
func (s *UserService) SetStatus(ctx context.Context, actorID uint64, actorRole string, targetID uint64, status int16) (*model.User, error) {
	if status != model.UserStatusActive && status != model.UserStatusDisabled {
		return nil, errcode.ErrBadRequest.WithMsg("状态只能是 0 或 1")
	}
	if actorID == targetID {
		return nil, errcode.ErrBadRequest.WithMsg("不能修改自己的状态")
	}
	target, err := s.getTarget(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if !canManageUser(actorRole, target.Role) {
		return nil, errcode.ErrForbidden
	}
	// 只有把一个仍在使用的超管停用时才需要检查数量；重复停用一个已停用账号不触发。
	if target.Role == model.RoleSuperAdmin && target.Status == model.UserStatusActive && status == model.UserStatusDisabled {
		if err := s.ensureNotLastSuperAdmin(ctx); err != nil {
			return nil, err
		}
	}
	if err := s.users.SetStatus(ctx, targetID, status); err != nil {
		return nil, err
	}
	// 1. 停用后递增版本，正在使用的令牌下一次请求即失效。
	if status == model.UserStatusDisabled {
		if err := s.users.IncrementTokenVersion(ctx, targetID); err != nil {
			return nil, err
		}
	}
	return s.users.GetByID(ctx, targetID)
}

// ResetPassword 由管理员重置指定用户密码，并吊销其全部旧令牌。
func (s *UserService) ResetPassword(ctx context.Context, actorID uint64, actorRole string, targetID uint64, password string) error {
	if actorID == targetID {
		return errcode.ErrBadRequest.WithMsg("请通过「修改密码」修改自己的密码")
	}
	target, err := s.getTarget(ctx, targetID)
	if err != nil {
		return err
	}
	if !canManageUser(actorRole, target.Role) {
		return errcode.ErrForbidden
	}
	if err := validatePassword(password); err != nil {
		return errcode.ErrWeakPassword.WithMsg(err.Error())
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("生成密码哈希失败: %w", err)
	}
	return s.users.UpdatePassword(ctx, targetID, string(hash), time.Now())
}

// getTarget 读取目标用户，不存在统一返回业务错误。
func (s *UserService) getTarget(ctx context.Context, id uint64) (*model.User, error) {
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ensureNotLastSuperAdmin 在移除/停用超级管理员前确认不会留下零个可用超管。
func (s *UserService) ensureNotLastSuperAdmin(ctx context.Context) error {
	count, err := s.users.CountActiveSuperAdmins(ctx)
	if err != nil {
		return err
	}
	if count <= 1 {
		return errcode.ErrLastSuperAdmin
	}
	return nil
}

// canManageUser 判断 actor 是否能管理 target：超管管理所有人，管理员只管理普通用户。
func canManageUser(actorRole, targetRole string) bool {
	switch actorRole {
	case model.RoleSuperAdmin:
		return true
	case model.RoleAdmin:
		return targetRole == model.RoleUser
	default:
		return false
	}
}

// normalizeUserFilter 校验并收敛分页与筛选参数。
func normalizeUserFilter(filter model.UserListFilter) (model.UserListFilter, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Size <= 0 {
		filter.Size = 20
	}
	if filter.Size > 100 {
		filter.Size = 100
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Role != "" && !model.IsValidRole(filter.Role) {
		return filter, errcode.ErrInvalidRole
	}
	if filter.Status != nil && *filter.Status != model.UserStatusActive && *filter.Status != model.UserStatusDisabled {
		return filter, errcode.ErrBadRequest.WithMsg("状态只能是 0 或 1")
	}
	return filter, nil
}
