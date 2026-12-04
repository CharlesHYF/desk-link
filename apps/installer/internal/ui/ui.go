// Windows 安装器内嵌的界面页面
// 创建日期：2026-12-04
// 修改日期：2026-12-04

// Package ui 持有安装器窗口加载的静态页面。
package ui

import "embed"

// Pages 是安装器窗口的页面文件，入口为 index.html。
//
//go:embed index.html
var Pages embed.FS
