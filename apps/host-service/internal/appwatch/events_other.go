//go:build !darwin

// 非 macOS 平台的事件信号源，只返回依赖轮询的信号源
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package appwatch

import "log/slog"

// newEventSource 创建事件信号源，非 macOS 平台没有 kqueue，返回纯轮询的信号源。
func newEventSource(_ *slog.Logger) EventSource {
	return pollOnlySource{}
}
