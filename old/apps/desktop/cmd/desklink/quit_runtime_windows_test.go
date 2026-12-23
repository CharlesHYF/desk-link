// 验证 Windows 取消注销时保留窗口与明确退出状态
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWindowsQuitGateConsumesOnlyCancelledEndSession(t *testing.T) {
	gate := &nativeQuitGate{}

	_, isHandled := gate.interceptWindowsMessage(0, runtimeWMEndSession, 0, 0)
	require.True(t, isHandled)
	require.False(t, gate.allowNative.Load())

	_, isHandled = gate.interceptWindowsMessage(0, runtimeWMEndSession, 1, 0)
	require.False(t, isHandled)
	require.True(t, gate.allowNative.Load())
}
