package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
)

// firstUserLockKey 是注册时分配首个超级管理员的 advisory lock 键。
//
// 两个并发注册都读到「0 个用户」时，只有一个能拿到锁并成为超级管理员，
// 另一个在锁释放后重新计数，按普通用户创建。
const firstUserLockKey = 427001

// UserRepo 是用户表的数据访问。
type UserRepo struct {
	db *DB
}

// NewUserRepo 构造用户仓储。
func NewUserRepo(db *DB) *UserRepo {
	return &UserRepo{db: db}
}

// Create 插入一个用户，并把自增主键回填到 u.ID。
//
// 第一个用户（表为空）在事务内提升为 super_admin；已有用户时按传入角色
// （空则 user）创建。用户名重复时返回 ErrConflict，由 service 翻成「用户名已被占用」。
func (r *UserRepo) Create(ctx context.Context, u *model.User) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", firstUserLockKey).Error; err != nil {
			return fmt.Errorf("获取首个用户锁失败: %w", err)
		}
		var count int64
		if err := tx.Model(&model.User{}).Count(&count).Error; err != nil {
			return fmt.Errorf("统计用户数失败: %w", err)
		}
		if count == 0 {
			u.Role = model.RoleSuperAdmin
		} else if u.Role == "" {
			u.Role = model.RoleUser
		}
		return tx.Create(u).Error
	})
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.ErrConflict
	}
	return fmt.Errorf("创建用户失败: %w", err)
}

// GetByUsername 按登录名查用户；不存在返回 ErrNotFound。
func (r *UserRepo) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	var u model.User
	err := r.db.Gorm().WithContext(ctx).Where("username = ?", username).Take(&u).Error
	if err == nil {
		return &u, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("按用户名查用户失败: %w", err)
}

// GetByID 按主键查用户；不存在返回 ErrNotFound。
func (r *UserRepo) GetByID(ctx context.Context, id uint64) (*model.User, error) {
	var u model.User
	err := r.db.Gorm().WithContext(ctx).Where("id = ?", id).Take(&u).Error
	if err == nil {
		return &u, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, model.ErrNotFound
	}
	return nil, fmt.Errorf("按 ID 查用户失败: %w", err)
}

// GetAuthState 返回鉴权中间件需要的轻量状态，避免把整行用户读出来。
func (r *UserRepo) GetAuthState(ctx context.Context, id uint64) (version int64, role string, status int16, err error) {
	var row struct {
		TokenVersion int64
		Role         string
		Status       int16
	}
	err = r.db.Gorm().WithContext(ctx).
		Model(&model.User{}).
		Select("token_version, role, status").
		Where("id = ?", id).
		Take(&row).Error
	if err == nil {
		return row.TokenVersion, row.Role, row.Status, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, "", 0, model.ErrNotFound
	}
	return 0, "", 0, fmt.Errorf("读取鉴权状态失败: %w", err)
}

// TouchLogin 刷新最后登录时间。登录成功后调用，失败不影响登录结果本身。
func (r *UserRepo) TouchLogin(ctx context.Context, id uint64, at time.Time) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("id = ?", id).Update("last_login_at", at).Error
	if err != nil {
		return fmt.Errorf("更新最后登录时间失败: %w", err)
	}
	return nil
}

// UpdateProfile 更新昵称。
func (r *UserRepo) UpdateProfile(ctx context.Context, id uint64, nickname string) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("id = ?", id).Update("nickname", nickname).Error
	if err != nil {
		return fmt.Errorf("更新昵称失败: %w", err)
	}
	return nil
}

// UpdatePassword 写入新密码哈希并递增令牌版本，旧令牌立即失效。
func (r *UserRepo) UpdatePassword(ctx context.Context, id uint64, hash string, at time.Time) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"password_hash":       hash,
			"password_changed_at": at,
			"token_version":       gorm.Expr("token_version + 1"),
		}).Error
	if err != nil {
		return fmt.Errorf("更新密码失败: %w", err)
	}
	return nil
}

// IncrementTokenVersion 吊销该用户的全部令牌。
func (r *UserRepo) IncrementTokenVersion(ctx context.Context, id uint64) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("id = ?", id).
		UpdateColumn("token_version", gorm.Expr("token_version + 1")).Error
	if err != nil {
		return fmt.Errorf("递增令牌版本失败: %w", err)
	}
	return nil
}

// List 按筛选条件分页查询用户，返回当前页与总数。
func (r *UserRepo) List(ctx context.Context, filter model.UserListFilter) ([]model.User, int64, error) {
	query := r.db.Gorm().WithContext(ctx).Model(&model.User{})
	if filter.Query != "" {
		like := "%" + filter.Query + "%"
		query = query.Where("username ILIKE ? OR nickname ILIKE ?", like, like)
	}
	if filter.Role != "" {
		query = query.Where("role = ?", filter.Role)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计用户数失败: %w", err)
	}

	var users []model.User
	err := query.Order("created_at DESC, id DESC").
		Offset((filter.Page - 1) * filter.Size).
		Limit(filter.Size).
		Find(&users).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询用户列表失败: %w", err)
	}
	return users, total, nil
}

// SetStatus 停用或启用用户。
func (r *UserRepo) SetStatus(ctx context.Context, id uint64, status int16) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("id = ?", id).Update("status", status).Error
	if err != nil {
		return fmt.Errorf("更新用户状态失败: %w", err)
	}
	return nil
}

// SetRole 修改用户角色。
func (r *UserRepo) SetRole(ctx context.Context, id uint64, role string) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("id = ?", id).Update("role", role).Error
	if err != nil {
		return fmt.Errorf("更新用户角色失败: %w", err)
	}
	return nil
}

// CountActiveSuperAdmins 统计正常状态下的超级管理员数量，用于保护最后一个超管。
func (r *UserRepo) CountActiveSuperAdmins(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("role = ? AND status = ?", model.RoleSuperAdmin, model.UserStatusActive).
		Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("统计超级管理员失败: %w", err)
	}
	return count, nil
}
