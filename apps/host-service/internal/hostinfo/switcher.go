// 会话内切换串流显示器：改写 Sunshine 输出显示器并在显示器被拔掉时切回主屏
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package hostinfo

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrDisplayNotFound 表示指定的显示器 ID 不在当前显示器列表中。
var ErrDisplayNotFound = errors.New("显示器不存在")

// ErrPrivacyModeUnimplemented 表示防窥模式尚未实现。
var ErrPrivacyModeUnimplemented = errors.New("防窥模式尚未实现")

// OutputController 改写 Sunshine 的输出显示器，由 sunshine.Manager 的 SetOutputName 实现。
type OutputController interface {
	SetOutputName(ctx context.Context, displayID string) error
}

// Switcher 实现 remoteapi.SessionOperator，切换显示器后更新 Provider 的当前显示器并通知订阅者。
type Switcher struct {
	provider *Provider
	output   OutputController

	mu sync.Mutex
}

// NewSwitcher 创建切换器，并让 Provider 在轮询发现串流显示器被拔掉时调用它切回主屏。
func NewSwitcher(provider *Provider, output OutputController) *Switcher {
	switcher := &Switcher{
		provider: provider,
		output:   output,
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

	if !hasDisplay(switcher.provider.getDisplays(), displayID) {
		return fmt.Errorf("显示器 %q: %w", displayID, ErrDisplayNotFound)
	}

	if displayID == switcher.provider.getStreamDisplayID() {
		return nil
	}

	if err := switcher.output.SetOutputName(ctx, displayID); err != nil {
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

	if err := switcher.output.SetOutputName(ctx, primaryID); err != nil {
		switcher.provider.logger.Warn("串流显示器已断开，切回主屏失败", "displayID", streamID, "error", err)

		return false
	}

	switcher.provider.logger.Info("串流显示器已断开，已切回主屏", "displayID", streamID, "primaryID", primaryID)
	switcher.provider.setStreamDisplayID(primaryID)

	return true
}
