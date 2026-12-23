// 桌面应用内嵌的前端构建产物
// 创建日期：2026-12-04
// 修改日期：2026-12-04

// Package desktop 持有 DeskLink 桌面应用内嵌的前端页面。
package desktop

import (
	"embed"
	"io/fs"
)

//go:embed all:frontend/dist
var frontendDist embed.FS

// FrontendAssets 返回以 frontend/dist 为根的前端页面文件，构建前须先执行 npm run build。
func FrontendAssets() (fs.FS, error) {
	return fs.Sub(frontendDist, "frontend/dist")
}
