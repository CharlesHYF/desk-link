// 非 Windows 与 macOS 系统的显示器查询占位实现
// 创建日期：2026-12-07
// 修改日期：2026-12-07

//go:build !windows && !darwin

package display

import "context"

// queryDisplays 在不支持的系统上直接返回 ErrUnsupported。
func queryDisplays(_ context.Context) ([]Display, error) {
	return nil, ErrUnsupported
}
