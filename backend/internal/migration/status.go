package migration

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// FileStatus 是一个迁移文件的执行状态，供 `migrate status` 和运维排查使用。
type FileStatus struct {
	// Filename 是迁移文件名。
	Filename string `json:"filename"`
	// Applied 为真表示已执行过。
	Applied bool `json:"applied"`
	// AppliedAt 是执行时间。
	AppliedAt time.Time `json:"applied_at,omitempty"`
	// AppVersion 是执行它的程序版本。
	AppVersion string `json:"app_version,omitempty"`
	// DurationMs 是执行耗时。
	DurationMs int64 `json:"duration_ms,omitempty"`
	// Modified 为真表示已执行，但文件内容和执行时不一样（有人改了已发布的迁移）。
	Modified bool `json:"modified"`
	// Unknown 为真表示库里有记录、程序里没这个文件（库比程序新）。
	Unknown bool `json:"unknown"`
}

// Status 列出每个迁移文件的执行状态。只读：不建表、不加锁，随时可以对着生产库跑。
func Status(ctx context.Context, db *gorm.DB, opts Options) ([]FileStatus, error) {
	opts = withDefaults(opts)
	files, err := loadFiles(opts.FS)
	if err != nil {
		return nil, err
	}
	conn, err := singleConn(ctx, db)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	applied, err := loadAppliedIfExists(ctx, conn)
	if err != nil {
		return nil, err
	}
	return buildStatus(files, applied), nil
}

// loadAppliedIfExists 在记录表还不存在时返回空表，而不是报错 ——
// 全新的库第一次查 status 应该显示「全部未执行」。
func loadAppliedIfExists(ctx context.Context, conn *sql.Conn) (map[string]appliedRecord, error) {
	var exists bool
	if err := conn.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", recordTable).Scan(&exists); err != nil {
		return nil, fmt.Errorf("检查 %s 是否存在失败: %w", recordTable, err)
	}
	if !exists {
		return map[string]appliedRecord{}, nil
	}
	return loadApplied(ctx, conn)
}

func buildStatus(files []migrationFile, applied map[string]appliedRecord) []FileStatus {
	known := make(map[string]bool, len(files))
	out := make([]FileStatus, 0, len(files)+len(applied))
	for _, f := range files {
		known[f.name] = true
		st := FileStatus{Filename: f.name}
		if r, ok := applied[f.name]; ok {
			st.Applied = true
			st.AppliedAt = r.appliedAt
			st.AppVersion = r.appVersion
			st.DurationMs = r.durationMs
			st.Modified = r.checksum != f.checksum
		}
		out = append(out, st)
	}
	for _, name := range sortedNames(applied) {
		if known[name] {
			continue
		}
		r := applied[name]
		out = append(out, FileStatus{
			Filename:   name,
			Applied:    true,
			AppliedAt:  r.appliedAt,
			AppVersion: r.appVersion,
			DurationMs: r.durationMs,
			Unknown:    true,
		})
	}
	return out
}
