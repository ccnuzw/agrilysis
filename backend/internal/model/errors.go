package model

import "errors"

// 数据层与业务层共用的哨兵错误。
//
// 放在 model 的理由：service 不能 import repository（A1），但它必须能判断
// 「查不到」「冲突」这类结果。把这几个词提到两边都依赖的 model，判断用 errors.Is，
// 谁实现数据访问都不会改变业务的判断方式。
var (
	// ErrNotFound 表示记录不存在。
	//
	// 资源不存在、或不属于当前用户，都返回它，避免泄露存在性（A7）。
	ErrNotFound = errors.New("记录不存在")
	// ErrConflict 表示唯一约束冲突或乐观锁版本不一致。
	ErrConflict = errors.New("记录冲突")
	// ErrEmailTaken 表示邮箱已被其他账号使用。
	ErrEmailTaken = errors.New("邮箱已被使用")
)
