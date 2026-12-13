// 设备信息提供者的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package hostinfo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/display"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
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

func TestPrivacyModeIsOffByDefault(t *testing.T) {
	assert.False(t, NewProvider("work-mac").IsPrivacyModeEnabled())

	provider, err := NewPersistentProvider("work-mac", filepath.Join(t.TempDir(), SettingsFileName))
	require.NoError(t, err)
	assert.False(t, provider.IsPrivacyModeEnabled())
}

func TestPersistentProviderKeepsPrivacyModeAfterRestart(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), SettingsFileName)

	first, err := NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)
	require.NoError(t, first.SetPrivacyModeEnabled(true))
	require.NoError(t, first.SetRemoteControlAllowed(false))

	second, err := NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)
	assert.True(t, second.IsPrivacyModeEnabled())
	assert.False(t, second.IsRemoteControlAllowed())

	require.NoError(t, second.SetPrivacyModeEnabled(false))

	third, err := NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)
	assert.False(t, third.IsPrivacyModeEnabled())
	assert.False(t, third.IsRemoteControlAllowed())
}

func TestPersistentProviderReadsOldSettingsFileWithPrivacyOff(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), SettingsFileName)
	require.NoError(t, os.WriteFile(settingsPath, []byte(`{"is_remote_control_allowed":true}`), 0o600))

	provider, err := NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)

	assert.True(t, provider.IsRemoteControlAllowed())
	assert.False(t, provider.IsPrivacyModeEnabled())
}

func TestPersistentProviderKeepsOldPrivacyModeWhenSaveFails(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))

	provider, err := NewPersistentProvider("work-mac", filepath.Join(t.TempDir(), SettingsFileName))
	require.NoError(t, err)

	provider.settingsPath = filepath.Join(blocker, SettingsFileName)
	err = provider.SetPrivacyModeEnabled(true)

	require.Error(t, err)
	assert.False(t, provider.IsPrivacyModeEnabled())
}

// fakeDisplayLister 返回可替换的显示器列表并统计调用次数。
type fakeDisplayLister struct {
	mu       sync.Mutex
	displays []display.Display
	err      error
	calls    int
}

func (lister *fakeDisplayLister) List(_ context.Context) ([]display.Display, error) {
	lister.mu.Lock()
	defer lister.mu.Unlock()

	lister.calls++

	return append([]display.Display(nil), lister.displays...), lister.err
}

func (lister *fakeDisplayLister) set(displays []display.Display, err error) {
	lister.mu.Lock()
	defer lister.mu.Unlock()

	lister.displays = displays
	lister.err = err
}

func (lister *fakeDisplayLister) getCalls() int {
	lister.mu.Lock()
	defer lister.mu.Unlock()

	return lister.calls
}

// fakeEncoderSource 返回可替换的编码能力结果。
type fakeEncoderSource struct {
	mu        sync.Mutex
	modes     []sunshine.CodecMode
	modesErr  error
	limits    []sunshine.EncodeLimit
	limitsErr error
}

func (source *fakeEncoderSource) QueryCodecModes(_ context.Context) ([]sunshine.CodecMode, error) {
	source.mu.Lock()
	defer source.mu.Unlock()

	return source.modes, source.modesErr
}

func (source *fakeEncoderSource) QueryEncodeLimits(_ context.Context) ([]sunshine.EncodeLimit, error) {
	source.mu.Lock()
	defer source.mu.Unlock()

	return source.limits, source.limitsErr
}

// newTestDisplay 创建测试显示器。
func newTestDisplay(displayID string, isPrimary bool) display.Display {
	nativeMode := display.Mode{Width: 3840, Height: 2160, RefreshHz: 60}

	return display.Display{
		ID:           displayID,
		Name:         "显示器 " + displayID,
		IsPrimary:    isPrimary,
		NativeMode:   nativeMode,
		Modes:        []display.Mode{nativeMode, {Width: 1920, Height: 1080, RefreshHz: 120}},
		MaxRefreshHz: 120,
	}
}

// expectNotification 断言在限定时间内收到一次通知。
func expectNotification(t *testing.T, changes <-chan struct{}) {
	t.Helper()

	select {
	case <-changes:
	case <-time.After(notifyWaitTimeout):
		t.Fatal("应收到变化通知")
	}
}

// expectNoNotification 断言短时间内没有通知。
func expectNoNotification(t *testing.T, changes <-chan struct{}) {
	t.Helper()

	select {
	case <-changes:
		t.Fatal("不应收到变化通知")
	case <-time.After(noNotificationWait):
	}
}

// noNotificationWait 是确认没有通知的等待时间。
const noNotificationWait = 100 * time.Millisecond

func TestGetHostInfoReturnsConvertedDisplaysEncoderAndActiveDisplay(t *testing.T) {
	lister := &fakeDisplayLister{displays: []display.Display{newTestDisplay("1", false), newTestDisplay("2", true)}}
	source := &fakeEncoderSource{
		modes:  []sunshine.CodecMode{{Codec: "H.264"}, {Codec: "HEVC", Supports10Bit: true}},
		limits: []sunshine.EncodeLimit{{Width: 3840, Height: 2160, MaxFPS: 120}},
	}
	provider := NewProvider("work-pc", WithDisplayLister(lister.List), WithEncoderSource(source))

	provider.Refresh(context.Background())

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)

	require.Len(t, hostInfo.GetDisplays(), 2)
	assert.Equal(t, "1", hostInfo.GetDisplays()[0].GetId())
	assert.Equal(t, uint32(120), hostInfo.GetDisplays()[0].GetMaxRefreshHz())
	assert.Equal(t, uint32(3840), hostInfo.GetDisplays()[0].GetNativeMode().GetWidth())
	require.Len(t, hostInfo.GetDisplays()[0].GetModes(), 2)
	assert.Equal(t, "2", hostInfo.GetActiveDisplayId(), "没有显式切换时上报主屏")

	require.Len(t, hostInfo.GetEncoder().GetCodecs(), 2)
	assert.Equal(t, desklinkv1.VideoCodec_VIDEO_CODEC_HEVC, hostInfo.GetEncoder().GetCodecs()[1].GetCodec())
	assert.True(t, hostInfo.GetEncoder().GetCodecs()[1].GetSupports_10Bit())
	require.Len(t, hostInfo.GetEncoder().GetLimits(), 1)
	assert.Equal(t, uint32(120), hostInfo.GetEncoder().GetLimits()[0].GetMaxFps())
}

func TestGetHostInfoDoesNotQueryDisplaysOnRequestPath(t *testing.T) {
	lister := &fakeDisplayLister{displays: []display.Display{newTestDisplay("1", true)}}
	provider := NewProvider("work-pc", WithDisplayLister(lister.List))

	provider.Refresh(context.Background())

	for range 5 {
		_, err := provider.GetHostInfo(context.Background())
		require.NoError(t, err)
	}

	assert.Equal(t, 1, lister.getCalls())
}

func TestRefreshDisplaysNotifiesOnlyWhenChanged(t *testing.T) {
	lister := &fakeDisplayLister{displays: []display.Display{newTestDisplay("1", true)}}
	provider := NewProvider("work-pc", WithDisplayLister(lister.List))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := provider.WatchChanges(ctx)

	provider.refreshDisplays(ctx)
	expectNotification(t, changes)

	provider.refreshDisplays(ctx)
	expectNoNotification(t, changes)

	lister.set([]display.Display{newTestDisplay("1", true), newTestDisplay("2", false)}, nil)
	provider.refreshDisplays(ctx)
	expectNotification(t, changes)
}

func TestRefreshDisplaysKeepsPreviousResultOnFailure(t *testing.T) {
	lister := &fakeDisplayLister{displays: []display.Display{newTestDisplay("1", true)}}
	provider := NewProvider("work-pc", WithDisplayLister(lister.List))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	provider.refreshDisplays(ctx)

	changes := provider.WatchChanges(ctx)
	lister.set(nil, errors.New("系统接口失败"))
	provider.refreshDisplays(ctx)

	expectNoNotification(t, changes)

	hostInfo, err := provider.GetHostInfo(ctx)
	require.NoError(t, err)
	require.Len(t, hostInfo.GetDisplays(), 1)
}

func TestRunPollsDisplaysAndNotifiesChange(t *testing.T) {
	lister := &fakeDisplayLister{displays: []display.Display{newTestDisplay("1", true)}}
	provider := NewProvider("work-pc", WithDisplayLister(lister.List), WithPollIntervals(10*time.Millisecond, 0, 0))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		provider.Run(ctx)
	}()

	changes := provider.WatchChanges(ctx)

	require.Eventually(t, func() bool {
		return lister.getCalls() >= 3
	}, notifyWaitTimeout, 5*time.Millisecond)

	for len(changes) > 0 {
		<-changes
	}

	expectNoNotification(t, changes)

	lister.set([]display.Display{newTestDisplay("1", true), newTestDisplay("2", false)}, nil)
	expectNotification(t, changes)

	cancel()

	select {
	case <-done:
	case <-time.After(notifyWaitTimeout):
		t.Fatal("ctx 取消后 Run 应返回")
	}
}

func TestRefreshEncoderFallsBackToH264WhenServerInfoUnreachable(t *testing.T) {
	source := &fakeEncoderSource{
		modesErr: errors.New("serverinfo 不可达"),
		limits:   []sunshine.EncodeLimit{{Width: 3840, Height: 2160, MaxFPS: 120}},
	}
	provider := NewProvider("work-pc", WithEncoderSource(source))

	provider.refreshEncoder(context.Background())

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)
	require.Len(t, hostInfo.GetEncoder().GetCodecs(), 1)
	assert.Equal(t, desklinkv1.VideoCodec_VIDEO_CODEC_H264, hostInfo.GetEncoder().GetCodecs()[0].GetCodec())
	assert.False(t, hostInfo.GetEncoder().GetCodecs()[0].GetSupports_10Bit())
}

func TestRefreshEncoderUsesFourKSixtyWhenCapabilityFileMissing(t *testing.T) {
	source := &fakeEncoderSource{
		modes:     []sunshine.CodecMode{{Codec: "H.264"}, {Codec: "AV1", Supports10Bit: true}},
		limitsErr: sunshine.ErrCapabilityUnavailable,
	}
	provider := NewProvider("work-pc", WithEncoderSource(source))

	provider.refreshEncoder(context.Background())

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)
	require.Len(t, hostInfo.GetEncoder().GetLimits(), 1)
	assert.Equal(t, uint32(3840), hostInfo.GetEncoder().GetLimits()[0].GetWidth())
	assert.Equal(t, uint32(2160), hostInfo.GetEncoder().GetLimits()[0].GetHeight())
	assert.Equal(t, uint32(60), hostInfo.GetEncoder().GetLimits()[0].GetMaxFps())
	assert.Len(t, hostInfo.GetEncoder().GetCodecs(), 2)
}

func TestRefreshEncoderNotifiesOnlyWhenChanged(t *testing.T) {
	source := &fakeEncoderSource{modes: []sunshine.CodecMode{{Codec: "H.264"}, {Codec: "HEVC"}}}
	provider := NewProvider("work-pc", WithEncoderSource(source))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changes := provider.WatchChanges(ctx)

	provider.refreshEncoder(ctx)
	expectNotification(t, changes)

	provider.refreshEncoder(ctx)
	expectNoNotification(t, changes)

	source.mu.Lock()
	source.modes = []sunshine.CodecMode{{Codec: "H.264"}}
	source.mu.Unlock()
	provider.refreshEncoder(ctx)
	expectNotification(t, changes)
}

func TestSunshineEncoderSourceParsesServerInfoAndReadsCapabilityFile(t *testing.T) {
	capabilityPath := filepath.Join(t.TempDir(), "caps.json")
	require.NoError(t, os.WriteFile(capabilityPath, []byte(`{"version":1,"limits":[{"width":1920,"height":1080,"max_fps":240}]}`), 0o600))

	source := NewSunshineEncoderSource(func() (ServerInfoReader, error) {
		return fakeServerInfoReader{info: sunshine.ServerInfo{ServerCodecModeSupport: 0x1 | 0x100 | 0x200}}, nil
	}, capabilityPath)

	modes, err := source.QueryCodecModes(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []sunshine.CodecMode{{Codec: "H.264"}, {Codec: "HEVC", Supports10Bit: true}}, modes)

	limits, err := source.QueryEncodeLimits(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []sunshine.EncodeLimit{{Width: 1920, Height: 1080, MaxFPS: 240}}, limits)
}

func TestSunshineEncoderSourceReportsErrors(t *testing.T) {
	source := NewSunshineEncoderSource(func() (ServerInfoReader, error) {
		return nil, errors.New("Sunshine 未运行")
	}, "")

	_, err := source.QueryCodecModes(context.Background())
	require.Error(t, err)

	_, err = source.QueryEncodeLimits(context.Background())
	require.ErrorIs(t, err, sunshine.ErrCapabilityUnavailable)

	failing := NewSunshineEncoderSource(func() (ServerInfoReader, error) {
		return fakeServerInfoReader{err: errors.New("连接被拒绝")}, nil
	}, "")

	_, err = failing.QueryCodecModes(context.Background())
	require.Error(t, err)
}

// fakeServerInfoReader 返回固定的 serverinfo。
type fakeServerInfoReader struct {
	info sunshine.ServerInfo
	err  error
}

func (reader fakeServerInfoReader) GetServerInfo(_ context.Context) (sunshine.ServerInfo, error) {
	return reader.info, reader.err
}
