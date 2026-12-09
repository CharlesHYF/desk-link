// 验证桌面退出等待、失败重试与原生关闭门控
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package presence

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQuitWaitsForVerifiedStopAndRetriesOnlyFailedStages(t *testing.T) {
	var desktopCalls atomic.Int32
	var coreCalls atomic.Int32
	started := make(chan struct{})
	continueStop := make(chan struct{})
	stopped := make(chan struct{}, 1)
	failures := make(chan error, 1)
	coordinator := NewQuitCoordinator(QuitOptions{
		CloseDesktop: func(ctx context.Context) error {
			desktopCalls.Add(1)
			close(started)

			select {
			case <-continueStop:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
		StopCore: func(context.Context) error {
			if coreCalls.Add(1) == 1 {
				return errors.New("未核实 Sunshine 退出")
			}

			return nil
		},
		OnFailed:  func(err error) { failures <- err },
		OnStopped: func() { stopped <- struct{}{} },
	})

	require.True(t, coordinator.CanRestore())
	coordinator.RequestQuit()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("退出未启动桌面清理")
	}

	coordinator.RequestQuit()
	require.False(t, coordinator.CanClose())
	require.False(t, coordinator.CanRestore())
	require.Zero(t, coreCalls.Load())
	close(continueStop)

	select {
	case err := <-failures:
		require.ErrorContains(t, err, "未核实 Sunshine 退出")
	case <-time.After(time.Second):
		t.Fatal("退出未报告后台清理失败")
	}

	require.False(t, coordinator.CanClose())
	coordinator.RequestQuit()

	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("成功重试后仍无法关闭")
	}

	require.True(t, coordinator.CanClose())
	require.EqualValues(t, 1, desktopCalls.Load())
	require.EqualValues(t, 2, coreCalls.Load())
}
