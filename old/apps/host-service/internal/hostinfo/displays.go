// 轮询本机显示器并缓存，转换为接口显示器结构，维护当前串流显示器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package hostinfo

import (
	"context"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/display"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// Run 先刷新一次显示器与编码能力，之后按间隔轮询，ctx 取消后返回。
func (provider *Provider) Run(ctx context.Context) {
	provider.Refresh(ctx)

	displayTicker := time.NewTicker(provider.displayPollInterval)
	defer displayTicker.Stop()

	encoderTimer := time.NewTimer(provider.getEncoderInterval())
	defer encoderTimer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-displayTicker.C:
			provider.refreshDisplays(ctx)
		case <-encoderTimer.C:
			provider.refreshEncoder(ctx)
			encoderTimer.Reset(provider.getEncoderInterval())
		}
	}
}

// Refresh 立即刷新一次显示器与编码能力，有变化时通知订阅者。
func (provider *Provider) Refresh(ctx context.Context) {
	provider.refreshDisplays(ctx)
	provider.refreshEncoder(ctx)
}

// refreshDisplays 查询显示器，有变化才更新缓存；查询失败时保留上一次结果并记录日志。
func (provider *Provider) refreshDisplays(ctx context.Context) {
	queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	displays, err := provider.displayLister(queryCtx)

	cancel()

	if err != nil {
		provider.logDisplayError(ctx, err)

		return
	}

	provider.mu.Lock()
	provider.lastDisplayError = ""
	isChanged := !display.Equal(provider.displays, displays)

	if isChanged {
		provider.displays = displays
	}

	recoverHook := provider.recoverStreamHook
	provider.mu.Unlock()

	isRecovered := false

	if recoverHook != nil {
		isRecovered = recoverHook(ctx)
	}

	if isChanged || isRecovered {
		provider.NotifyChanged()
	}
}

// logDisplayError 记录显示器查询失败，同一错误只在首次出现时记录，避免每秒刷屏。
func (provider *Provider) logDisplayError(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}

	provider.mu.Lock()
	defer provider.mu.Unlock()

	if provider.lastDisplayError == err.Error() {
		return
	}

	provider.lastDisplayError = err.Error()
	provider.logger.Warn("查询显示器失败，保留上一次结果", "error", err)
}

// getIsSessionActive 返回是否有活动会话，没有设置检查函数时按会话中处理。
func (provider *Provider) getIsSessionActive() bool {
	if provider.isSessionActive == nil {
		return true
	}

	return provider.isSessionActive()
}

// getActiveDisplayIDLocked 返回上报的当前显示器：会话中为串流显示器，其余情况为主屏，调用方必须持有 mu。
func (provider *Provider) getActiveDisplayIDLocked(isSessionActive bool) string {
	if isSessionActive && provider.streamDisplayID != "" && hasDisplay(provider.displays, provider.streamDisplayID) {
		return provider.streamDisplayID
	}

	return getPrimaryDisplayID(provider.displays)
}

// getDisplays 返回显示器缓存副本。
func (provider *Provider) getDisplays() []display.Display {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return append([]display.Display(nil), provider.displays...)
}

// getStreamDisplayID 返回 Sunshine 当前配置的串流显示器，没有设置过时为主屏。
func (provider *Provider) getStreamDisplayID() string {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	if provider.streamDisplayID != "" {
		return provider.streamDisplayID
	}

	return getPrimaryDisplayID(provider.displays)
}

// getConfiguredStreamDisplayID 返回显式设置过的串流显示器，没有设置过时为空串。
func (provider *Provider) getConfiguredStreamDisplayID() string {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return provider.streamDisplayID
}

// setStreamDisplayID 记录 Sunshine 已切换到的串流显示器。
func (provider *Provider) setStreamDisplayID(displayID string) {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	provider.streamDisplayID = displayID
}

// hasDisplay 判断列表中是否有指定 ID 的显示器。
func hasDisplay(displays []display.Display, displayID string) bool {
	for _, candidate := range displays {
		if candidate.ID == displayID {
			return true
		}
	}

	return false
}

// findDisplay 返回列表中指定 ID 的显示器，没有时第二个返回值为 false。
func findDisplay(displays []display.Display, displayID string) (display.Display, bool) {
	for _, candidate := range displays {
		if candidate.ID == displayID {
			return candidate, true
		}
	}

	return display.Display{}, false
}

// getPrimaryDisplayID 返回主屏 ID，没有标记主屏时取第一块，列表为空时返回空串。
func getPrimaryDisplayID(displays []display.Display) string {
	for _, candidate := range displays {
		if candidate.IsPrimary {
			return candidate.ID
		}
	}

	if len(displays) > 0 {
		return displays[0].ID
	}

	return ""
}

// convertDisplays 把显示器列表转换为接口结构。
func convertDisplays(displays []display.Display) []*desklinkv1.Display {
	converted := make([]*desklinkv1.Display, 0, len(displays))

	for _, source := range displays {
		modes := make([]*desklinkv1.DisplayMode, 0, len(source.Modes))

		for _, mode := range source.Modes {
			modes = append(modes, convertDisplayMode(mode))
		}

		converted = append(converted, &desklinkv1.Display{
			Id:           source.ID,
			Name:         source.Name,
			IsPrimary:    source.IsPrimary,
			NativeMode:   convertDisplayMode(source.NativeMode),
			Modes:        modes,
			MaxRefreshHz: source.MaxRefreshHz,
			IsHdrEnabled: source.IsHDREnabled,
		})
	}

	return converted
}

// convertDisplayMode 把显示模式转换为接口结构。
func convertDisplayMode(mode display.Mode) *desklinkv1.DisplayMode {
	return &desklinkv1.DisplayMode{
		Width:     mode.Width,
		Height:    mode.Height,
		RefreshHz: mode.RefreshHz,
	}
}
