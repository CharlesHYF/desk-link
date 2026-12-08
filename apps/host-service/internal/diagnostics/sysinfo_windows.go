// 读取 Windows 的系统名称与版本
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package diagnostics

import (
	"context"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// currentVersionKeyPath 是保存 Windows 版本信息的注册表路径。
const currentVersionKeyPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`

// getSystemInfo 读取注册表 CurrentVersion 的产品名称、显示版本与构建号，失败时名称回退为 Windows 并返回错误。
func getSystemInfo(_ context.Context) (SystemInfo, error) {
	info := SystemInfo{Name: "Windows"}

	key, err := registry.OpenKey(registry.LOCAL_MACHINE, currentVersionKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return info, fmt.Errorf("打开注册表 CurrentVersion 失败: %w", err)
	}
	defer func() { _ = key.Close() }()

	productName, _, err := key.GetStringValue("ProductName")
	if err != nil {
		return info, fmt.Errorf("读取 ProductName 失败: %w", err)
	}

	buildNumber, _, err := key.GetStringValue("CurrentBuildNumber")
	if err != nil {
		return info, fmt.Errorf("读取 CurrentBuildNumber 失败: %w", err)
	}

	info.Name = productName
	info.Version = buildNumber

	displayVersion, _, displayErr := key.GetStringValue("DisplayVersion")
	if displayErr == nil && displayVersion != "" {
		info.Version = displayVersion + " (" + buildNumber + ")"
	}

	return info, nil
}
