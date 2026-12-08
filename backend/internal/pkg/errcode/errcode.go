// Package errcode 定义业务错误码与错误类型。
//
// 业务错误只在 service 产生（E1），HTTP 状态码由本包给出、由 response 统一映射（E6）。
// 号码段：1xxxx 通用、2xxxx 用户与权限、3xxxx 业务、5xxxx 新模块；已发布的数值不改（A9）。
package errcode

import (
	"errors"
	"fmt"
	"net/http"
)

// Error 是业务错误。Code 与 Msg 会原样返回给前端，cause 只用于内部排查。
type Error struct {
	Code   int
	Msg    string
	Status int
	cause  error
}

// New 创建一个业务错误。
func New(code int, msg string, status int) *Error {
	return &Error{Code: code, Msg: msg, Status: status}
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Msg)
}

// Unwrap 返回被包装的原始错误，供 errors.Is / errors.As 穿透（E3、E4）。
func (e *Error) Unwrap() error {
	return e.cause
}

// WithMsg 返回一个换过提示文案的副本。
//
// 注意：返回的是新对象，用 err == ErrXxx 比较会失效；断言业务错误一律比较 Code（E4、T6）。
func (e *Error) WithMsg(msg string) *Error {
	cp := *e
	cp.Msg = msg
	return &cp
}

// WithCause 返回一个带上原始错误的副本。原始错误不会出现在响应体里（E2）。
func (e *Error) WithCause(err error) *Error {
	cp := *e
	cp.cause = err
	return &cp
}

// 通用错误码（1xxxx）。
var (
	// ErrInternal 服务器内部错误。原始原因只在内部记录，不透传给前端。
	ErrInternal = New(10000, "服务器内部错误", http.StatusInternalServerError)
	// ErrBadRequest 参数校验失败。
	ErrBadRequest = New(10001, "参数错误", http.StatusBadRequest)
	// ErrUnauthorized 未登录或登录已过期。
	ErrUnauthorized = New(10002, "未登录或登录已过期", http.StatusUnauthorized)
	// ErrForbidden 已登录但没有操作权限。
	ErrForbidden = New(10003, "没有操作权限", http.StatusForbidden)
	// ErrNotFound 资源不存在。资源不属于当前用户时也返回它，避免泄露存在性（A7）。
	ErrNotFound = New(10004, "资源不存在", http.StatusNotFound)
	// ErrTooManyRequests 触发限流。
	ErrTooManyRequests = New(10005, "请求过于频繁，请稍后再试", http.StatusTooManyRequests)
	// ErrConflict 版本冲突或状态不允许当前操作。
	ErrConflict = New(10006, "数据已被修改，请刷新后重试", http.StatusConflict)
	// ErrMethodNotAllowed 请求方法不被该路径支持。
	ErrMethodNotAllowed = New(10007, "不支持的请求方法", http.StatusMethodNotAllowed)
	// ErrDependencyUnavailable 依赖（数据库、缓存）不可用，服务暂时干不了活。
	ErrDependencyUnavailable = New(10008, "依赖服务不可用", http.StatusServiceUnavailable)
)

// 用户与权限错误码（2xxxx）。已发布的数值不改（A9）。
var (
	// ErrUsernameTaken 用户名已被占用。
	ErrUsernameTaken = New(20001, "用户名已被占用", http.StatusConflict)
	// ErrInvalidCredentials 用户名或密码不正确。
	//
	// 不区分「用户不存在」和「密码错」，避免把账号是否存在泄露给攻击者（A7）。
	ErrInvalidCredentials = New(20002, "用户名或密码不正确", http.StatusUnauthorized)
	// ErrUserDisabled 账号已停用。
	ErrUserDisabled = New(20003, "账号已停用，请联系管理员", http.StatusForbidden)
	// ErrWeakPassword 密码不符合要求。
	ErrWeakPassword = New(20004, "密码不符合要求（8-64 位，且不超过 72 字节）", http.StatusBadRequest)
)

// From 把任意错误转成业务错误。
//
// 已经是 *Error 的原样返回；其余一律折成 ErrInternal 并保留原因，
// 这样上层不会因为某个分支忘记包装而把底层错误透给前端（E2）。
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return ErrInternal.WithCause(err)
}
