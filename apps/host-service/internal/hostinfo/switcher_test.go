// 切换显示器与显示器断开自动切回主屏的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package hostinfo

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/display"
)

// fakeOutputController 记录 SetOutputName 的调用。
type fakeOutputController struct {
	mu    sync.Mutex
	calls []string
	err   error
}

func (controller *fakeOutputController) SetOutputName(_ context.Context, displayID string) error {
	controller.mu.Lock()
	defer controller.mu.Unlock()

	controller.calls = append(controller.calls, displayID)

	return controller.err
}

func (controller *fakeOutputController) getCalls() []string {
	controller.mu.Lock()
	defer controller.mu.Unlock()

	return append([]string(nil), controller.calls...)
}

// newTestSwitcher 创建带两块显示器的提供者与切换器，主屏为 1。
func newTestSwitcher(t *testing.T) (*Provider, *Switcher, *fakeDisplayLister, *fakeOutputController) {
	t.Helper()

	lister := &fakeDisplayLister{displays: []display.Display{newTestDisplay("1", true), newTestDisplay("2", false)}}
	output := &fakeOutputController{}
	provider := NewProvider("work-pc", WithDisplayLister(lister.List))
	switcher := NewSwitcher(provider, output)
	switcher.goos = "darwin"

	provider.refreshDisplays(context.Background())

	return provider, switcher, lister, output
}

func TestSwitchDisplayAppliesOutputAndUpdatesActiveDisplay(t *testing.T) {
	provider, switcher, _, output := newTestSwitcher(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := provider.WatchChanges(ctx)

	require.NoError(t, switcher.SwitchDisplay(ctx, "2"))

	assert.Equal(t, []string{"2"}, output.getCalls())
	expectNotification(t, changes)

	hostInfo, err := provider.GetHostInfo(ctx)
	require.NoError(t, err)
	assert.Equal(t, "2", hostInfo.GetActiveDisplayId())
}

func TestSwitchDisplayReturnsNotFoundForUnknownDisplay(t *testing.T) {
	_, switcher, _, output := newTestSwitcher(t)

	err := switcher.SwitchDisplay(context.Background(), "9")

	require.ErrorIs(t, err, ErrDisplayNotFound)
	assert.Empty(t, output.getCalls())
}

func TestSwitchDisplaySucceedsWithoutRestartWhenSame(t *testing.T) {
	provider, switcher, _, output := newTestSwitcher(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := provider.WatchChanges(ctx)

	require.NoError(t, switcher.SwitchDisplay(ctx, "1"))

	assert.Empty(t, output.getCalls())
	expectNoNotification(t, changes)

	require.NoError(t, switcher.SwitchDisplay(ctx, "2"))
	require.NoError(t, switcher.SwitchDisplay(ctx, "2"))

	assert.Equal(t, []string{"2"}, output.getCalls())
}

func TestSwitchDisplayKeepsStateWhenOutputFails(t *testing.T) {
	provider, switcher, _, output := newTestSwitcher(t)
	output.err = errors.New("重启 Sunshine 失败")

	err := switcher.SwitchDisplay(context.Background(), "2")

	require.Error(t, err)

	hostInfo, hostInfoErr := provider.GetHostInfo(context.Background())
	require.NoError(t, hostInfoErr)
	assert.Equal(t, "1", hostInfo.GetActiveDisplayId())
}

func TestActiveDisplayIsPrimaryOutsideSession(t *testing.T) {
	lister := &fakeDisplayLister{displays: []display.Display{newTestDisplay("1", true), newTestDisplay("2", false)}}
	isSessionActive := true
	provider := NewProvider("work-pc", WithDisplayLister(lister.List), WithSessionChecker(func() bool {
		return isSessionActive
	}))
	switcher := NewSwitcher(provider, &fakeOutputController{})

	provider.refreshDisplays(context.Background())
	require.NoError(t, switcher.SwitchDisplay(context.Background(), "2"))

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "2", hostInfo.GetActiveDisplayId())

	isSessionActive = false

	hostInfo, err = provider.GetHostInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "1", hostInfo.GetActiveDisplayId())
}

func TestRemovedStreamDisplayFallsBackToPrimaryAndNotifiesOnce(t *testing.T) {
	provider, switcher, lister, output := newTestSwitcher(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	require.NoError(t, switcher.SwitchDisplay(ctx, "2"))

	changes := provider.WatchChanges(ctx)
	lister.set([]display.Display{newTestDisplay("1", true)}, nil)
	provider.refreshDisplays(ctx)

	assert.Equal(t, []string{"2", "1"}, output.getCalls())
	expectNotification(t, changes)
	expectNoNotification(t, changes)

	hostInfo, err := provider.GetHostInfo(ctx)
	require.NoError(t, err)
	assert.Equal(t, "1", hostInfo.GetActiveDisplayId())
}

func TestSetPrivacyModeStaysUnimplemented(t *testing.T) {
	_, switcher, _, _ := newTestSwitcher(t)

	err := switcher.SetPrivacyMode(context.Background(), true)

	require.ErrorIs(t, err, ErrPrivacyModeUnimplemented)
}

func TestResolveOutputNameFollowsPlatformFormat(t *testing.T) {
	const windowsDeviceID = "{a1b2c3d4-0000-4abc-8def-0123456789ab}"

	tests := []struct {
		name      string
		goos      string
		displayID string
		expected  string
		isInvalid bool
	}{
		{name: "macOS 十进制 ID 原样传递", goos: "darwin", displayID: "69733250", expected: "69733250"},
		{name: "macOS 非数字 ID 拒绝", goos: "darwin", displayID: "abc", isInvalid: true},
		{name: "Windows 设备 ID 原样传递", goos: "windows", displayID: windowsDeviceID, expected: windowsDeviceID},
		{name: "Windows GDI 名称拒绝而不是静默回落默认显示器", goos: "windows", displayID: `\\.\DISPLAY2`, isInvalid: true},
		{name: "其他系统原样传递", goos: "linux", displayID: "HDMI-1", expected: "HDMI-1"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outputName, err := resolveOutputName(test.goos, test.displayID)

			if test.isInvalid {
				require.ErrorIs(t, err, ErrOutputNameUnsupported)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.expected, outputName)
		})
	}
}

func TestSwitchDisplayOnWindowsRejectsGdiNameWithoutTouchingSunshine(t *testing.T) {
	provider, switcher, _, output := newTestSwitcher(t)
	switcher.goos = "windows"

	err := switcher.SwitchDisplay(context.Background(), "2")

	require.ErrorIs(t, err, ErrOutputNameUnsupported)
	assert.Empty(t, output.getCalls(), "无法转换时不得改写 Sunshine 配置")

	hostInfo, infoErr := provider.GetHostInfo(context.Background())
	require.NoError(t, infoErr)
	assert.Equal(t, "1", hostInfo.GetActiveDisplayId(), "切换失败时当前显示器保持不变")
}
