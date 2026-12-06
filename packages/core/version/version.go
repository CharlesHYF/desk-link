// DeskLink 各应用共用的版本号，构建时由链接参数注入
// 创建日期：2026-12-04
// 修改日期：2026-12-04

// Package version 保存构建时注入的 DeskLink 版本号。
package version

// Version 是 DeskLink 版本号，发布构建用 -ldflags "-X" 覆盖，默认值表示开发构建。
var Version = "0.0.0-dev"

// Get 获取当前 DeskLink 版本号。
func Get() string {
	return Version
}
