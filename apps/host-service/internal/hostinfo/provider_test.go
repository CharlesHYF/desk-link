// 设备信息提供者的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package hostinfo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// notifyWaitTimeout 是等待通知的上限，通知应当立即到达。
const notifyWaitTimeout = 2 * time.Second

func TestGetHostInfoReportsNameSystemAndSwitch(t *testing.T) {
	provider := NewProvider("work-mac")
	provider.operatingSystemName = "darwin"

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "work-mac", hostInfo.GetDeviceName())
	assert.Equal(t, desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS, hostInfo.GetOs())
	assert.True(t, hostInfo.GetIsRemoteControlAllowed())
}

func TestParseOperatingSystemCoversKnownAndUnknown(t *testing.T) {
	assert.Equal(t, desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS, parseOperatingSystem("windows"))
	assert.Equal(t, desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS, parseOperatingSystem("darwin"))
	assert.Equal(t, desklinkv1.OperatingSystem_OPERATING_SYSTEM_UNSPECIFIED, parseOperatingSystem("linux"))
}

func TestSetRemoteControlAllowedNotifiesOnlyOnChange(t *testing.T) {
	provider := NewProvider("work-mac")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := provider.WatchChanges(ctx)

	require.NoError(t, provider.SetRemoteControlAllowed(true))

	select {
	case <-changes:
		t.Fatal("取值没有变化时不应通知")
	default:
	}

	require.NoError(t, provider.SetRemoteControlAllowed(false))

	select {
	case <-changes:
	case <-time.After(notifyWaitTimeout):
		t.Fatal("取值变化后应收到通知")
	}

	assert.False(t, provider.IsRemoteControlAllowed())
}

func TestNotifyChangedCoalescesPendingNotifications(t *testing.T) {
	provider := NewProvider("work-mac")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := provider.WatchChanges(ctx)

	provider.NotifyChanged()
	provider.NotifyChanged()
	provider.NotifyChanged()

	<-changes

	select {
	case <-changes:
		t.Fatal("多次通知应合并为一次")
	default:
	}
}

func TestWatchChangesClosesChannelWhenContextCanceled(t *testing.T) {
	provider := NewProvider("work-mac")
	ctx, cancel := context.WithCancel(context.Background())
	changes := provider.WatchChanges(ctx)

	cancel()

	select {
	case _, isOpen := <-changes:
		assert.False(t, isOpen)
	case <-time.After(notifyWaitTimeout):
		t.Fatal("取消后 channel 应被关闭")
	}

	provider.NotifyChanged()
}

func TestPersistentProviderKeepsSwitchAfterRestart(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), "nested", SettingsFileName)

	first, err := NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)
	assert.True(t, first.IsRemoteControlAllowed())
	require.NoError(t, first.SetRemoteControlAllowed(false))

	second, err := NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)
	assert.False(t, second.IsRemoteControlAllowed())

	require.NoError(t, second.SetRemoteControlAllowed(true))

	third, err := NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)
	assert.True(t, third.IsRemoteControlAllowed())
}

func TestPersistentProviderRejectsCorruptSettingsFile(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), SettingsFileName)
	require.NoError(t, os.WriteFile(settingsPath, []byte("not json"), 0o600))

	_, err := NewPersistentProvider("work-mac", settingsPath)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "解析被控开关文件失败")
}

func TestPersistentProviderKeepsOldValueWhenSaveFails(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))

	provider, err := NewPersistentProvider("work-mac", filepath.Join(t.TempDir(), SettingsFileName))
	require.NoError(t, err)

	provider.settingsPath = filepath.Join(blocker, SettingsFileName)
	err = provider.SetRemoteControlAllowed(false)

	require.Error(t, err)
	assert.True(t, provider.IsRemoteControlAllowed())
}
