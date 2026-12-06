// 内嵌离线组件包目录并提供安装器使用的入口
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package payload

import (
	"embed"
	"fmt"
	"io/fs"
)

// embeddedDirName 是内嵌组件包的目录名。
const embeddedDirName = "bundle"

// embeddedFS 内嵌 bundle 目录，all 前缀使 .gitkeep 也被包含。
//
//go:embed all:bundle
var embeddedFS embed.FS

// Embedded 打开编译进安装器的离线组件包，目录里没有组件包时返回 ErrBundleMissing。
func Embedded() (*Bundle, error) {
	bundleFS, err := fs.Sub(embeddedFS, embeddedDirName)
	if err != nil {
		return nil, fmt.Errorf("读取内嵌组件包目录失败: %w", err)
	}

	return Open(bundleFS)
}
