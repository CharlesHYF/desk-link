// 会话内切换串流显示器：改写 Sunshine 输出显示器并在显示器被拔掉时切回主屏
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package hostinfo

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"sync"

	"github.com/CharlesHYF/desk-link/packages/core/display"
)

// ErrDisplayNotFound 表示指定的显示器 ID 不在当前显示器列表中。
var ErrDisplayNotFound = errors.New("显示器不存在")

// ErrPrivacyModeUnimplemented 表示防窥模式尚未实现。
var ErrPrivacyModeUnimplemented = errors.New("防窥模式尚未实现")

// ErrOutputNameUnsupported 表示显示器无法转换为当前系统 Sunshine 接受的 output_name。
var ErrOutputNameUnsupported = errors.New("显示器 ID 无法转换为 Sunshine 输出名")

// windowsDeviceIDPattern 匹配 libdisplaydevice 在 Windows 上生成的设备 ID，形如 {xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx}。
var windowsDeviceIDPattern = regexp.MustCompile(`^\{[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\}$`)

// OutputController 改写 Sunshine 的输出显示器，由 sunshine.Manager 的 SetOutputName 实现。
type OutputController interface {
	SetOutputName(ctx context.Context, displayID string) error
}

// Switcher 实现 remoteapi.SessionOperator，切换显示器后更新 Provider 的当前显示器并通知订阅者。
type Switcher struct {
	provider *Provider
	output   OutputController
	goos     string

	mu sync.Mutex
}

// SwitcherOption 调整 Switcher 的可选行为。
type SwitcherOption func(*Switcher)

// WithSwitcherGOOS 指定转换 output_name 时按哪个操作系统的格式处理，默认取 runtime.GOOS，主要供跨平台测试使用。
func WithSwitcherGOOS(goos string) SwitcherOption {
	return func(switcher *Switcher) {
		switcher.goos = goos
	}
}

// NewSwitcher 创建切换器，并让 Provider 在轮询发现串流显示器被拔掉时调用它切回主屏。
func NewSwitcher(provider *Provider, output OutputController, options ...SwitcherOption) *Switcher {
	switcher := &Switcher{
		provider: provider,
		output:   output,
		goos:     runtime.GOOS,
	}

	for _, option := range options {
		option(switcher)
	}

	provider.mu.Lock()
	provider.recoverStreamHook = switcher.recoverMissingDisplay
	provider.mu.Unlock()

	return switcher
}

// SwitchDisplay 切换串流显示器：ID 不在列表返回 ErrDisplayNotFound，与当前相同直接成功。
func (switcher *Switcher) SwitchDisplay(ctx context.Context, displayID string) error {
	switcher.mu.Lock()
	defer switcher.mu.Unlock()

	target, isFound := findDisplay(switcher.provider.getDisplays(), displayID)
	if !isFound {
		return fmt.Errorf("显示器 %q: %w", displayID, ErrDisplayNotFound)
	}

	if displayID == switcher.provider.getStreamDisplayID() {
		return nil
	}

	outputName, err := resolveOutputName(switcher.goos, target)

	if err != nil {
		return err
	}

	if err := switcher.output.SetOutputName(ctx, outputName); err != nil {
		return fmt.Errorf("设置输出显示器失败: %w", err)
	}

	switcher.provider.setStreamDisplayID(displayID)
	switcher.provider.NotifyChanged()

	return nil
}

// SwitchToPrimaryDisplay 切换到主屏，没有显示器时直接成功；会话申请未指定显示器时调用。
func (switcher *Switcher) SwitchToPrimaryDisplay(ctx context.Context) error {
	primaryID := getPrimaryDisplayID(switcher.provider.getDisplays())

	if primaryID == "" {
		return nil
	}

	return switcher.SwitchDisplay(ctx, primaryID)
}

// SetPrivacyMode 防窥模式尚未实现，始终返回 ErrPrivacyModeUnimplemented。
func (switcher *Switcher) SetPrivacyMode(_ context.Context, _ bool) error {
	return ErrPrivacyModeUnimplemented
}

// recoverMissingDisplay 在串流显示器已不在列表中时切回主屏，返回是否发生了切换，通知由调用方统一发送。
func (switcher *Switcher) recoverMissingDisplay(ctx context.Context) bool {
	switcher.mu.Lock()
	defer switcher.mu.Unlock()

	streamID := switcher.provider.getConfiguredStreamDisplayID()
	displays := switcher.provider.getDisplays()

	if streamID == "" || len(displays) == 0 || hasDisplay(displays, streamID) {
		return false
	}

	primaryID := getPrimaryDisplayID(displays)
	primary, _ := findDisplay(displays, primaryID)

	outputName, err := resolveOutputName(switcher.goos, primary)

	if err != nil {
		switcher.provider.logger.Warn("串流显示器已断开，主屏 ID 无法转换为输出名", "displayID", streamID, "error", err)

		return false
	}

	if err := switcher.output.SetOutputName(ctx, outputName); err != nil {
		switcher.provider.logger.Warn("串流显示器已断开，切回主屏失败", "displayID", streamID, "error", err)

		return false
	}

	switcher.provider.logger.Info("串流显示器已断开，已切回主屏", "displayID", streamID, "primaryID", primaryID)
	switcher.provider.setStreamDisplayID(primaryID)

	return true
}

// resolveOutputName 把显示器转换为 Sunshine output_name：macOS 取十进制 CGDirectDisplayID，Windows 取 libdisplaydevice 设备 ID。
// Windows 的 GDI 名称 \\.\DISPLAYn 会被 Sunshine 映射为空并回落默认显示器，所以不使用 Display.ID，只用 display 包按同一算法生成的 DeviceID。
func resolveOutputName(goos string, target display.Display) (string, error) {
	switch goos {
	case "windows":
		if windowsDeviceIDPattern.MatchString(target.DeviceID) {
			return target.DeviceID, nil
		}

		return "", fmt.Errorf("当前为 Windows，显示器 %q 没有可用的 libdisplaydevice 设备 ID %q: %w", target.ID, target.DeviceID, ErrOutputNameUnsupported)
	case "darwin":
		if _, err := strconv.ParseUint(target.ID, 10, 32); err != nil {
			return "", fmt.Errorf("当前为 macOS，output_name 需要十进制 CGDirectDisplayID，显示器 %q 不符合: %w", target.ID, ErrOutputNameUnsupported)
		}

		return target.ID, nil
	default:
		return target.ID, nil
	}
}
