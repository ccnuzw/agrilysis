// Package repository 是数据访问层：只写查询，把驱动错误翻成哨兵错误。
//
// service 通过自己声明的接口使用本包能力，不直接 import 本包（A2）。
// 本包不判断业务规则（那是 service 的事），只回答「查到了什么、有没有错」。
package repository

import "github.com/ccnuzw/agrilysis/internal/model"

// ErrNotFound 表示记录不存在，等价于 model.ErrNotFound。
//
// 保留这个别名是为了让「数据层返回什么」在调用处读起来自然；
// 判断时用 errors.Is(err, model.ErrNotFound)，service 不需要 import 本包。
var ErrNotFound = model.ErrNotFound

// ErrConflict 表示唯一约束冲突或乐观锁版本不一致，等价于 model.ErrConflict。
var ErrConflict = model.ErrConflict
