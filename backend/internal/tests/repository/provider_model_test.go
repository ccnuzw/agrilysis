// Package repository_test 用真实 PostgreSQL 覆盖 模型目录与用户偏好的一致性规则。
package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/repository"
)

// openModelTestDB 连测试库并清空相关表；未配置 TEST_DATABASE_DSN 时跳过。
func openModelTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("未配置测试库")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatalf("连接测试库失败: %v", err)
	}
	if err := db.Exec("TRUNCATE user_model_preferences, provider_models, model_providers, users RESTART IDENTITY CASCADE").Error; err != nil {
		t.Fatalf("清空测试表失败: %v", err)
	}
	return db
}

func boolPtr(value bool) *bool {
	return &value
}

// TestProviderModelSyncKeepsEnabledAndDeletesMissing 覆盖同步的新增、更新、删除与开关保留。
func TestProviderModelSyncKeepsEnabledAndDeletesMissing(t *testing.T) {
	db := openModelTestDB(t)
	ctx := context.Background()
	providers := repository.NewModelProviderRepo(repository.NewDB(db))
	models := repository.NewProviderModelRepo(repository.NewDB(db))

	provider := &model.Provider{Name: "stub", Protocol: "openai", BaseURL: "https://example.com", Enabled: true}
	if err := providers.Create(ctx, provider, nil); err != nil {
		t.Fatalf("创建供应商失败: %v", err)
	}

	remote := []model.ProviderModel{{
		ModelID:          "gpt-4o",
		DisplayName:      "GPT-4o",
		ModelType:        model.ModelTypeChat,
		InputModalities:  []string{"text"},
		OutputModalities: []string{"text"},
		SupportsVision:   boolPtr(true),
		MetadataSource:   model.MetadataSourceBuiltin,
		Metadata:         map[string]any{"id": "gpt-4o"},
	}}
	result, err := models.Sync(ctx, provider.ID, remote, time.Now(), nil)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	if result.Added != 1 || result.Updated != 0 || result.Deleted != 0 {
		t.Fatalf("首次同步结果不对: %+v", result)
	}
	item, err := models.GetByProviderAndModelID(ctx, provider.ID, "gpt-4o")
	if err != nil {
		t.Fatalf("查询模型失败: %v", err)
	}
	if item.Enabled {
		t.Error("新模型应默认停用")
	}
	if item.InputModalities[0] != "text" || item.Metadata["id"] != "gpt-4o" {
		t.Errorf("JSONB 字段未正确落库: %+v", item)
	}

	if err := models.SetEnabled(ctx, provider.ID, item.ID, true, nil); err != nil {
		t.Fatalf("开放模型失败: %v", err)
	}
	result, err = models.Sync(ctx, provider.ID, remote, time.Now(), nil)
	if err != nil {
		t.Fatalf("第二次同步失败: %v", err)
	}
	if result.Updated != 1 {
		t.Fatalf("第二次同步应更新 1 个，实际 %+v", result)
	}
	item, err = models.GetByProviderAndModelID(ctx, provider.ID, "gpt-4o")
	if err != nil {
		t.Fatalf("再次查询模型失败: %v", err)
	}
	if !item.Enabled {
		t.Error("同步不应重置已有模型的开关")
	}

	result, err = models.Sync(ctx, provider.ID, nil, time.Now(), nil)
	if err != nil {
		t.Fatalf("第三次同步失败: %v", err)
	}
	if result.Deleted != 1 {
		t.Fatalf("应删除 1 个下架模型，实际 %+v", result)
	}
}

// TestProviderModelListOptionsOnlyReturnsEnabled 覆盖用户可选模型只包含已开放模型。
func TestProviderModelListOptionsOnlyReturnsEnabled(t *testing.T) {
	db := openModelTestDB(t)
	ctx := context.Background()
	providers := repository.NewModelProviderRepo(repository.NewDB(db))
	models := repository.NewProviderModelRepo(repository.NewDB(db))

	provider := &model.Provider{Name: "stub", Protocol: "openai", BaseURL: "https://example.com", Enabled: true}
	if err := providers.Create(ctx, provider, nil); err != nil {
		t.Fatalf("创建供应商失败: %v", err)
	}
	item := &model.ProviderModel{
		ProviderID: provider.ID, ModelID: "gpt-4o", DisplayName: "GPT-4o",
		ModelType: model.ModelTypeChat, InputModalities: []string{"text"},
		OutputModalities: []string{"text"}, MetadataSource: model.MetadataSourceBuiltin,
		Metadata: map[string]any{}, Enabled: true,
	}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("创建模型失败: %v", err)
	}
	options, err := models.ListOptions(ctx, model.ModelCategoryText)
	if err != nil {
		t.Fatalf("查询可选模型失败: %v", err)
	}
	if len(options) != 1 || options[0].ModelID != "gpt-4o" {
		t.Errorf("可选模型不对: %+v", options)
	}
}

// TestUserModelPreferenceUpsertAndDelete 覆盖偏好保存、更新与删除。
func TestUserModelPreferenceUpsertAndDelete(t *testing.T) {
	db := openModelTestDB(t)
	ctx := context.Background()
	users := repository.NewUserRepo(repository.NewDB(db))
	prefs := repository.NewUserModelPreferenceRepo(repository.NewDB(db))

	user := &model.User{Username: "alice", PasswordHash: "hash", Status: model.UserStatusActive}
	if err := users.Create(ctx, user, nil, false); err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	pref := &model.UserModelPreference{
		UserID: user.ID, Category: model.ModelCategoryText,
		ProviderID: 1, ModelID: "gpt-4o", UpdatedAt: time.Now(),
	}
	if err := prefs.Upsert(ctx, pref); err != nil {
		t.Fatalf("保存偏好失败: %v", err)
	}
	got, err := prefs.Get(ctx, user.ID, model.ModelCategoryText)
	if err != nil {
		t.Fatalf("读取偏好失败: %v", err)
	}
	if got.ModelID != "gpt-4o" {
		t.Errorf("偏好模型不对: %q", got.ModelID)
	}

	pref.ModelID = "gpt-4o-mini"
	if err := prefs.Upsert(ctx, pref); err != nil {
		t.Fatalf("更新偏好失败: %v", err)
	}
	got, err = prefs.Get(ctx, user.ID, model.ModelCategoryText)
	if err != nil {
		t.Fatalf("再次读取偏好失败: %v", err)
	}
	if got.ModelID != "gpt-4o-mini" {
		t.Errorf("偏好模型应更新为 gpt-4o-mini，实际 %q", got.ModelID)
	}

	if err := prefs.Delete(ctx, user.ID, model.ModelCategoryText); err != nil {
		t.Fatalf("删除偏好失败: %v", err)
	}
	if _, err := prefs.Get(ctx, user.ID, model.ModelCategoryText); err == nil {
		t.Error("删除后不应再读到偏好")
	}
}

// TestModelProviderCreateKeepsDisabled 覆盖「新增时选择停用」不会被 GORM 默认值覆盖。
func TestModelProviderCreateKeepsDisabled(t *testing.T) {
	db := openModelTestDB(t)
	ctx := context.Background()
	providers := repository.NewModelProviderRepo(repository.NewDB(db))

	provider := &model.Provider{Name: "disabled", Protocol: "openai", BaseURL: "https://example.com", Enabled: false}
	if err := providers.Create(ctx, provider, nil); err != nil {
		t.Fatalf("创建供应商失败: %v", err)
	}
	got, err := providers.GetByID(ctx, provider.ID)
	if err != nil {
		t.Fatalf("读取供应商失败: %v", err)
	}
	if got.Enabled {
		t.Error("新增时选择停用，落库却被改成启用")
	}
}
