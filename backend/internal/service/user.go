package service

import (
	"context"
	"encoding/json"
	"errors"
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
	// Stats 返回各状态用户数。
	Stats(ctx context.Context) (model.UserStats, error)
	// Create 插入用户；allowBootstrap 为 true 时允许首个用户提升为超管。
	Create(ctx context.Context, u *model.User, audit *model.UserAuditLog, allowBootstrap bool) error
	// SetRole 修改角色并吊销旧令牌；审计同事务。
	SetRole(ctx context.Context, id uint64, role string, audit *model.UserAuditLog) error
	// SetStatus 修改状态；停用时吊销旧令牌；审计同事务。
	SetStatus(ctx context.Context, id uint64, status int16, audit *model.UserAuditLog) error
	// UpdatePassword 写入新密码哈希并设置首登改密标记；审计同事务。
	UpdatePassword(ctx context.Context, id uint64, hash string, at time.Time, mustChange bool, audit *model.UserAuditLog) error
	// IncrementTokenVersion 吊销用户全部令牌；审计同事务。
	IncrementTokenVersion(ctx context.Context, id uint64, audit *model.UserAuditLog) error
	// CountActiveSuperAdmins 统计正常状态下的超级管理员数量。
	CountActiveSuperAdmins(ctx context.Context) (int64, error)
}

// UserAuditRepository 是审计记录的读取能力。
type UserAuditRepository interface {
	// ListByTarget 按目标用户分页查询审计记录。
	ListByTarget(ctx context.Context, userID uint64, page, size int) ([]model.UserAuditLog, int64, error)
}

// RegistrationSettingsRepository 是注册策略的读写能力。
type RegistrationSettingsRepository interface {
	// GetRegistrationMode 返回 closed / open / review。
	GetRegistrationMode(ctx context.Context) (string, error)
	// SetRegistrationMode 写入注册策略并记录审计。
	SetRegistrationMode(ctx context.Context, mode string, actorID uint64, audit *model.UserAuditLog) error
}

// Actor 是执行管理操作的人；IP 只进审计，不参与业务判断。
type Actor struct {
	// ID 是用户 ID。
	ID uint64
	// Name 是用户名快照。
	Name string
	// Role 是当前角色。
	Role string
	// IP 是请求来源。
	IP string
	// RequestID 是请求 ID，用于和应用日志对账。
	RequestID string
	// UserAgent 是请求来源 UA。
	UserAgent string
}

// RequestMeta 是登录/注册等没有鉴权身份时的请求元数据。
type RequestMeta struct {
	// IP 是请求来源。
	IP string
	// UserAgent 是请求来源 UA。
	UserAgent string
	// RequestID 是请求 ID。
	RequestID string
}

// firstActor 取可选参数里的第一个 Actor；没有时返回零值。
func firstActor(actors []Actor) Actor {
	if len(actors) > 0 {
		return actors[0]
	}
	return Actor{}
}

// firstRequestMeta 取可选参数里的第一个 RequestMeta；没有时返回零值。
func firstRequestMeta(metas []RequestMeta) RequestMeta {
	if len(metas) > 0 {
		return metas[0]
	}
	return RequestMeta{}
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

// UserAuditPage 是审计记录分页结果。
type UserAuditPage struct {
	// Items 是当前页审计。
	Items []model.UserAuditView
	// Total 是总条数。
	Total int64
	// Page 是当前页码。
	Page int
	// Size 是每页条数。
	Size int
}

// UserService 负责管理端用户列表、审核、角色、状态与安全操作。
type UserService struct {
	users    UserAdminRepository
	audits   UserAuditRepository
	settings RegistrationSettingsRepository
}

// NewUserService 构造用户管理服务。
func NewUserService(users UserAdminRepository, audits UserAuditRepository, settings RegistrationSettingsRepository) *UserService {
	return &UserService{users: users, audits: audits, settings: settings}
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

// Stats 返回各状态用户数。
func (s *UserService) Stats(ctx context.Context) (model.UserStats, error) {
	return s.users.Stats(ctx)
}

// Get 返回单个用户。
func (s *UserService) Get(ctx context.Context, id uint64) (*model.User, error) {
	return s.getTarget(ctx, id)
}

// Create 由管理员创建账号，返回一次性临时密码。
//
// 管理员只能创建普通用户；超管可创建普通用户或管理员，但不能直接创建超管。
func (s *UserService) Create(ctx context.Context, actor Actor, req model.AdminCreateUserReq) (*model.User, string, error) {
	name := normalizeUsername(req.Username)
	if err := validateUsername(name); err != nil {
		return nil, "", errcode.ErrBadRequest.WithMsg(err.Error())
	}
	mail, err := normalizeEmail(req.Email)
	if err != nil {
		return nil, "", err
	}
	nick, err := normalizeNickname(req.Nickname)
	if err != nil {
		return nil, "", err
	}
	role := req.Role
	if role == "" {
		role = model.RoleUser
	}
	if !model.IsValidRole(role) || role == model.RoleSuperAdmin {
		return nil, "", errcode.ErrInvalidRole.WithMsg("只能创建普通用户或管理员")
	}
	if role == model.RoleAdmin && actor.Role != model.RoleSuperAdmin {
		return nil, "", errcode.ErrForbidden.WithMsg("只有超级管理员能创建管理员")
	}

	tempPassword, err := generateTempPassword()
	if err != nil {
		return nil, "", errcode.ErrInternal.WithCause(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(tempPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", fmt.Errorf("生成密码哈希失败: %w", err)
	}
	u := &model.User{
		Username:           name,
		PasswordHash:       string(hash),
		Nickname:           nick,
		Email:              mail,
		Status:             model.UserStatusActive,
		Role:               role,
		TokenVersion:       1,
		MustChangePassword: true,
	}
	audit := s.auditChange(actor, nil, model.AuditUserCreate, map[string]any{
		"role":                 role,
		"must_change_password": true,
	}, nil, map[string]any{
		"username":             name,
		"role":                 role,
		"email":                mail,
		"must_change_password": true,
	})
	if err := s.users.Create(ctx, u, audit, false); err != nil {
		if errors.Is(err, model.ErrEmailTaken) {
			return nil, "", errcode.ErrEmailTaken
		}
		if errors.Is(err, model.ErrConflict) {
			return nil, "", errcode.ErrUsernameTaken
		}
		return nil, "", err
	}
	return u, tempPassword, nil
}

// Approve 把待审核账号转为正常。
func (s *UserService) Approve(ctx context.Context, actor Actor, targetID uint64) (*model.User, error) {
	target, err := s.pendingTarget(ctx, actor, targetID)
	if err != nil {
		return nil, err
	}
	audit := s.auditChange(actor, target, model.AuditUserApprove, map[string]any{
		"from_status": model.UserStatusPending,
		"to_status":   model.UserStatusActive,
	}, map[string]any{
		"status": model.UserStatusPending,
	}, map[string]any{
		"status": model.UserStatusActive,
	})
	if err := s.users.SetStatus(ctx, targetID, model.UserStatusActive, audit); err != nil {
		return nil, err
	}
	return s.users.GetByID(ctx, targetID)
}

// Reject 把待审核账号置为停用。
func (s *UserService) Reject(ctx context.Context, actor Actor, targetID uint64) (*model.User, error) {
	target, err := s.pendingTarget(ctx, actor, targetID)
	if err != nil {
		return nil, err
	}
	audit := s.auditChange(actor, target, model.AuditUserReject, map[string]any{
		"from_status": model.UserStatusPending,
		"to_status":   model.UserStatusDisabled,
	}, map[string]any{
		"status": model.UserStatusPending,
	}, map[string]any{
		"status": model.UserStatusDisabled,
	})
	if err := s.users.SetStatus(ctx, targetID, model.UserStatusDisabled, audit); err != nil {
		return nil, err
	}
	return s.users.GetByID(ctx, targetID)
}

// SetRole 修改用户角色。
//
// 只有超级管理员能改角色；不能改自己；不能移除最后一个正常状态的超级管理员。
func (s *UserService) SetRole(ctx context.Context, actor Actor, targetID uint64, role string) (*model.User, error) {
	if actor.Role != model.RoleSuperAdmin {
		return nil, errcode.ErrForbidden
	}
	if !model.IsValidRole(role) {
		return nil, errcode.ErrInvalidRole
	}
	if actor.ID == targetID {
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
	audit := s.auditChange(actor, target, model.AuditUserRoleChange, map[string]any{
		"from": target.Role,
		"to":   role,
	}, map[string]any{
		"role": target.Role,
	}, map[string]any{
		"role": role,
	})
	// 1. 改角色后吊销旧令牌，目标用户需重新登录；审计与变更同事务。
	if err := s.users.SetRole(ctx, targetID, role, audit); err != nil {
		return nil, err
	}
	return s.users.GetByID(ctx, targetID)
}

// SetStatus 停用或启用用户。
//
// 管理员只能操作普通用户；超级管理员可操作管理员与普通用户，但不能停用自己或最后一个超级管理员。
func (s *UserService) SetStatus(ctx context.Context, actor Actor, targetID uint64, status int16) (*model.User, error) {
	if status != model.UserStatusActive && status != model.UserStatusDisabled {
		return nil, errcode.ErrBadRequest.WithMsg("状态只能是 0 或 1")
	}
	if actor.ID == targetID {
		return nil, errcode.ErrBadRequest.WithMsg("不能修改自己的状态")
	}
	target, err := s.getTarget(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if !canManageUser(actor.Role, target.Role) {
		return nil, errcode.ErrForbidden
	}
	// 只有把一个仍在使用的超管停用时才需要检查数量；重复停用一个已停用账号不触发。
	if target.Role == model.RoleSuperAdmin && target.Status == model.UserStatusActive && status == model.UserStatusDisabled {
		if err := s.ensureNotLastSuperAdmin(ctx); err != nil {
			return nil, err
		}
	}
	audit := s.auditChange(actor, target, model.AuditUserStatusChange, map[string]any{
		"from": target.Status,
		"to":   status,
	}, map[string]any{
		"status": target.Status,
	}, map[string]any{
		"status": status,
	})
	// 1. 停用后仓库会同事务递增版本，正在使用的令牌下一次请求即失效。
	if err := s.users.SetStatus(ctx, targetID, status, audit); err != nil {
		return nil, err
	}
	return s.users.GetByID(ctx, targetID)
}

// ResetPassword 由管理员生成一次性临时密码，并强制目标用户下次登录改密。
func (s *UserService) ResetPassword(ctx context.Context, actor Actor, targetID uint64) (string, error) {
	if actor.ID == targetID {
		return "", errcode.ErrBadRequest.WithMsg("请通过「修改密码」修改自己的密码")
	}
	target, err := s.getTarget(ctx, targetID)
	if err != nil {
		return "", err
	}
	if !canManageUser(actor.Role, target.Role) {
		return "", errcode.ErrForbidden
	}
	tempPassword, err := generateTempPassword()
	if err != nil {
		return "", errcode.ErrInternal.WithCause(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(tempPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("生成密码哈希失败: %w", err)
	}
	audit := s.auditFor(actor, target, model.AuditUserPasswordReset, map[string]any{
		"must_change_password": true,
	})
	if err := s.users.UpdatePassword(ctx, targetID, string(hash), time.Now(), true, audit); err != nil {
		return "", err
	}
	return tempPassword, nil
}

// ForceLogout 吊销目标用户的全部令牌，不改变账号状态。
func (s *UserService) ForceLogout(ctx context.Context, actor Actor, targetID uint64) error {
	if actor.ID == targetID {
		return errcode.ErrBadRequest.WithMsg("请通过「退出所有设备」退出自己的会话")
	}
	target, err := s.getTarget(ctx, targetID)
	if err != nil {
		return err
	}
	if !canManageUser(actor.Role, target.Role) {
		return errcode.ErrForbidden
	}
	audit := s.auditFor(actor, target, model.AuditUserForceLogout, map[string]any{
		"token_version": "incremented",
	})
	return s.users.IncrementTokenVersion(ctx, targetID, audit)
}

// ListAudit 分页返回某个用户的操作记录。
func (s *UserService) ListAudit(ctx context.Context, targetID uint64, page, size int) (*UserAuditPage, error) {
	if _, err := s.getTarget(ctx, targetID); err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	logs, total, err := s.audits.ListByTarget(ctx, targetID, page, size)
	if err != nil {
		return nil, err
	}
	items := make([]model.UserAuditView, 0, len(logs))
	for _, entry := range logs {
		detail := map[string]any{}
		if entry.Detail != "" {
			_ = json.Unmarshal([]byte(entry.Detail), &detail)
		}
		targetID := entry.TargetID
		if targetID == 0 {
			targetID = entry.TargetUserID
		}
		targetName := entry.TargetName
		if targetName == "" {
			targetName = entry.TargetUsername
		}
		items = append(items, model.UserAuditView{
			ID:             entry.ID,
			ActorID:        entry.ActorID,
			ActorName:      entry.ActorName,
			ActorRole:      entry.ActorRole,
			TargetUserID:   targetID,
			TargetUsername: targetName,
			Module:         entry.Module,
			Action:         entry.Action,
			Severity:       entry.Severity,
			TargetType:     entry.TargetType,
			TargetID:       targetID,
			TargetName:     targetName,
			Result:         entry.Result,
			ErrorCode:      entry.ErrorCode,
			ErrorMsg:       entry.ErrorMsg,
			Detail:         detail,
			IP:             entry.IP,
			UserAgent:      entry.UserAgent,
			RequestID:      entry.RequestID,
			CreatedAt:      entry.CreatedAt,
		})
	}
	return &UserAuditPage{Items: items, Total: total, Page: page, Size: size}, nil
}

// GetRegistrationMode 返回当前注册策略。
func (s *UserService) GetRegistrationMode(ctx context.Context) (string, error) {
	return s.settings.GetRegistrationMode(ctx)
}

// SetRegistrationMode 修改注册策略；只有超级管理员能改。
func (s *UserService) SetRegistrationMode(ctx context.Context, actor Actor, mode string) error {
	if actor.Role != model.RoleSuperAdmin {
		return errcode.ErrForbidden
	}
	if !model.IsValidRegistrationMode(mode) {
		return errcode.ErrBadRequest.WithMsg("注册策略只能是 closed、open 或 review")
	}
	current, err := s.settings.GetRegistrationMode(ctx)
	if err != nil {
		return err
	}
	if current == mode {
		return nil
	}
	audit := s.auditChange(actor, nil, model.AuditRegistrationSetting, map[string]any{
		"from": current,
		"to":   mode,
	}, map[string]any{
		"mode": current,
	}, map[string]any{
		"mode": mode,
	})
	audit.TargetName = "注册策略"
	return s.settings.SetRegistrationMode(ctx, mode, actor.ID, audit)
}

// pendingTarget 校验目标是待审核账号且当前操作者有权审核。
func (s *UserService) pendingTarget(ctx context.Context, actor Actor, targetID uint64) (*model.User, error) {
	target, err := s.getTarget(ctx, targetID)
	if err != nil {
		return nil, err
	}
	if !canManageUser(actor.Role, target.Role) {
		return nil, errcode.ErrForbidden
	}
	if target.Status != model.UserStatusPending {
		return nil, errcode.ErrUserNotPending
	}
	return target, nil
}

// auditFor 组装审计记录；target 为空表示系统设置类动作。
func (s *UserService) auditFor(actor Actor, target *model.User, action string, detail map[string]any) *model.UserAuditLog {
	spec, _ := model.AuditSpec(action)
	entry := &model.UserAuditLog{
		ActorID:    actor.ID,
		ActorName:  actor.Name,
		ActorRole:  actor.Role,
		Module:     spec.Module,
		Action:     action,
		Severity:   spec.Severity,
		TargetType: spec.TargetType,
		Result:     model.AuditResultSuccess,
		Detail:     auditDetail(detail),
		Before:     "null",
		After:      "null",
		IP:         actor.IP,
		UserAgent:  actor.UserAgent,
		RequestID:  actor.RequestID,
	}
	if target != nil {
		entry.TargetID = target.ID
		entry.TargetName = target.Username
		entry.TargetUserID = target.ID
		entry.TargetUsername = target.Username
	} else if spec.TargetType == model.AuditTargetSetting {
		entry.TargetName = "系统设置"
	}
	return entry
}

// auditChange 组装带字段级变更的审计；detail 保留给用户详情旧时间线的摘要。
func (s *UserService) auditChange(
	actor Actor,
	target *model.User,
	action string,
	detail, before, after map[string]any,
) *model.UserAuditLog {
	entry := s.auditFor(actor, target, action, detail)
	if before != nil {
		entry.Before = auditJSON(before)
	}
	if after != nil {
		entry.After = auditJSON(after)
	}
	return entry
}

// getTarget 读取目标用户，不存在统一返回业务错误。
func (s *UserService) getTarget(ctx context.Context, id uint64) (*model.User, error) {
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, errcode.ErrNotFound
		}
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
	if filter.Status != nil && *filter.Status != model.UserStatusActive &&
		*filter.Status != model.UserStatusDisabled && *filter.Status != model.UserStatusPending {
		return filter, errcode.ErrBadRequest.WithMsg("状态只能是 0、1 或 2")
	}
	return filter, nil
}
