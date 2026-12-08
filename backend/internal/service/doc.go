// Package service 是业务逻辑层，业务规则的唯一落点。
//
// 依赖以接口声明在本包内（A2）；不 import HTTP 框架、ORM 或实现包（A1）。
// 每个导出方法都要写「做什么 + 为什么」的注释，方法体按步骤编号（R5、R6）。
package service
