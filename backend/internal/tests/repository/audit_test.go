// Package repository_test 用真实 PostgreSQL 覆盖审计仓储的关键一致性规则。
package repository_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/repository"
)

// TestAuditCreateAndGet 覆盖插入、ID 回填与详情读取。
func TestAuditCreateAndGet(t *testing.T) {
	repo, ctx, now := setupAuditTest(t)
	entry := sampleAudit(now)

	if err := repo.Create(ctx, entry); err != nil {
		t.Fatalf("插入审计失败: %v", err)
	}
	if entry.ID == 0 {
		t.Fatal("插入后应回填 ID")
	}

	got, err := repo.GetByID(ctx, entry.ID)
	if err != nil {
		t.Fatalf("读取审计失败: %v", err)
	}
	if got.ActorName != "zhang" || got.TargetName != "lisi" || got.Action != model.AuditUserRoleChange {
		t.Fatalf("详情字段不对: %+v", got)
	}
	if got.Before != `{"role": "user"}` && got.Before != `{"role":"user"}` {
		t.Errorf("before 未落库: %s", got.Before)
	}
	if len([]rune(got.UserAgent)) != 512 {
		t.Errorf("UA 应截断到 512 字符，实际 %d", len([]rune(got.UserAgent)))
	}
}

// TestAuditDedupAndQueries 覆盖 request_id+action 去重、筛选、目标查询与导出查询。
func TestAuditDedupAndQueries(t *testing.T) {
	repo, ctx, now := setupAuditTest(t)
	entry := sampleAudit(now)
	if err := repo.Create(ctx, entry); err != nil {
		t.Fatalf("插入审计失败: %v", err)
	}

	// 同一 request_id + action 再插一次应被唯一索引忽略。
	dup := *entry
	dup.ID = 0
	dup.CreatedAt = now.Add(time.Second)
	if err := repo.Create(ctx, &dup); err != nil {
		t.Fatalf("重复插入不该返回错误: %v", err)
	}
	if _, total, err := repo.ListByTarget(ctx, 12, 1, 20); err != nil || total != 1 {
		t.Fatalf("重复插入后目标记录应为 1，实际 total=%d err=%v", total, err)
	}

	items, total, err := repo.List(ctx, model.AuditFilter{
		From:   now.Add(-time.Hour),
		To:     now.Add(time.Hour),
		Module: model.AuditModuleUser,
		Action: model.AuditUserRoleChange,
		Result: model.AuditResultSuccess,
		Page:   1,
		Size:   20,
	})
	if err != nil {
		t.Fatalf("筛选失败: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("筛选结果应为 1，实际 total=%d len=%d", total, len(items))
	}

	byTarget, total, err := repo.ListByTarget(ctx, 12, 1, 20)
	if err != nil || total != 1 || len(byTarget) != 1 {
		t.Fatalf("按目标查询失败: total=%d len=%d err=%v", total, len(byTarget), err)
	}

	exported, err := repo.ListForExport(ctx, model.AuditFilter{Module: model.AuditModuleUser}, 5001)
	if err != nil {
		t.Fatalf("导出查询失败: %v", err)
	}
	if len(exported) != 1 {
		t.Fatalf("导出应返回 1 条，实际 %d", len(exported))
	}
}

// TestAuditCreateNormalizesDefaults 覆盖调用方漏填时由仓储补默认元数据。
func TestAuditCreateNormalizesDefaults(t *testing.T) {
	repo, ctx, _ := setupAuditTest(t)
	entry := &model.AuditLog{
		CreatedAt: time.Now(),
		Action:    model.AuditUserStatusChange,
		TargetID:  7,
	}
	if err := repo.Create(ctx, entry); err != nil {
		t.Fatalf("插入审计失败: %v", err)
	}
	got, err := repo.GetByID(ctx, entry.ID)
	if err != nil {
		t.Fatalf("读取审计失败: %v", err)
	}
	if got.Module != model.AuditModuleUser || got.Severity != model.AuditSeverityWarning {
		t.Errorf("默认模块/严重级不对: %+v", got)
	}
	if got.Result != model.AuditResultSuccess || got.Detail == "" {
		t.Errorf("默认结果/摘要不对: %+v", got)
	}
}

// setupAuditTest 连测试库并清空 audit_logs。
func setupAuditTest(t *testing.T) (*repository.AuditRepo, context.Context, time.Time) {
	t.Helper()
	db := openModelTestDB(t)
	if err := db.Exec("TRUNCATE audit_logs RESTART IDENTITY").Error; err != nil {
		t.Fatalf("清空 audit_logs 失败: %v", err)
	}
	return repository.NewAuditRepo(repository.NewDB(db)), context.Background(), time.Now().Add(-time.Minute)
}

// sampleAudit 返回一条用于查询测试的事件。
func sampleAudit(now time.Time) *model.AuditLog {
	return &model.AuditLog{
		CreatedAt:  now,
		ActorID:    3,
		ActorName:  "zhang",
		ActorRole:  model.RoleSuperAdmin,
		Module:     model.AuditModuleUser,
		Action:     model.AuditUserRoleChange,
		Severity:   model.AuditSeverityCritical,
		TargetType: model.AuditTargetUser,
		TargetID:   12,
		TargetName: "lisi",
		Result:     model.AuditResultSuccess,
		IP:         "10.0.0.8",
		UserAgent:  strings.Repeat("a", 600),
		RequestID:  "req-1",
		Detail:     `{"reason":"promotion"}`,
		Before:     `{"role":"user"}`,
		After:      `{"role":"admin"}`,
	}
}
