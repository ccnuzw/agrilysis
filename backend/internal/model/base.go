package model

import (
	"time"

	"gorm.io/gorm"
)

// BaseModel 是所有表的公共字段。
//
// ID 用 uint64 而不是自增 int：业务量起来后 int 的边界会先到，换类型要动所有外键。
// 时间字段交给 GORM 自动维护，业务代码不手写。
//
// **默认不带软删除**。软删除会让「查询、唯一索引、数据统计」三处都变复杂
// （唯一索引要和已删行共存，查询处处要记得带 deleted_at IS NULL）。
// 确实需要「误删可恢复」的表，改用 SoftDeleteModel，别加到这张基类上。
type BaseModel struct {
	// ID 是主键。
	ID uint64 `gorm:"primaryKey;comment:主键" json:"id"`
	// CreatedAt 是创建时间，由 GORM 写入。
	CreatedAt time.Time `gorm:"comment:创建时间" json:"created_at"`
	// UpdatedAt 是更新时间，由 GORM 在每次更新时刷新。
	UpdatedAt time.Time `gorm:"comment:更新时间" json:"updated_at"`
}

// SoftDeleteModel 在 BaseModel 之上开启 GORM 软删除。
//
// 用了它的表，删除只是标记；查询默认不返回已删行，需要查历史时要显式 Unscoped()。
// 这张表的唯一索引必须用部分索引（WHERE deleted_at IS NULL），否则删掉的记录会占住唯一值。
type SoftDeleteModel struct {
	BaseModel
	// DeletedAt 是软删除时间，不对外返回。
	DeletedAt gorm.DeletedAt `gorm:"index;comment:删除时间（软删除）" json:"-"`
}
