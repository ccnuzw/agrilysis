// Package repository_test 用真实 PostgreSQL 覆盖用户仓储的关键一致性规则。
package repository_test

import (
	"context"
	"os"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/repository"
)

// newRepo 连测试库；未配置 TEST_DATABASE_DSN 时跳过。
func newRepo(t *testing.T) *repository.UserRepo {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("未配置测试库")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	if err := db.Exec("TRUNCATE users RESTART IDENTITY CASCADE").Error; err != nil {
		t.Fatalf("清空 users 失败: %v", err)
	}
	return repository.NewUserRepo(repository.NewDB(db))
}

func TestFirstUserBecomesSuperAdmin(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	first := &model.User{Username: "first", PasswordHash: "hash", Status: model.UserStatusActive}
	if err := repo.Create(ctx, first, nil, true); err != nil {
		t.Fatalf("创建首个用户失败: %v", err)
	}
	if first.Role != model.RoleSuperAdmin {
		t.Errorf("首个用户应为超级管理员，实际 %q", first.Role)
	}

	second := &model.User{Username: "second", PasswordHash: "hash", Status: model.UserStatusActive}
	if err := repo.Create(ctx, second, nil, true); err != nil {
		t.Fatalf("创建第二个用户失败: %v", err)
	}
	if second.Role != model.RoleUser {
		t.Errorf("第二个用户应为普通用户，实际 %q", second.Role)
	}
}

func TestGetAuthStateAndRevoke(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	u := &model.User{Username: "alice", PasswordHash: "hash", Status: model.UserStatusActive}
	if err := repo.Create(ctx, u, nil, true); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	version, role, status, _, err := repo.GetAuthState(ctx, u.ID)
	if err != nil {
		t.Fatalf("读取鉴权状态失败: %v", err)
	}
	if version != 1 || role != model.RoleSuperAdmin || status != model.UserStatusActive {
		t.Fatalf("状态不对: version=%d role=%s status=%d", version, role, status)
	}

	if err := repo.IncrementTokenVersion(ctx, u.ID, nil); err != nil {
		t.Fatalf("递增版本失败: %v", err)
	}
	version, _, _, _, err = repo.GetAuthState(ctx, u.ID)
	if err != nil {
		t.Fatalf("再次读取失败: %v", err)
	}
	if version != 2 {
		t.Errorf("版本应递增到 2，实际 %d", version)
	}
}
