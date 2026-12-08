package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// DB 是数据访问层的入口，持有连接池，并负责开事务（A5）。
//
// 各 repository 从这里拿 *gorm.DB；事务边界也集中在这里，
// 业务层不会出现 Begin / Commit。
type DB struct {
	gorm *gorm.DB
}

// NewDB 包装连接池。db 为 nil 时不建议构造，调用方应先判断 —— 让装配显式失败比后面 panic 好。
func NewDB(db *gorm.DB) *DB {
	return &DB{gorm: db}
}

// Gorm 返回底层的 *gorm.DB，供各 repository 拼查询。
//
// 只读用：调用方自己带上 WithContext，不要在这里传 ctx。
func (d *DB) Gorm() *gorm.DB {
	return d.gorm
}

// WithTx 在一个事务里执行 fn，fn 返回错误就整体回滚。
//
// 事务内只能用传进来的 tx，不能用 d.Gorm() —— 否则那条查询会跑在事务外，
// 回滚时它已经生效了。
func (d *DB) WithTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return d.gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(tx)
	})
}

// Ping 检查数据库连接是否可用，供就绪检查使用。
//
// 只借连接发一次 ping，不碰任何业务表。
func (d *DB) Ping(ctx context.Context) error {
	sqlDB, err := d.gorm.DB()
	if err != nil {
		return fmt.Errorf("取数据库连接池失败: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("数据库 ping 失败: %w", err)
	}
	return nil
}
