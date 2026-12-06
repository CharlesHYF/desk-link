// 卸载前探测是否有正在进行的远程会话
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package teardown

import (
	"context"
	"log/slog"
)

// SessionProbe 探测本机是否有正在进行的远程会话。
type SessionProbe interface {
	// HasActiveSession 返回是否有进行中的会话，探测失败时返回错误。
	HasActiveSession(ctx context.Context) (bool, error)
}

// NoSessionProbe 始终报告没有会话，host-service 暴露会话状态接口前作为生产实现。
type NoSessionProbe struct{}

// HasActiveSession 始终返回 false。
func (NoSessionProbe) HasActiveSession(context.Context) (bool, error) {
	return false, nil
}

// CheckActiveSession 供确认页判断是否要提示"卸载会立即断开会话"，探测出错或 probe 为空时按没有会话处理并记录日志。
func CheckActiveSession(ctx context.Context, probe SessionProbe) (bool, error) {
	if probe == nil {
		slog.Warn("未提供会话探测器，按没有会话处理")

		return false, nil
	}

	hasSession, err := probe.HasActiveSession(ctx)
	if err != nil {
		slog.Warn("探测远程会话失败，按没有会话处理", "error", err)

		return false, nil
	}

	return hasSession, nil
}
