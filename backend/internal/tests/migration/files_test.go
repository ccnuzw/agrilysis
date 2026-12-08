// Package migration_test 是迁移器的外部测试包（T2/T3）：只碰迁移文件名规则、排序与 checksum，
// 不连数据库——连库的部分由 CI 的「迁移可执行且幂等」一步真跑。
package migration_test

import (
	"testing"
	"testing/fstest"

	"github.com/ccnuzw/agrilysis/internal/migration"
	"github.com/ccnuzw/agrilysis/migrations"
)

func TestLoadFilesOrdersByName(t *testing.T) {
	fsys := fstest.MapFS{
		"0003_add_index.notx.sql": {Data: []byte("CREATE INDEX CONCURRENTLY IF NOT EXISTS idx ON t (c);")},
		"0001_baseline.sql":       {Data: []byte("SELECT 1;")},
		"0002_create_users.sql":   {Data: []byte("CREATE TABLE users (id BIGINT PRIMARY KEY);")},
	}

	files, err := migration.ExportLoadFiles(fsys)
	if err != nil {
		t.Fatalf("不该报错: %v", err)
	}
	if len(files) != 3 {
		t.Fatalf("期望 3 个文件，实际 %d", len(files))
	}
	want := []string{"0001_baseline.sql", "0002_create_users.sql", "0003_add_index.notx.sql"}
	for i, name := range want {
		if files[i].Name != name {
			t.Errorf("第 %d 个文件应为 %s，实际 %s", i, name, files[i].Name)
		}
	}
}

func TestLoadFilesMarksNoTx(t *testing.T) {
	files, err := migration.ExportLoadFiles(fstest.MapFS{
		"0001_create_users.sql":   {Data: []byte("SELECT 1;")},
		"0002_add_index.notx.sql": {Data: []byte("SELECT 2;")},
	})
	if err != nil {
		t.Fatalf("不该报错: %v", err)
	}
	if files[0].NoTx {
		t.Error("普通文件不该被标成不包事务")
	}
	if !files[1].NoTx {
		t.Error(".notx.sql 应该被标成不包事务")
	}
}

// checksum 的作用是发现「已发布的文件被改过」，同一份内容必须算出同一个值。
func TestLoadFilesChecksumIsStable(t *testing.T) {
	body := []byte("CREATE TABLE t (id BIGINT);")
	a, err := migration.ExportLoadFiles(fstest.MapFS{"0001_a.sql": {Data: body}})
	if err != nil {
		t.Fatalf("不该报错: %v", err)
	}
	b, err := migration.ExportLoadFiles(fstest.MapFS{"0001_a.sql": {Data: body}})
	if err != nil {
		t.Fatalf("不该报错: %v", err)
	}
	if a[0].Checksum != b[0].Checksum {
		t.Errorf("同样的内容算出了不同的 checksum: %s / %s", a[0].Checksum, b[0].Checksum)
	}

	c, err := migration.ExportLoadFiles(fstest.MapFS{"0001_a.sql": {Data: []byte("CREATE TABLE t (id BIGINT, x INT);")}})
	if err != nil {
		t.Fatalf("不该报错: %v", err)
	}
	if c[0].Checksum == a[0].Checksum {
		t.Error("内容变了 checksum 却没变，改文件就发现不了")
	}
}

func TestLoadFilesRejectsBadNames(t *testing.T) {
	cases := map[string]string{
		"编号不是四位":     "1_baseline.sql",
		"描述用了大写":     "0001_AddUsers.sql",
		"描述带横线":      "0001_add-users.sql",
		"漏了编号分隔下划线":  "0001baseline.sql",
		"notx 前没有描述": "0001_.notx.sql",
	}
	for name, filename := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := migration.ExportLoadFiles(fstest.MapFS{filename: {Data: []byte("SELECT 1;")}})
			if err == nil {
				t.Fatalf("%s 应该被拒绝，实际通过了", filename)
			}
		})
	}
}

// 两个分支各写一个 0007 是最容易发生的并发事故，执行顺序会随文件名排序变化。
func TestLoadFilesRejectsDuplicateNumber(t *testing.T) {
	_, err := migration.ExportLoadFiles(fstest.MapFS{
		"0007_add_orders.sql":  {Data: []byte("SELECT 1;")},
		"0007_add_refunds.sql": {Data: []byte("SELECT 2;")},
	})
	if err == nil {
		t.Fatal("编号重复应该被拒绝，实际通过了")
	}
}

// 空的迁移目录意味着内嵌失败或基线被删，不能当成「没有要跑的迁移」静默放过。
func TestLoadFilesRejectsEmptyDir(t *testing.T) {
	if _, err := migration.ExportLoadFiles(fstest.MapFS{}); err == nil {
		t.Fatal("空目录应该报错，实际通过了")
	}
}

// 真实迁移目录也要过一遍校验：文件名写错只会在服务启动时才炸，这里提前拦住。
func TestEmbeddedMigrationsAreValid(t *testing.T) {
	files, err := migration.ExportLoadFiles(migrations.FS)
	if err != nil {
		t.Fatalf("内嵌的迁移文件不合规: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("没有内嵌任何迁移文件，embed 规则可能被改坏了")
	}
	if files[0].Name != "0001_baseline.sql" {
		t.Errorf("第一个迁移应为基线，实际 %s", files[0].Name)
	}
}
