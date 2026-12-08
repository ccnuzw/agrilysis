// Package model 放表模型与请求 / 响应结构体。
//
// 约定：表模型嵌入 BaseModel；请求结构体以 Req 结尾、响应以 Item / View 结尾；
// 部分更新用指针字段表达「未传」；本包不依赖任何内部包（A1）。
package model
