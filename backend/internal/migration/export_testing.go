package migration

import "io/fs"

// FileView 是 migrationFile 的只读视图，供 internal/tests/migration 断言。
//
// migrationFile 的字段不导出，外部测试包看不到；与其为了测试把它们公开成业务契约，
// 不如在这里开一个只给测试用的视图（T3）。
type FileView struct {
	// Name 是迁移文件名。
	Name string
	// Content 是 SQL 原文。
	Content string
	// Checksum 是内容 sha256。
	Checksum string
	// NoTx 为真表示不包事务。
	NoTx bool
}

// ExportLoadFiles 暴露 loadFiles，供 internal/tests/migration 校验文件名规则、排序与 checksum。
//
// 业务代码不得引用本文件里的符号。
func ExportLoadFiles(fsys fs.FS) ([]FileView, error) {
	files, err := loadFiles(fsys)
	if err != nil {
		return nil, err
	}
	views := make([]FileView, 0, len(files))
	for _, f := range files {
		views = append(views, FileView{Name: f.name, Content: f.content, Checksum: f.checksum, NoTx: f.noTx})
	}
	return views, nil
}
