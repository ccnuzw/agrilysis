package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/jackc/pgx/v5/pgconn"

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
// （空则 user）创建。用户名重复返回 ErrConflict，邮箱重复返回 ErrEmailTaken。
// audit 不为空时与创建同事务写入。
func (r *UserRepo) Create(ctx context.Context, u *model.User, audit *model.UserAuditLog, allowBootstrap bool) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := lockFirstUser(tx); err != nil {
			return err
		}
		if err := assignInitialRole(tx, u, allowBootstrap); err != nil {
			return err
		}
		if err := ensureEmailAvailable(tx, u.Email); err != nil {
			return err
		}
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		return insertUserAudit(tx, u, audit)
	})
	if err == nil {
		return nil
	}
	return translateUserUnique(err)
}

// lockFirstUser 用事务级 advisory lock 串行化「首个用户」的计数与创建。
func lockFirstUser(tx *gorm.DB) error {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", firstUserLockKey).Error; err != nil {
		return fmt.Errorf("获取首个用户锁失败: %w", err)
	}
	return nil
}

// assignInitialRole 在允许引导时把空表里的第一个用户提升为超级管理员。
func assignInitialRole(tx *gorm.DB, u *model.User, allowBootstrap bool) error {
	if allowBootstrap {
		var count int64
		if err := tx.Model(&model.User{}).Count(&count).Error; err != nil {
			return fmt.Errorf("统计用户数失败: %w", err)
		}
		if count == 0 {
			u.Role = model.RoleSuperAdmin
		}
	}
	if u.Role == "" {
		u.Role = model.RoleUser
	}
	return nil
}

// ensureEmailAvailable 在插入前检查邮箱占用。
//
// GORM 的 TranslateError 会把唯一冲突折成 ErrDuplicatedKey，拿不到约束名；
// 这里先查一次邮箱占用，保证正常路径能返回「邮箱已被使用」而不是用户名冲突。
func ensureEmailAvailable(tx *gorm.DB, email string) error {
	if email == "" {
		return nil
	}
	var count int64
	if err := tx.Model(&model.User{}).Where("email = ?", email).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return model.ErrEmailTaken
	}
	return nil
}

// insertUserAudit 填充审计目标信息；自助注册没有独立操作者时记账成用户自己。
func insertUserAudit(tx *gorm.DB, u *model.User, audit *model.UserAuditLog) error {
	if audit == nil {
		return nil
	}
	audit.TargetType = model.AuditTargetUser
	audit.TargetID = u.ID
	audit.TargetName = u.Username
	audit.TargetUserID = u.ID
	audit.TargetUsername = u.Username
	if audit.ActorID == 0 {
		audit.ActorID = u.ID
		audit.ActorName = u.Username
	}
	if audit.ActorRole == "" {
		audit.ActorRole = u.Role
	}
	return insertAuditTx(tx, audit)
}

// CountUsers 返回用户总数，用于判断是否处于首次部署。
func (r *UserRepo) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	if err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("统计用户数失败: %w", err)
	}
	return count, nil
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
func (r *UserRepo) GetAuthState(ctx context.Context, id uint64) (version int64, role string, status int16, mustChange bool, err error) {
	var row struct {
		TokenVersion       int64
		Role               string
		Status             int16
		MustChangePassword bool
	}
	err = r.db.Gorm().WithContext(ctx).
		Model(&model.User{}).
		Select("token_version, role, status, must_change_password").
		Where("id = ?", id).
		Take(&row).Error
	if err == nil {
		return row.TokenVersion, row.Role, row.Status, row.MustChangePassword, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, "", 0, false, model.ErrNotFound
	}
	return 0, "", 0, false, fmt.Errorf("读取鉴权状态失败: %w", err)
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

// UpdateProfile 更新昵称与邮箱；邮箱冲突返回 ErrEmailTaken。
func (r *UserRepo) UpdateProfile(ctx context.Context, id uint64, nickname, email string) error {
	return r.db.WithTx(ctx, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.User{}).
			Where("email = ? AND id <> ?", email, id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return model.ErrEmailTaken
		}
		return tx.Model(&model.User{}).Where("id = ?", id).
			Updates(map[string]any{"nickname": nickname, "email": email}).Error
	})
}

// UpdatePassword 写入新密码哈希、递增令牌版本，并按 mustChange 设置首登改密标记。
//
// audit 不为空时与更新同事务写入。
func (r *UserRepo) UpdatePassword(ctx context.Context, id uint64, hash string, at time.Time, mustChange bool, audit *model.UserAuditLog) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", id).
			Updates(map[string]any{
				"password_hash":        hash,
				"password_changed_at":  at,
				"token_version":        gorm.Expr("token_version + 1"),
				"must_change_password": mustChange,
			}).Error; err != nil {
			return err
		}
		return insertAuditTx(tx, audit)
	})
	if err != nil {
		return fmt.Errorf("更新密码失败: %w", err)
	}
	return nil
}

// IncrementTokenVersion 吊销该用户的全部令牌；audit 不为空时同事务写入。
func (r *UserRepo) IncrementTokenVersion(ctx context.Context, id uint64, audit *model.UserAuditLog) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", id).
			UpdateColumn("token_version", gorm.Expr("token_version + 1")).Error; err != nil {
			return err
		}
		return insertAuditTx(tx, audit)
	})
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
		query = query.Where("username ILIKE ? OR nickname ILIKE ? OR email ILIKE ?", like, like, like)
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

// Stats 返回各状态用户数。
func (r *UserRepo) Stats(ctx context.Context) (model.UserStats, error) {
	var rows []struct {
		Status int16
		Count  int64
	}
	err := r.db.Gorm().WithContext(ctx).Model(&model.User{}).
		Select("status, COUNT(*) AS count").Group("status").Scan(&rows).Error
	if err != nil {
		return model.UserStats{}, fmt.Errorf("统计用户状态失败: %w", err)
	}
	var stats model.UserStats
	for _, row := range rows {
		stats.Total += row.Count
		switch row.Status {
		case model.UserStatusActive:
			stats.Active = row.Count
		case model.UserStatusDisabled:
			stats.Disabled = row.Count
		case model.UserStatusPending:
			stats.Pending = row.Count
		}
	}
	return stats, nil
}

// SetStatus 停用或启用用户；停用时吊销旧令牌；audit 不为空时同事务写入。
func (r *UserRepo) SetStatus(ctx context.Context, id uint64, status int16, audit *model.UserAuditLog) error {
	fields := map[string]any{"status": status}
	if status == model.UserStatusDisabled {
		fields["token_version"] = gorm.Expr("token_version + 1")
	}
	return r.updateWithAudit(ctx, id, fields, audit, "更新用户状态失败")
}

// SetRole 修改用户角色并吊销旧令牌；audit 不为空时同事务写入。
func (r *UserRepo) SetRole(ctx context.Context, id uint64, role string, audit *model.UserAuditLog) error {
	fields := map[string]any{
		"role":          role,
		"token_version": gorm.Expr("token_version + 1"),
	}
	return r.updateWithAudit(ctx, id, fields, audit, "更新用户角色失败")
}

// updateWithAudit 在事务里更新字段并写审计。
func (r *UserRepo) updateWithAudit(ctx context.Context, id uint64, fields map[string]any, audit *model.UserAuditLog, label string) error {
	err := r.db.WithTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", id).Updates(fields).Error; err != nil {
			return err
		}
		return insertAuditTx(tx, audit)
	})
	if err != nil {
		return fmt.Errorf("%s: %w", label, err)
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

// translateUserUnique 把用户表的唯一冲突翻译成业务哨兵。
func translateUserUnique(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if pgErr.ConstraintName == "uniq_users_email" {
			return model.ErrEmailTaken
		}
		return model.ErrConflict
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.ErrConflict
	}
	return err
}
