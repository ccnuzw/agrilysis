// Package reqctx 存放 gin.Context 的键。
//
// 中间件写入、响应层读取的键必须共用同一份定义，否则会出现「写了但读不到」；
// 单独成包是为了让 middleware 与 response 都引用它而不互相依赖。
package reqctx

const (
	// RequestID 是请求 ID 的键，由 RequestID 中间件写入。
	RequestID = "request_id"
	// UserID 是登录用户 ID 的键，由鉴权中间件写入。
	UserID = "user_id"
	// Username 是登录用户名的键，由鉴权中间件写入，便于日志定位而不必再查库。
	Username = "username"
	// Role 是当前用户角色的键，由鉴权中间件写入，权限中间件读取。
	Role = "role"
	// BizCode 是业务错误码的键，由 response.Fail 写入，日志中间件读取（E7）。
	BizCode = "biz_code"
	// BizMsg 是业务错误提示的键，由 response.Fail 写入，失败审计读取。
	BizMsg = "biz_msg"
)
