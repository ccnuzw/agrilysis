package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

// migrationFile 是一个待执行的迁移文件。
type migrationFile struct {
	// name 是文件名，同时是执行记录的主键。
	name string
	// content 是 SQL 原文。
	content string
	// checksum 是内容的 sha256，用来发现已发布文件被改过。
	checksum string
	// noTx 为真表示不包事务（CREATE INDEX CONCURRENTLY 等不能进事务）。
	noTx bool
}

// fileNamePattern 是迁移文件名规则：四位编号_小写下划线描述，可带 .notx 后缀。
//
//nolint:gochecknoglobals // 只读正则，编译期确定，没有并发写
var fileNamePattern = regexp.MustCompile(`^[0-9]{4}_[a-z0-9_]+(\.notx)?\.sql$`)

// loadFiles 读取全部迁移文件并按文件名排序；文件名不合规直接报错，不执行任何迁移。
func loadFiles(fsys fs.FS) ([]migrationFile, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, fmt.Errorf("扫描迁移文件失败: %w", err)
	}
	if err := checkNames(names); err != nil {
		return nil, err
	}
	// 文件名以四位编号开头，字典序就是执行顺序。
	sort.Strings(names)

	files := make([]migrationFile, 0, len(names))
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("读取迁移文件 %s 失败: %w", name, err)
		}
		sum := sha256.Sum256(data)
		files = append(files, migrationFile{
			name:     name,
			content:  string(data),
			checksum: hex.EncodeToString(sum[:]),
			noTx:     strings.HasSuffix(name, ".notx.sql"),
		})
	}
	return files, nil
}

// checkNames 校验文件名合规、编号不重复。编号重复意味着两个分支各写了一个迁移，
// 执行顺序会随文件名排序变化，必须在启动前拦住。
func checkNames(names []string) error {
	if len(names) == 0 {
		return fmt.Errorf("迁移目录里没有任何 .sql 文件：至少保留基线迁移，否则内嵌空目录没法区分「还没迁移」和「忘了内嵌」")
	}
	seen := make(map[string]string, len(names))
	for _, name := range names {
		if !fileNamePattern.MatchString(name) {
			return fmt.Errorf("迁移文件名 %s 不合规：应为 NNNN_小写下划线描述.sql，不包事务的写成 .notx.sql", name)
		}
		if prev, dup := seen[name[:4]]; dup {
			return fmt.Errorf("迁移文件 %s 与 %s 编号重复", prev, name)
		}
		seen[name[:4]] = name
	}
	return nil
}
