// 会话期间监视对端链路，直连变中继时降为流畅档并通知界面，中继恢复直连后提示可恢复原档位
// 创建日期：2026-12-07
// 修改日期：2026-12-08

package streaming

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// 中继降档与恢复的事件名及降档提示。
const (
	relayDowngradedEventName = "quality:relay-downgraded"
	directRestoredEventName  = "quality:direct-restored"
	relayDowngradedMessage   = "已切换到中继，画质降为流畅"
)

// relayPollInterval 是读取设备链路的间隔。
const relayPollInterval = 2 * time.Second

// ErrStillRelay 表示链路仍为中继，不能恢复原档位。
var ErrStillRelay = errors.New("当前仍为中继连接")

// ErrNoActiveSession 表示该设备没有活动会话。
var ErrNoActiveSession = errors.New("当前没有活动会话")

// ErrNothingToRestore 表示该设备的会话没有被降档，没有需要恢复的档位。
var ErrNothingToRestore = errors.New("当前没有需要恢复的画质")

// RelayDowngradedResponse 是 quality:relay-downgraded 事件的 payload。
type RelayDowngradedResponse struct {
	DeviceID       string `json:"deviceId"`
	PreviousPreset string `json:"previousPreset"`
	Message        string `json:"message"`
}

// DirectRestoredResponse 是 quality:direct-restored 事件的 payload。
type DirectRestoredResponse struct {
	DeviceID       string `json:"deviceId"`
	PreviousPreset string `json:"previousPreset"`
}

// Session 是可以按新画质重新串流的会话，connector.ActiveConnection 实现它。
type Session interface {
	Restream(ctx context.Context, selection quality.Selection) error

	// RestreamWithSwitch 停止串流、执行 switchFn 切换被控端显示器，再用 selection 重新串流，switchFn 失败时用原画质恢复。
	RestreamWithSwitch(ctx context.Context, selection quality.Selection, switchFn func(ctx context.Context) error) error
}

// SessionState 是一个活动会话的画质状态。
type SessionState struct {
	Session           Session
	Selection         quality.Selection
	DisplayID         string
	IsPrivacyMode     bool
	IsDowngraded      bool
	PreviousSelection quality.Selection
}

// SessionRegistry 按设备保存活动会话的画质状态，方法可并发调用。
type SessionRegistry struct {
	mutex    sync.Mutex
	sessions map[string]SessionState
}

// NewSessionRegistry 创建空的会话表。
func NewSessionRegistry() *SessionRegistry {
	return &SessionRegistry{sessions: map[string]SessionState{}}
}

// Set 保存或覆盖设备的会话状态。
func (registry *SessionRegistry) Set(deviceID string, state SessionState) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	registry.sessions[deviceID] = state
}

// Get 返回设备的会话状态。
func (registry *SessionRegistry) Get(deviceID string) (SessionState, bool) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	state, isFound := registry.sessions[deviceID]

	return state, isFound
}

// Remove 删除设备的会话状态。
func (registry *SessionRegistry) Remove(deviceID string) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	delete(registry.sessions, deviceID)
}

// TickerFactory 创建按间隔触发的计时器，返回触发通道与停止函数，测试中用假时钟替换。
type TickerFactory func(interval time.Duration) (<-chan time.Time, func())

// newSystemTicker 用系统时钟创建计时器。
func newSystemTicker(interval time.Duration) (<-chan time.Time, func()) {
	ticker := time.NewTicker(interval)

	return ticker.C, ticker.Stop
}

// RelayOptions 是中继监视的外部依赖，Resolver 与 Sessions 必填。
type RelayOptions struct {
	Resolver  *Resolver
	Sessions  *SessionRegistry
	Emitter   Emitter
	NewTicker TickerFactory
	Interval  time.Duration
	Logger    *slog.Logger
}

// RelayMonitor 监视会话期间的链路变化并驱动降档与恢复。
type RelayMonitor struct {
	resolver  *Resolver
	sessions  *SessionRegistry
	emitter   Emitter
	newTicker TickerFactory
	interval  time.Duration
	logger    *slog.Logger
}

// NewRelayMonitor 创建中继监视，计时器与间隔为空时使用系统时钟与 2 秒。
func NewRelayMonitor(options RelayOptions) *RelayMonitor {
	newTicker := options.NewTicker

	if newTicker == nil {
		newTicker = newSystemTicker
	}

	interval := options.Interval

	if interval <= 0 {
		interval = relayPollInterval
	}

	logger := options.Logger

	if logger == nil {
		logger = slog.Default()
	}

	return &RelayMonitor{
		resolver:  options.Resolver,
		sessions:  options.Sessions,
		emitter:   options.Emitter,
		newTicker: newTicker,
		interval:  interval,
		logger:    logger,
	}
}

// WatchParams 是开始监视一个会话所需的信息。
type WatchParams struct {
	DeviceID      string
	Session       Session
	DisplayID     string
	IsPrivacyMode bool

	// Selection 是会话当前使用的画质，Requested 是用户原本想用的画质，发起时为中继二者不同。
	Selection quality.Selection
	Requested quality.Selection

	// IsRelay 表示发起时链路已经是中继。
	IsRelay bool
}

// Watch 登记会话并每隔一个间隔读取一次该设备链路，阻塞到 ctx 取消，退出时删除会话登记。
func (monitor *RelayMonitor) Watch(ctx context.Context, params WatchParams) {
	state := SessionState{
		Session:       params.Session,
		Selection:     params.Selection,
		DisplayID:     params.DisplayID,
		IsPrivacyMode: params.IsPrivacyMode,
	}

	if params.IsRelay && params.Requested.Preset != quality.PresetSmooth && params.Requested.Preset != "" {
		state.IsDowngraded = true
		state.PreviousSelection = params.Requested
	}

	monitor.sessions.Set(params.DeviceID, state)
	defer monitor.sessions.Remove(params.DeviceID)

	ticks, stop := monitor.newTicker(monitor.interval)
	defer stop()

	isRelay := params.IsRelay

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
		}

		kind, err := monitor.resolver.GetLinkKind(ctx, params.DeviceID)

		if err != nil {
			monitor.logger.Warn("读取设备链路失败", "deviceId", params.DeviceID, "error", err)

			continue
		}

		switch {
		case IsRelayKind(kind) && !isRelay:
			isRelay = monitor.downgrade(ctx, params.DeviceID)
		case kind == desklinkv1.LinkKind_LINK_KIND_DIRECT && isRelay:
			isRelay = false

			monitor.notifyDirectRestored(params.DeviceID)
		}
	}
}

// downgrade 以中继允许的流畅档重新串流并通知界面，成功返回 true，失败返回 false 以便下个周期重试。
func (monitor *RelayMonitor) downgrade(ctx context.Context, deviceID string) bool {
	state, isFound := monitor.sessions.Get(deviceID)

	if !isFound {
		return false
	}

	result, err := monitor.resolver.Resolve(ctx, ResolveParams{
		DeviceID:      deviceID,
		DisplayID:     state.DisplayID,
		IsPrivacyMode: state.IsPrivacyMode,
		Selection:     state.Selection,
		IsRelay:       true,
	})

	if err != nil {
		monitor.logger.Warn("计算中继画质失败", "deviceId", deviceID, "error", err)

		return false
	}

	if err := state.Session.Restream(ctx, result.Options.Selection); err != nil {
		monitor.logger.Warn("中继降档重新串流失败", "deviceId", deviceID, "error", err)

		return false
	}

	previous := state.Selection

	if state.IsDowngraded {
		previous = state.PreviousSelection
	}

	state.PreviousSelection = previous
	state.Selection = result.Options.Selection
	state.IsDowngraded = true
	monitor.sessions.Set(deviceID, state)

	monitor.emit(relayDowngradedEventName, RelayDowngradedResponse{
		DeviceID:       deviceID,
		PreviousPreset: string(previous.Preset),
		Message:        relayDowngradedMessage,
	})

	return true
}

// notifyDirectRestored 链路恢复直连时通知界面显示恢复按钮，不自动升档，会话没有被降档时不通知。
func (monitor *RelayMonitor) notifyDirectRestored(deviceID string) {
	state, isFound := monitor.sessions.Get(deviceID)

	if !isFound || !state.IsDowngraded {
		return
	}

	monitor.emit(directRestoredEventName, DirectRestoredResponse{
		DeviceID:       deviceID,
		PreviousPreset: string(state.PreviousSelection.Preset),
	})
}

// Restore 以降档前的档位重新串流，链路仍为中继时返回 ErrStillRelay。
func (monitor *RelayMonitor) Restore(ctx context.Context, deviceID string) error {
	state, isFound := monitor.sessions.Get(deviceID)

	if !isFound {
		return ErrNoActiveSession
	}

	if !state.IsDowngraded {
		return ErrNothingToRestore
	}

	kind, err := monitor.resolver.GetLinkKind(ctx, deviceID)

	if err != nil {
		return err
	}

	if IsRelayKind(kind) {
		return ErrStillRelay
	}

	result, err := monitor.resolver.Resolve(ctx, ResolveParams{
		DeviceID:      deviceID,
		DisplayID:     state.DisplayID,
		IsPrivacyMode: state.IsPrivacyMode,
		Selection:     state.PreviousSelection,
	})

	if err != nil {
		return err
	}

	if err := state.Session.Restream(ctx, result.Options.Selection); err != nil {
		return fmt.Errorf("恢复原档位失败: %w", err)
	}

	state.Selection = result.Options.Selection
	state.IsDowngraded = false
	monitor.sessions.Set(deviceID, state)

	return nil
}

// emit 向界面推送事件，没有推送器时跳过。
func (monitor *RelayMonitor) emit(name string, payload any) {
	if monitor.emitter != nil {
		monitor.emitter.Emit(name, payload)
	}
}
