// Package version 提供构建版本信息。
package version

// Version 是构建时通过 -ldflags 注入的版本号；未注入时为 dev。
// 运行期只读，是 R8「不用包级可变状态」的唯一豁免。
//
//nolint:gochecknoglobals // 版本号只能由链接器注入到变量，无法改成常量或函数返回值
var Version = "dev"
