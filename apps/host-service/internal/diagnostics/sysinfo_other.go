// 其他系统只返回运行系统标识作为系统名称
// 创建日期：2026-12-08
// 修改日期：2026-12-08

//go:build !darwin && !windows

package diagnostics

import (
	"context"
	"runtime"
)

// getSystemInfo 返回 runtime.GOOS 作为系统名称，版本留空。
func getSystemInfo(_ context.Context) (SystemInfo, error) {
	return SystemInfo{Name: runtime.GOOS}, nil
}
