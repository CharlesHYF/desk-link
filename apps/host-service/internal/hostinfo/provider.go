// 被控端设备信息提供者，保存被控开关并在变化时通知订阅者
// 创建日期：2026-12-04
// 修改日期：2026-12-04

// Package hostinfo 提供 HostInfoService 使用的被控端设备信息与变化通知。
package hostinfo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// SettingsFileName 是数据目录下保存被控开关的文件名。
const SettingsFileName = "remote-control.json"

// settingsFileMode 是开关文件权限，仅服务账号可读写。
const settingsFileMode = 0o600

// storedSettings 是开关文件的内容。
type storedSettings struct {
	IsRemoteControlAllowed bool `json:"is_remote_control_allowed"`
}

// Provider 组装设备信息快照，显示器、编码器与权限由后续任务接入，当前只有设备名、系统与被控开关。
type Provider struct {
	deviceName   string
	settingsPath string

	mu                  sync.Mutex
	isRemoteAllowed     bool
	subscribers         map[chan struct{}]struct{}
	operatingSystemName string
}

// NewProvider 创建只保存在内存的提供者，被控开关默认开启，重启后不保留。
func NewProvider(deviceName string) *Provider {
	return &Provider{
		deviceName:          deviceName,
		isRemoteAllowed:     true,
		subscribers:         make(map[chan struct{}]struct{}),
		operatingSystemName: runtime.GOOS,
	}
}

// NewPersistentProvider 创建提供者并读取 settingsPath 中保存的被控开关，文件不存在时默认开启。
// 文件无法读取或内容损坏时返回错误，不静默恢复为开启。
func NewPersistentProvider(deviceName string, settingsPath string) (*Provider, error) {
	provider := NewProvider(deviceName)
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

	return provider, nil
}

// IsRemoteControlAllowed 返回是否允许被远程控制。
func (provider *Provider) IsRemoteControlAllowed() bool {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return provider.isRemoteAllowed
}

// SetRemoteControlAllowed 保存并更新被控开关，取值变化时通知全部订阅者。
// 保存失败时开关保持原值并返回错误。
func (provider *Provider) SetRemoteControlAllowed(isAllowed bool) error {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	if provider.isRemoteAllowed == isAllowed {
		return nil
	}

	if err := provider.saveSettings(isAllowed); err != nil {
		return err
	}

	provider.isRemoteAllowed = isAllowed
	provider.notifyLocked()

	return nil
}

// NotifyChanged 在显示器、HDR 或会话显示器变化时通知订阅者重新读取。
func (provider *Provider) NotifyChanged() {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	provider.notifyLocked()
}

// GetHostInfo 组装当前设备信息快照。
func (provider *Provider) GetHostInfo(_ context.Context) (*desklinkv1.HostInfo, error) {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	return &desklinkv1.HostInfo{
		DeviceName:             provider.deviceName,
		Os:                     parseOperatingSystem(provider.operatingSystemName),
		IsRemoteControlAllowed: provider.isRemoteAllowed,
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
func (provider *Provider) saveSettings(isAllowed bool) error {
	if provider.settingsPath == "" {
		return nil
	}

	content, err := json.Marshal(storedSettings{IsRemoteControlAllowed: isAllowed})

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
