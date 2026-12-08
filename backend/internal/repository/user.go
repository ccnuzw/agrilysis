package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
)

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
// 用户名重复时返回 ErrConflict（唯一索引兜底），由 service 翻成「用户名已被占用」。
func (r *UserRepo) Create(ctx context.Context, u *model.User) error {
	err := r.db.Gorm().WithContext(ctx).Create(u).Error
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.ErrConflict
	}
	return fmt.Errorf("创建用户失败: %w", err)
}

// GetByUsername 按登录名查用户；不存在返回 ErrUserNotFound。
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

// GetByID 按主键查用户；不存在返回 ErrUserNotFound。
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

// TouchLogin 刷新最后登录时间。登录成功后调用，失败不影响登录结果本身。
func (r *UserRepo) TouchLogin(ctx context.Context, id uint64, at time.Time) error {
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Where("id = ?", id).Update("last_login_at", at).Error
	if err != nil {
		return fmt.Errorf("更新最后登录时间失败: %w", err)
	}
	return nil
}
