// 被控端设备信息提供者，保存被控开关与防窥设置并在变化时通知订阅者
// 创建日期：2026-12-04
// 修改日期：2026-12-12

// Package hostinfo 提供 HostInfoService 使用的被控端设备信息与变化通知。
package hostinfo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/display"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"google.golang.org/protobuf/proto"
)

// SettingsFileName 是数据目录下保存被控开关与防窥设置的文件名。
const SettingsFileName = "remote-control.json"

// settingsFileMode 是开关文件权限，仅服务账号可读写。
const settingsFileMode = 0o600

// storedSettings 是开关文件的内容。
type storedSettings struct {
	IsRemoteControlAllowed bool `json:"is_remote_control_allowed"`
	// IsPrivacyModeEnabled 缺省为 false，旧版本写入的文件没有该字段时防窥保持关闭。
	IsPrivacyModeEnabled bool `json:"is_privacy_mode_enabled"`
}

// 轮询与查询的默认间隔和超时。
const (
	defaultDisplayPollInterval    = time.Second
	defaultEncoderRefreshInterval = 30 * time.Second
	defaultEncoderRetryInterval   = 5 * time.Second
	queryTimeout                  = 5 * time.Second
)

// DisplayLister 查询本机当前活动显示器，默认使用 display.List。
type DisplayLister func(ctx context.Context) ([]display.Display, error)

// Option 调整 Provider 的依赖与轮询间隔。
type Option func(provider *Provider)

// WithDisplayLister 替换显示器查询函数。
func WithDisplayLister(lister DisplayLister) Option {
	return func(provider *Provider) {
		provider.displayLister = lister
	}
}

// WithEncoderSource 设置编码能力来源，未设置时编码器固定为降级结果。
func WithEncoderSource(source EncoderSource) Option {
	return func(provider *Provider) {
		provider.encoderSource = source
	}
}

// WithSessionChecker 设置判断是否有活动会话的函数，未设置时始终按会话中上报串流显示器。
func WithSessionChecker(isSessionActive func() bool) Option {
	return func(provider *Provider) {
		provider.isSessionActive = isSessionActive
	}
}

// WithLogger 设置日志记录器。
func WithLogger(logger *slog.Logger) Option {
	return func(provider *Provider) {
		provider.logger = logger
	}
}

// WithPollIntervals 设置显示器轮询、编码器刷新与编码器降级重试的间隔，非正数保持默认值。
func WithPollIntervals(displayInterval time.Duration, encoderInterval time.Duration, encoderRetryInterval time.Duration) Option {
	return func(provider *Provider) {
		if displayInterval > 0 {
			provider.displayPollInterval = displayInterval
		}

		if encoderInterval > 0 {
			provider.encoderRefreshInterval = encoderInterval
		}

		if encoderRetryInterval > 0 {
			provider.encoderRetryInterval = encoderRetryInterval
		}
	}
}

// Provider 组装设备信息快照：设备名、系统、被控开关，以及轮询得到的显示器与编码能力缓存。
type Provider struct {
	deviceName   string
	settingsPath string

	displayLister          DisplayLister
	encoderSource          EncoderSource
	isSessionActive        func() bool
	logger                 *slog.Logger
	displayPollInterval    time.Duration
	encoderRefreshInterval time.Duration
	encoderRetryInterval   time.Duration

	mu                    sync.Mutex
	isRemoteAllowed       bool
	isPrivacyModeEnabled  bool
	remoteDisableRevision uint64
	subscribers           map[chan struct{}]struct{}
	operatingSystemName   string
	displays              []display.Display
	encoder               *desklinkv1.Encoder
	isEncoderDegraded     bool
	streamDisplayID       string
	lastDisplayError      string
	recoverStreamHook     func(ctx context.Context) bool
}

// NewProvider 创建只保存在内存的提供者，被控开关默认开启，重启后不保留。
func NewProvider(deviceName string, options ...Option) *Provider {
	provider := &Provider{
		deviceName:             deviceName,
		isRemoteAllowed:        true,
		subscribers:            make(map[chan struct{}]struct{}),
		operatingSystemName:    runtime.GOOS,
		displayLister:          display.List,
		logger:                 slog.New(slog.DiscardHandler),
		displayPollInterval:    defaultDisplayPollInterval,
		encoderRefreshInterval: defaultEncoderRefreshInterval,
		encoderRetryInterval:   defaultEncoderRetryInterval,
		encoder:                buildFallbackEncoder(nil),
		isEncoderDegraded:      true,
	}

	for _, option := range options {
		option(provider)
	}

	return provider
}

// NewPersistentProvider 创建提供者并读取 settingsPath 中保存的被控开关，文件不存在时默认开启。
// 文件无法读取或内容损坏时返回错误，不静默恢复为开启。
func NewPersistentProvider(deviceName string, settingsPath string, options ...Option) (*Provider, error) {
	provider := NewProvider(deviceName, options...)
	provider.settingsPath = settingsPath

	content, err := os.ReadFile(settingsPath)

	if errors.Is(err, fs.ErrNotExist) {
		return provider, nil
	}

	if err != nil {
		return nil, fmt.Errorf("读取被控开关文件失败: %w", err)
	}

	var settings storedSettings

	if err := json.Unmarshal(content, &settings); err != nil {
		return nil, fmt.Errorf("解析被控开关文件失败: %w", err)
	}

	provider.isRemoteAllowed = settings.IsRemoteControlAllowed
	provider.isPrivacyModeEnabled = settings.IsPrivacyModeEnabled

	return provider, nil
}

// IsRemoteControlAllowed 返回是否允许被远程控制。
func (provider *Provider) IsRemoteControlAllowed() bool {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return provider.isRemoteAllowed
}

// GetRemoteControlState 获取被控开关与关闭次数，区分设备信息更新与开关关闭。
func (provider *Provider) GetRemoteControlState() (bool, uint64) {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return provider.isRemoteAllowed, provider.remoteDisableRevision
}

// SetRemoteControlAllowed 保存并更新被控开关，取值变化时通知全部订阅者。
// 保存失败时开关保持原值并返回错误。
func (provider *Provider) SetRemoteControlAllowed(isAllowed bool) error {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	if provider.isRemoteAllowed == isAllowed {
		return nil
	}

	if err := provider.saveSettings(storedSettings{IsRemoteControlAllowed: isAllowed, IsPrivacyModeEnabled: provider.isPrivacyModeEnabled}); err != nil {
		return err
	}

	provider.isRemoteAllowed = isAllowed

	if !isAllowed {
		provider.remoteDisableRevision++
	}

	provider.notifyLocked()

	return nil
}

// IsPrivacyModeEnabled 返回被控时是否让本机屏幕显示遮罩，默认关闭。
func (provider *Provider) IsPrivacyModeEnabled() bool {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return provider.isPrivacyModeEnabled
}

// SetPrivacyModeEnabled 保存防窥设置，从下一次会话开始生效；保存失败时保持原值并返回错误。
func (provider *Provider) SetPrivacyModeEnabled(isEnabled bool) error {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	if provider.isPrivacyModeEnabled == isEnabled {
		return nil
	}

	if err := provider.saveSettings(storedSettings{IsRemoteControlAllowed: provider.isRemoteAllowed, IsPrivacyModeEnabled: isEnabled}); err != nil {
		return err
	}

	provider.isPrivacyModeEnabled = isEnabled

	return nil
}

// NotifyChanged 在显示器、HDR 或会话显示器变化时通知订阅者重新读取。
func (provider *Provider) NotifyChanged() {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	provider.notifyLocked()
}

// GetHostInfo 组装当前设备信息快照，显示器与编码器只读缓存，不在请求路径上调用系统接口。
func (provider *Provider) GetHostInfo(_ context.Context) (*desklinkv1.HostInfo, error) {
	isSessionActive := provider.getIsSessionActive()

	provider.mu.Lock()
	defer provider.mu.Unlock()

	return &desklinkv1.HostInfo{
		DeviceName:             provider.deviceName,
		Os:                     parseOperatingSystem(provider.operatingSystemName),
		IsRemoteControlAllowed: provider.isRemoteAllowed,
		Displays:               convertDisplays(provider.displays),
		Encoder:                proto.Clone(provider.encoder).(*desklinkv1.Encoder),
		ActiveDisplayId:        provider.getActiveDisplayIDLocked(isSessionActive),
	}, nil
}

// WatchChanges 订阅变化通知，ctx 取消后返回的 channel 被关闭；通知合并，订阅者慢时只保留一次待处理通知。
func (provider *Provider) WatchChanges(ctx context.Context) <-chan struct{} {
	changes := make(chan struct{}, 1)

	provider.mu.Lock()
	provider.subscribers[changes] = struct{}{}
	provider.mu.Unlock()

	go func() {
		<-ctx.Done()

		provider.mu.Lock()
		delete(provider.subscribers, changes)
		provider.mu.Unlock()

		close(changes)
	}()

	return changes
}

// saveSettings 原子写入开关文件，没有配置路径时跳过。
func (provider *Provider) saveSettings(settings storedSettings) error {
	if provider.settingsPath == "" {
		return nil
	}

	content, err := json.Marshal(settings)

	if err != nil {
		return fmt.Errorf("序列化被控开关失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(provider.settingsPath), 0o755); err != nil {
		return fmt.Errorf("创建被控开关目录失败: %w", err)
	}

	temporaryPath := provider.settingsPath + ".new"

	if err := os.WriteFile(temporaryPath, content, settingsFileMode); err != nil {
		return fmt.Errorf("写入被控开关文件失败: %w", err)
	}

	if err := os.Rename(temporaryPath, provider.settingsPath); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("替换被控开关文件失败: %w", err)
	}

	return nil
}

// notifyLocked 向全部订阅者发送一次通知，调用方必须持有 mu。
func (provider *Provider) notifyLocked() {
	for subscriber := range provider.subscribers {
		select {
		case subscriber <- struct{}{}:
		default:
		}
	}
}

// parseOperatingSystem 把 runtime.GOOS 转换为接口枚举，其他系统返回 UNSPECIFIED。
func parseOperatingSystem(goos string) desklinkv1.OperatingSystem {
	switch goos {
	case "windows":
		return desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS
	case "darwin":
		return desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS
	default:
		return desklinkv1.OperatingSystem_OPERATING_SYSTEM_UNSPECIFIED
	}
}
