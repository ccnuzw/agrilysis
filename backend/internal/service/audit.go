package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
)

const (
	// auditDefaultWindow 是未传时间时的默认查询窗口。
	auditDefaultWindow = 7 * 24 * time.Hour
	// auditMaxWindow 是单次查询的最大时间跨度。
	auditMaxWindow = 90 * 24 * time.Hour
	// auditExportLimit 是单次导出的最大条数。
	auditExportLimit = 5000
	// auditWriteTimeout 是失败/登录等非事务审计写入的上限。
	auditWriteTimeout = 3 * time.Second
)

// AuditRepository 是审计查询与写入的数据能力。
type AuditRepository interface {
	// Create 插入一条审计记录。
	Create(ctx context.Context, entry *model.AuditLog) error
	// List 按条件分页查询。
	List(ctx context.Context, filter model.AuditFilter) ([]model.AuditLog, int64, error)
	// GetByID 按主键查询。
	GetByID(ctx context.Context, id uint64) (*model.AuditLog, error)
	// ListForExport 按条件取导出数据。
	ListForExport(ctx context.Context, filter model.AuditFilter, limit int) ([]model.AuditLog, error)
}

// AuditWriter 是非事务审计写入能力。
type AuditWriter interface {
	// Write 写入一条审计记录。
	Write(ctx context.Context, entry *model.AuditLog) error
}

// AuditPage 是审计分页结果。
type AuditPage struct {
	// Items 是当前页。
	Items []model.AuditView `json:"items"`
	// Total 是总条数。
	Total int64 `json:"total"`
	// Page 是当前页码。
	Page int `json:"page"`
	// Size 是每页条数。
	Size int `json:"size"`
}

// AuditExportResult 是导出结果。
type AuditExportResult struct {
	// Filename 是建议文件名。
	Filename string `json:"filename"`
	// Rows 是导出行数。
	Rows int `json:"rows"`
	// Content 是 CSV 文本（含 UTF-8 BOM）。
	Content string `json:"content"`
}

// AuditService 负责审计查询、meta 与导出。
type AuditService struct {
	repo AuditRepository
}

// NewAuditService 构造审计服务。
func NewAuditService(repo AuditRepository) *AuditService {
	return &AuditService{repo: repo}
}

// Write 实现 AuditWriter，供登录等非事务路径写入。
func (s *AuditService) Write(ctx context.Context, entry *model.AuditLog) error {
	return s.repo.Create(ctx, entry)
}

// List 分页查询审计事件。
func (s *AuditService) List(ctx context.Context, filter model.AuditFilter) (*AuditPage, error) {
	normalized, err := normalizeAuditFilter(filter, time.Now())
	if err != nil {
		return nil, err
	}
	items, total, err := s.repo.List(ctx, normalized)
	if err != nil {
		return nil, err
	}
	views := make([]model.AuditView, 0, len(items))
	for _, item := range items {
		views = append(views, toAuditView(item))
	}
	return &AuditPage{Items: views, Total: total, Page: normalized.Page, Size: normalized.Size}, nil
}

// Get 返回单条事件详情。
func (s *AuditService) Get(ctx context.Context, id uint64) (*model.AuditDetailView, error) {
	entry, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	view := toAuditDetailView(*entry)
	return &view, nil
}

// Meta 返回模块与动作目录。
func (s *AuditService) Meta() *model.AuditMeta {
	return &model.AuditMeta{
		Modules: model.AuditModuleList(),
		Actions: model.AuditActions(),
	}
}

// Export 生成 CSV 并写一条 audit.export；审计写失败则不返回内容。
func (s *AuditService) Export(ctx context.Context, actor Actor, filter model.AuditFilter) (*AuditExportResult, error) {
	normalized, err := normalizeAuditFilter(filter, time.Now())
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListForExport(ctx, normalized, auditExportLimit+1)
	if err != nil {
		return nil, err
	}
	if len(rows) > auditExportLimit {
		return nil, errcode.ErrAuditExportTooLarge
	}
	content, err := renderAuditCSV(rows)
	if err != nil {
		return nil, errcode.ErrInternal.WithCause(err)
	}

	entry := newAudit(actor, model.AuditAuditExport).
		Target(model.AuditTargetAudit, 0, "操作审计").
		WithDetail(map[string]any{
			"rows":   len(rows),
			"actor":  normalized.Actor,
			"module": normalized.Module,
			"action": normalized.Action,
			"result": normalized.Result,
			"from":   normalized.From.Format(time.RFC3339),
			"to":     normalized.To.Format(time.RFC3339),
		}).Build()
	if err := s.repo.Create(ctx, entry); err != nil {
		return nil, errcode.ErrDependencyUnavailable.WithCause(err)
	}
	return &AuditExportResult{
		Filename: "audit-" + time.Now().Format("20060102-150405") + ".csv",
		Rows:     len(rows),
		Content:  content,
	}, nil
}

// normalizeAuditFilter 校验时间、筛选值与分页，并补默认窗口。
func normalizeAuditFilter(filter model.AuditFilter, now time.Time) (model.AuditFilter, error) {
	filter, err := normalizeAuditWindow(filter, now)
	if err != nil {
		return filter, err
	}
	filter.Actor = strings.TrimSpace(filter.Actor)
	filter.Query = strings.TrimSpace(filter.Query)
	if err := validateAuditValues(filter); err != nil {
		return filter, err
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Page > model.MaxAuditPage {
		filter.Page = model.MaxAuditPage
	}
	if filter.Size <= 0 {
		filter.Size = 20
	}
	if filter.Size > 100 {
		filter.Size = 100
	}
	return filter, nil
}

// normalizeAuditWindow 补默认时间窗口并校验跨度。
func normalizeAuditWindow(filter model.AuditFilter, now time.Time) (model.AuditFilter, error) {
	if filter.To.IsZero() {
		filter.To = now
	}
	if filter.From.IsZero() {
		filter.From = filter.To.Add(-auditDefaultWindow)
	}
	if filter.From.After(filter.To) {
		return filter, errcode.ErrBadRequest.WithMsg("开始时间不能晚于结束时间")
	}
	if filter.To.Sub(filter.From) > auditMaxWindow {
		return filter, errcode.ErrAuditRangeTooLarge
	}
	return filter, nil
}

// validateAuditValues 校验筛选枚举与关键词长度。
func validateAuditValues(filter model.AuditFilter) error {
	if len([]rune(filter.Actor)) > 64 || len([]rune(filter.Query)) > 64 {
		return errcode.ErrBadRequest.WithMsg("关键词不能超过 64 个字符")
	}
	if filter.Module != "" && !validAuditModule(filter.Module) {
		return errcode.ErrBadRequest.WithMsg("未知的审计模块")
	}
	if filter.Action != "" {
		spec, ok := model.AuditSpec(filter.Action)
		if !ok {
			return errcode.ErrBadRequest.WithMsg("未知的审计动作")
		}
		if filter.Module != "" && spec.Module != filter.Module {
			return errcode.ErrBadRequest.WithMsg("动作不属于所选模块")
		}
	}
	if filter.Result != "" && filter.Result != model.AuditResultSuccess && filter.Result != model.AuditResultFailure {
		return errcode.ErrBadRequest.WithMsg("结果只能是 success 或 failure")
	}
	if filter.Severity != "" && !validAuditSeverity(filter.Severity) {
		return errcode.ErrBadRequest.WithMsg("未知的严重级")
	}
	if filter.TargetType != "" && !validAuditTargetType(filter.TargetType) {
		return errcode.ErrBadRequest.WithMsg("未知的目标类型")
	}
	return nil
}

func validAuditModule(value string) bool {
	for _, item := range model.AuditModuleList() {
		if item.Key == value {
			return true
		}
	}
	return false
}

func validAuditSeverity(value string) bool {
	return value == model.AuditSeverityInfo || value == model.AuditSeverityWarning || value == model.AuditSeverityCritical
}

func validAuditTargetType(value string) bool {
	switch value {
	case model.AuditTargetUser, model.AuditTargetProvider, model.AuditTargetModel,
		model.AuditTargetSetting, model.AuditTargetAudit:
		return true
	default:
		return false
	}
}

func toAuditView(entry model.AuditLog) model.AuditView {
	return model.AuditView{
		ID:         entry.ID,
		CreatedAt:  entry.CreatedAt,
		ActorID:    entry.ActorID,
		ActorName:  entry.ActorName,
		ActorRole:  entry.ActorRole,
		Module:     entry.Module,
		Action:     entry.Action,
		Severity:   entry.Severity,
		TargetType: entry.TargetType,
		TargetID:   entry.TargetID,
		TargetName: entry.TargetName,
		Result:     entry.Result,
		ErrorCode:  entry.ErrorCode,
		IP:         entry.IP,
		RequestID:  entry.RequestID,
	}
}

func toAuditDetailView(entry model.AuditLog) model.AuditDetailView {
	return model.AuditDetailView{
		AuditView: toAuditView(entry),
		UserAgent: entry.UserAgent,
		ErrorMsg:  entry.ErrorMsg,
		Detail:    parseAuditJSON(entry.Detail),
		Before:    parseAuditJSON(entry.Before),
		After:     parseAuditJSON(entry.After),
	}
}

func parseAuditJSON(raw string) map[string]any {
	if raw == "" || raw == "null" {
		return nil
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil
	}
	return value
}

func renderAuditCSV(rows []model.AuditLog) (string, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	writer := csv.NewWriter(&buf)
	header := []string{"时间", "操作者", "角色", "模块", "动作", "对象类型", "对象", "结果", "错误码", "IP", "request_id", "变更前", "变更后", "摘要"}
	if err := writer.Write(header); err != nil {
		return "", err
	}
	for _, row := range rows {
		action := row.Action
		if spec, ok := model.AuditSpec(row.Action); ok {
			action = spec.Label
		}
		result := "失败"
		if row.Result == model.AuditResultSuccess {
			result = "成功"
		}
		if err := writer.Write([]string{
			csvSafe(row.CreatedAt.In(time.Local).Format(time.RFC3339)),
			csvSafe(row.ActorName),
			csvSafe(row.ActorRole),
			csvSafe(row.Module),
			csvSafe(action),
			csvSafe(row.TargetType),
			csvSafe(row.TargetName),
			result,
			strconv.Itoa(row.ErrorCode),
			csvSafe(row.IP),
			csvSafe(row.RequestID),
			csvSafe(row.Before),
			csvSafe(row.After),
			csvSafe(row.Detail),
		}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// csvSafe 防止 CSV 公式注入；以 = + - @ 开头，或前置 TAB/CR 可能被表格软件当作公式触发的值，加前导单引号。
func csvSafe(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	default:
		return value
	}
}
