// 读取 macOS 的系统名称与版本
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package diagnostics

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// swVersTimeout 是执行 sw_vers 的超时。
const swVersTimeout = 5 * time.Second

// getSystemInfo 经 sw_vers 读取 macOS 产品名称与版本，失败时名称回退为 macOS 并返回错误。
func getSystemInfo(ctx context.Context) (SystemInfo, error) {
	info := SystemInfo{Name: "macOS"}

	timeoutCtx, cancel := context.WithTimeout(ctx, swVersTimeout)
	defer cancel()

	name, err := runSwVers(timeoutCtx, "-productName")
	if err != nil {
		return info, err
	}

	productVersion, err := runSwVers(timeoutCtx, "-productVersion")
	if err != nil {
		return info, err
	}

	if name != "" {
		info.Name = name
	}

	info.Version = productVersion

	return info, nil
}

// runSwVers 执行 sw_vers 的一个参数并返回去除空白后的输出。
func runSwVers(ctx context.Context, argument string) (string, error) {
	output, err := exec.CommandContext(ctx, "sw_vers", argument).Output()
	if err != nil {
		return "", fmt.Errorf("执行 sw_vers %s 失败: %w", argument, err)
	}

	return strings.TrimSpace(string(output)), nil
}
