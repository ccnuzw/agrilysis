package middleware

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/model"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
)

// auditFailureTimeout 是失败审计写入的上限，避免拖住请求收尾。
const auditFailureTimeout = 3 * time.Second

// AuditRecorder 是非事务审计写入能力。
type AuditRecorder interface {
	// Write 写入一条审计记录。
	Write(ctx context.Context, entry *model.AuditLog) error
}

// AuditFailure 在鉴权后的请求返回 4xx/5xx 时补记失败事件。
//
// 成功事件由业务 service 在事务内写；这里只处理失败/拒绝，避免一条操作两条记录。
func AuditFailure(recorder AuditRecorder) gin.HandlerFunc {
	if recorder == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		c.Next()
		if c.Writer.Status() < 400 && c.GetInt(reqctx.BizCode) == 0 {
			return
		}
		actorID := c.GetUint64(reqctx.UserID)
		if actorID == 0 {
			return
		}
		action, ok := model.AuditActionForRoute(c.Request.Method, c.FullPath())
		if !ok {
			return
		}
		entry := failureEntry(c, actorID, action)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), auditFailureTimeout)
		defer cancel()
		if err := recorder.Write(ctx, entry); err != nil {
			slog.Error("写入失败审计失败", "request_id", entry.RequestID, "action", entry.Action, "err", err.Error())
		}
	}
}

// failureEntry 构造失败事件；目标 ID 能从路径安全解析时填，否则为 0。
func failureEntry(c *gin.Context, actorID uint64, action string) *model.AuditLog {
	spec, _ := model.AuditSpec(action)
	detail, _ := json.Marshal(map[string]any{
		"method": c.Request.Method,
		"path":   c.Request.URL.Path,
		"status": c.Writer.Status(),
	})
	return &model.AuditLog{
		ActorID:    actorID,
		ActorName:  c.GetString(reqctx.Username),
		ActorRole:  c.GetString(reqctx.Role),
		Module:     spec.Module,
		Action:     action,
		Severity:   spec.Severity,
		TargetType: spec.TargetType,
		TargetID:   failureTargetID(c, spec.TargetType),
		TargetName: "",
		Result:     model.AuditResultFailure,
		ErrorCode:  c.GetInt(reqctx.BizCode),
		ErrorMsg:   c.GetString(reqctx.BizMsg),
		IP:         c.ClientIP(),
		UserAgent:  c.GetHeader("User-Agent"),
		RequestID:  c.GetString(reqctx.RequestID),
		Detail:     string(detail),
		Before:     "null",
		After:      "null",
	}
}

// failureTargetID 按目标类型从路径参数取 ID。
func failureTargetID(c *gin.Context, targetType string) uint64 {
	var raw string
	switch targetType {
	case model.AuditTargetUser, model.AuditTargetProvider:
		raw = c.Param("id")
	case model.AuditTargetModel:
		raw = c.Param("modelID")
	default:
		return 0
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0
	}
	return value
}
