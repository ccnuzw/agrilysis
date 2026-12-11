// Package response 统一 HTTP 响应格式与错误映射。
//
// handler 里只允许调用本包的 OK / OKPage / Accepted / Fail，不出现 c.JSON（A6）。
package response

import (
	"github.com/gin-gonic/gin"

	"github.com/ccnuzw/agrilysis/internal/pkg/errcode"
	"github.com/ccnuzw/agrilysis/internal/pkg/reqctx"
)

// Body 是所有接口的统一响应体。
type Body struct {
	// Code 为 0 表示成功，非 0 是 errcode 里的业务码。
	Code int `json:"code"`
	// Msg 是给用户看的提示，失败时来自 errcode。
	Msg string `json:"msg"`
	// Data 是业务数据，没有数据时省略。
	Data any `json:"data,omitempty"`
	// RequestID 用于前后端对账，排查时凭它找日志。
	RequestID string `json:"request_id,omitempty"`
}

// Page 是分页响应的数据部分。
type Page struct {
	// Items 是当前页的数据。
	Items any `json:"items"`
	// Total 是满足条件的总条数。
	Total int64 `json:"total"`
	// Page 是当前页码，从 1 开始。
	Page int `json:"page"`
	// Size 是每页条数。
	Size int `json:"size"`
}

// OK 返回成功响应（HTTP 200，业务码 0）。
func OK(c *gin.Context, data any) {
	c.JSON(200, Body{Code: 0, Msg: "ok", Data: data, RequestID: c.GetString(reqctx.RequestID)})
}

// Accepted 返回已受理响应（HTTP 202），用于异步任务提交。
func Accepted(c *gin.Context, data any) {
	c.JSON(202, Body{Code: 0, Msg: "accepted", Data: data, RequestID: c.GetString(reqctx.RequestID)})
}

// OKPage 返回分页成功响应。
func OKPage(c *gin.Context, p Page) {
	OK(c, p)
}

// Fail 把错误映射成统一响应并中止后续 handler。
//
// 非 errcode 错误一律按 ErrInternal 返回，原始原因不透传给前端（E2）；
// 业务码写进 context，由日志中间件记一次（E7）。
func Fail(c *gin.Context, err error) {
	e := errcode.From(err)
	c.Set(reqctx.BizCode, e.Code)
	c.Set(reqctx.BizMsg, e.Msg)
	c.AbortWithStatusJSON(e.Status, Body{
		Code:      e.Code,
		Msg:       e.Msg,
		RequestID: c.GetString(reqctx.RequestID),
	})
}
