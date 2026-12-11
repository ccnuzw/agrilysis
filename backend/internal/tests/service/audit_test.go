// Package service_test 覆盖操作审计的查询校验、视图映射与 CSV 导出。
package service_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/service"
)

// fakeOperationAuditRepo 是审计查询与写入的内存实现。
type fakeOperationAuditRepo struct {
	items      []model.AuditLog
	total      int64
	exportRows []model.AuditLog
	lastFilter model.AuditFilter
	created    []*model.AuditLog
	createErr  error
}

func (f *fakeOperationAuditRepo) Create(_ context.Context, entry *model.AuditLog) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.created = append(f.created, entry)
	return nil
}

func (f *fakeOperationAuditRepo) List(_ context.Context, filter model.AuditFilter) ([]model.AuditLog, int64, error) {
	f.lastFilter = filter
	return f.items, f.total, nil
}

func (f *fakeOperationAuditRepo) GetByID(_ context.Context, id uint64) (*model.AuditLog, error) {
	for i := range f.items {
		if f.items[i].ID == id {
			return &f.items[i], nil
		}
	}
	return nil, model.ErrNotFound
}

func (f *fakeOperationAuditRepo) ListForExport(_ context.Context, filter model.AuditFilter, _ int) ([]model.AuditLog, error) {
	f.lastFilter = filter
	return f.exportRows, nil
}

func TestAuditListDefaultsAndClamps(t *testing.T) {
	repo := &fakeOperationAuditRepo{
		items: []model.AuditLog{{
			ID: 1, Action: model.AuditUserRoleChange, Module: model.AuditModuleUser,
			TargetID: 12, TargetName: "lisi", Result: model.AuditResultSuccess,
			ActorName: "zhang", Severity: model.AuditSeverityCritical,
		}},
		total: 1,
	}
	page, err := service.NewAuditService(repo).List(context.Background(), model.AuditFilter{Page: 0, Size: 1000})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if page.Page != 1 || page.Size != 100 || page.Total != 1 {
		t.Fatalf("分页应收敛为 1/100，实际 %d/%d total=%d", page.Page, page.Size, page.Total)
	}
	if len(page.Items) != 1 || page.Items[0].TargetName != "lisi" {
		t.Fatalf("视图转换不对: %+v", page.Items)
	}
	window := repo.lastFilter.To.Sub(repo.lastFilter.From)
	if window < 6*24*time.Hour || window > 8*24*time.Hour {
		t.Fatalf("默认窗口应接近 7 天，实际 %s", window)
	}

	huge, err := service.NewAuditService(repo).List(context.Background(), model.AuditFilter{Page: math.MaxInt, Size: 100})
	if err != nil {
		t.Fatalf("超大页码不该报错: %v", err)
	}
	if huge.Page != model.MaxAuditPage {
		t.Fatalf("页码应夹紧到 %d，实际 %d", model.MaxAuditPage, huge.Page)
	}
}

func TestAuditFilterValidation(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name   string
		filter model.AuditFilter
		code   int
	}{
		{"开始晚于结束", model.AuditFilter{From: now, To: now.Add(-time.Hour)}, errcode.ErrBadRequest.Code},
		{"跨度超过 90 天", model.AuditFilter{From: now.Add(-91 * 24 * time.Hour), To: now}, errcode.ErrAuditRangeTooLarge.Code},
		{"未知模块", model.AuditFilter{Module: "nope"}, errcode.ErrBadRequest.Code},
		{"未知动作", model.AuditFilter{Action: "user.nope"}, errcode.ErrBadRequest.Code},
		{"动作不属于模块", model.AuditFilter{Module: model.AuditModuleProvider, Action: model.AuditUserRoleChange}, errcode.ErrBadRequest.Code},
		{"非法结果", model.AuditFilter{Result: "ok"}, errcode.ErrBadRequest.Code},
		{"非法严重级", model.AuditFilter{Severity: "high"}, errcode.ErrBadRequest.Code},
		{"非法目标类型", model.AuditFilter{TargetType: "route"}, errcode.ErrBadRequest.Code},
		{"关键词超长", model.AuditFilter{Query: strings.Repeat("x", 65)}, errcode.ErrBadRequest.Code},
	}
	svc := service.NewAuditService(&fakeOperationAuditRepo{})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.List(context.Background(), tc.filter)
			wantCode(t, err, tc.code)
		})
	}
}

func TestAuditGetAndMeta(t *testing.T) {
	repo := &fakeOperationAuditRepo{items: []model.AuditLog{{
		ID: 1, Action: model.AuditUserRoleChange, Module: model.AuditModuleUser,
		Detail: `{"reason":"promotion"}`, Before: `{"role":"user"}`, After: `{"role":"admin"}`,
	}}}
	svc := service.NewAuditService(repo)

	detail, err := svc.Get(context.Background(), 1)
	if err != nil {
		t.Fatalf("读取详情失败: %v", err)
	}
	if detail.Detail["reason"] != "promotion" || detail.Before["role"] != "user" || detail.After["role"] != "admin" {
		t.Fatalf("JSON 字段未解析: %+v", detail)
	}

	meta := svc.Meta()
	if len(meta.Modules) == 0 || len(meta.Actions) == 0 {
		t.Fatalf("meta 目录为空: %+v", meta)
	}
}

func TestAuditExportCSV(t *testing.T) {
	repo := &fakeOperationAuditRepo{exportRows: []model.AuditLog{
		{
			ID: 1, CreatedAt: time.Now(), ActorName: "zhang", ActorRole: model.RoleSuperAdmin,
			Module: model.AuditModuleUser, Action: model.AuditUserRoleChange,
			TargetType: model.AuditTargetUser, TargetName: "=cmd", Result: model.AuditResultSuccess,
			RequestID: "req-1", Detail: `{}`, Before: `null`, After: `null`,
		},
		{
			ID: 2, CreatedAt: time.Now(), ActorName: "zhang", ActorRole: model.RoleSuperAdmin,
			Module: model.AuditModuleUser, Action: model.AuditUserRoleChange,
			TargetType: model.AuditTargetUser, TargetName: "\t=cmd", Result: model.AuditResultSuccess,
			RequestID: "req-2", Detail: `{}`, Before: `null`, After: `null`,
		},
		{
			ID: 3, CreatedAt: time.Now(), ActorName: "zhang", ActorRole: model.RoleSuperAdmin,
			Module: model.AuditModuleUser, Action: model.AuditUserRoleChange,
			TargetType: model.AuditTargetUser, TargetName: "\r=cmd", Result: model.AuditResultSuccess,
			RequestID: "req-3", Detail: `{}`, Before: `null`, After: `null`,
		},
	}}
	svc := service.NewAuditService(repo)
	actor := service.Actor{ID: 3, Name: "zhang", Role: model.RoleSuperAdmin, RequestID: "req-export", UserAgent: "ua-test"}
	result, err := svc.Export(context.Background(), actor, model.AuditFilter{})
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	if result.Rows != 3 || !strings.HasPrefix(result.Content, "\ufeff") {
		t.Fatalf("导出结果不对: rows=%d", result.Rows)
	}
	if !strings.Contains(result.Content, "时间") || !strings.Contains(result.Content, "'=cmd") {
		t.Fatalf("CSV 内容缺少表头或未防公式注入: %s", result.Content)
	}
	if !strings.Contains(result.Content, "'\t=cmd") || !strings.Contains(result.Content, "'\r=cmd") {
		t.Fatalf("CSV 未防 TAB/CR 前置的公式注入: %q", result.Content)
	}
	if len(repo.created) != 1 || repo.created[0].Action != model.AuditAuditExport {
		t.Fatalf("导出应写一条审计: %+v", repo.created)
	}
	if repo.created[0].RequestID != "req-export" || repo.created[0].UserAgent != "ua-test" {
		t.Fatalf("导出审计应带请求元数据: %+v", repo.created[0])
	}
}

func TestAuditExportLimits(t *testing.T) {
	repo := &fakeOperationAuditRepo{exportRows: make([]model.AuditLog, 5001)}
	svc := service.NewAuditService(repo)
	_, err := svc.Export(context.Background(), service.Actor{Name: "zhang"}, model.AuditFilter{})
	wantCode(t, err, errcode.ErrAuditExportTooLarge.Code)

	repo = &fakeOperationAuditRepo{exportRows: make([]model.AuditLog, 1), createErr: errors.New("db down")}
	_, err = service.NewAuditService(repo).Export(context.Background(), service.Actor{Name: "zhang"}, model.AuditFilter{})
	wantCode(t, err, errcode.ErrDependencyUnavailable.Code)
}
