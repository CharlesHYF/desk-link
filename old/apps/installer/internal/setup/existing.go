// 读取已有 DeskLink 安装的卸载项并比较安装目录
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package setup

import (
	"fmt"
	"strings"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// Existing 是已安装旧版本的安装目录与版本号。
type Existing struct {
	InstallDir string
	Version    string
}

// DetectExisting 读取 KeyName 为 DeskLink 的卸载项，返回已有安装的位置与版本。
// 卸载项不存在，或 InstallLocation 为空时第二个返回值为 false。
func DetectExisting(registry winsys.RegistryController) (Existing, bool, error) {
	entry, isFound, err := registry.ReadUninstallEntry(layout.UninstallKeyName)
	if err != nil {
		return Existing{}, false, fmt.Errorf("读取卸载项 %s 失败: %w", layout.UninstallKeyName, err)
	}

	if !isFound {
		return Existing{}, false, nil
	}

	if strings.TrimSpace(entry.InstallLocation) == "" {
		return Existing{}, false, nil
	}

	return Existing{InstallDir: entry.InstallLocation, Version: entry.DisplayVersion}, true, nil
}

// isSameDir 按 Windows 规则比较两个目录：不区分大小写，正反斜杠等价，忽略末尾分隔符。
func isSameDir(first string, second string) bool {
	return normalizeDir(first) == normalizeDir(second)
}

// normalizeDir 把目录转为小写反斜杠形式并去掉末尾分隔符。
func normalizeDir(path string) string {
	replaced := strings.ReplaceAll(strings.TrimSpace(path), "/", `\`)

	return strings.TrimRight(strings.ToLower(replaced), `\`)
}
