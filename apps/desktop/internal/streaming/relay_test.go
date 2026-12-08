// 中继降档单元测试，使用假时钟、假链路查询与假会话
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package streaming

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// fakeSession 记录 Restream 收到的画质选择。
type fakeSession struct {
	mutex      sync.Mutex
	selections []quality.Selection
	err        error
}

func (session *fakeSession) Restream(ctx context.Context, selection quality.Selection) error {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	session.selections = append(session.selections, selection)

	return session.err
}

func (session *fakeSession) getSelections() []quality.Selection {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	return append([]quality.Selection(nil), session.selections...)
}

// relayFixture 是一个正在监视的会话。
type relayFixture struct {
	*serviceFixture
	session *fakeSession
	ticks   chan time.Time
	monitor *RelayMonitor
	cancel  context.CancelFunc
	done    chan struct{}
}

// startRelayFixture 创建服务替身并启动监视，初始链路由 isRelay 决定，当前画质为 current。
func startRelayFixture(t *testing.T, isRelay bool, current quality.Selection, requested quality.Selection) *relayFixture {
	t.Helper()

	base := newServiceFixture(t)
	ticks := make(chan time.Time)
	session := &fakeSession{}
	clients := func() (Clients, error) {
		return Clients{Peer: base.peer, Links: base.links}, nil
	}
	capabilityGetter := func(ctx context.Context) (quality.ControllerCapability, error) {
		return quality.ControllerCapability{Width: 3024, Height: 1964, RefreshHz: 120, DecoderCodecs: []quality.Codec{quality.CodecH264, quality.CodecHEVC}}, nil
	}
	monitor := NewRelayMonitor(RelayOptions{
		Resolver: NewResolver(clients, capabilityGetter),
		Sessions: base.sessions,
		Emitter:  base.emitter,
		NewTicker: func(interval time.Duration) (<-chan time.Time, func()) {
			assert.Equal(t, 2*time.Second, interval)

			return ticks, func() {}
		},
		Interval: relayPollInterval,
	})

	if isRelay {
		base.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		monitor.Watch(ctx, WatchParams{
			DeviceID:  testDeviceID,
			Session:   session,
			Selection: current,
			Requested: requested,
			IsRelay:   isRelay,
		})
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	return &relayFixture{serviceFixture: base, session: session, ticks: ticks, monitor: monitor, cancel: cancel, done: done}
}

// tick 触发一次轮询并等待它处理完，处理完成的标志是下一次 tick 能被接收。
func (fixture *relayFixture) tick(t *testing.T) {
	t.Helper()

	select {
	case fixture.ticks <- time.Time{}:
	case <-time.After(testWait):
		t.Fatal("监视没有接收 tick")
	}

	select {
	case fixture.ticks <- time.Time{}:
	case <-time.After(testWait):
		t.Fatal("监视没有处理完上一次 tick")
	}
}

// hdSelection 返回高清档画质，用作降档前的画质。
func smoothSelection() quality.Selection {
	return quality.Selection{
		Preset:      quality.PresetSmooth,
		Resolution:  quality.Resolution{Width: 1920, Height: 1080},
		FPS:         120,
		BitrateMbps: 10,
		Codec:       quality.CodecAuto,
	}
}

func hdSelection() quality.Selection {
	return quality.Selection{
		Preset:      quality.PresetHD,
		Resolution:  quality.Resolution{Width: 3840, Height: 2160},
		FPS:         60,
		BitrateMbps: 50,
		Codec:       quality.CodecAuto,
	}
}

func TestResolveForConnectUsesSmoothPresetWhenRelay(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)

	result, isRelay, err := fixture.service.resolver.ResolveForConnect(context.Background(), testDeviceID, "", quality.PresetHD, nil)

	require.NoError(t, err)
	assert.True(t, isRelay)
	assert.Equal(t, quality.PresetSmooth, result.Options.Selection.Preset)
	assert.LessOrEqual(t, result.Options.Selection.BitrateMbps, 10.0)
}

func TestResolveForConnectKeepsRequestedPresetWhenDirect(t *testing.T) {
	fixture := newServiceFixture(t)

	result, isRelay, err := fixture.service.resolver.ResolveForConnect(context.Background(), testDeviceID, "", quality.PresetHD, nil)

	require.NoError(t, err)
	assert.False(t, isRelay)
	assert.Equal(t, quality.PresetHD, result.Options.Selection.Preset)
}

func TestResolveForConnectTreatsLinkFailureAsDirect(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.links.err = errors.New("链路查询失败")

	_, isRelay, err := fixture.service.resolver.ResolveForConnect(context.Background(), testDeviceID, "", quality.PresetBalanced, nil)

	require.NoError(t, err)
	assert.False(t, isRelay)
}

func TestWatchRestreamsOnceAndEmitsEventWhenDirectBecomesRelay(t *testing.T) {
	fixture := startRelayFixture(t, false, hdSelection(), hdSelection())

	fixture.tick(t)
	assert.Empty(t, fixture.session.getSelections())
	assert.Equal(t, 0, fixture.emitter.countEvents())

	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)
	fixture.tick(t)

	event := fixture.emitter.waitEvent(t)
	selections := fixture.session.getSelections()

	require.Len(t, selections, 1)
	assert.Equal(t, quality.PresetSmooth, selections[0].Preset)
	assert.LessOrEqual(t, selections[0].BitrateMbps, 10.0)
	assert.Equal(t, "quality:relay-downgraded", event.name)
	assert.Equal(t, RelayDowngradedResponse{
		DeviceID:       testDeviceID,
		PreviousPreset: "hd",
		Message:        "已切换到中继，画质降为流畅",
	}, event.payload)

	fixture.tick(t)
	fixture.tick(t)

	assert.Len(t, fixture.session.getSelections(), 1)
	assert.Equal(t, 1, fixture.emitter.countEvents())
}

func TestWatchEmitsDirectRestoredWithoutRestream(t *testing.T) {
	fixture := startRelayFixture(t, true, quality.Selection{Preset: quality.PresetSmooth}, hdSelection())

	fixture.tick(t)
	assert.Empty(t, fixture.session.getSelections())

	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_DIRECT)
	fixture.tick(t)

	event := fixture.emitter.waitEvent(t)

	assert.Equal(t, "quality:direct-restored", event.name)
	assert.Equal(t, DirectRestoredResponse{DeviceID: testDeviceID, PreviousPreset: "hd"}, event.payload)
	assert.Empty(t, fixture.session.getSelections())

	fixture.tick(t)
	assert.Equal(t, 1, fixture.emitter.countEvents())
}

func TestWatchDoesNotEmitDirectRestoredWhenRequestedPresetWasSmooth(t *testing.T) {
	smooth := quality.Selection{Preset: quality.PresetSmooth}
	fixture := startRelayFixture(t, true, smooth, smooth)

	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_DIRECT)
	fixture.tick(t)
	fixture.tick(t)

	assert.Equal(t, 0, fixture.emitter.countEvents())
}

func TestWatchRetriesDowngradeAfterRestreamFailure(t *testing.T) {
	fixture := startRelayFixture(t, false, hdSelection(), hdSelection())
	fixture.session.err = errors.New("重新串流失败")
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)

	fixture.tick(t)
	fixture.tick(t)

	assert.GreaterOrEqual(t, len(fixture.session.getSelections()), 1)
	assert.Equal(t, 0, fixture.emitter.countEvents())

	fixture.session.mutex.Lock()
	fixture.session.err = nil
	fixture.session.mutex.Unlock()

	fixture.tick(t)
	fixture.emitter.waitEvent(t)
}

func TestWatchDoesNotEmitDowngradedWhenConnectionAlreadyEnded(t *testing.T) {
	fixture := startRelayFixture(t, false, hdSelection(), hdSelection())
	fixture.session.err = fmt.Errorf("会话已结束: %w", connector.ErrConnectionStopped)
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)

	fixture.tick(t)

	assert.Equal(t, 0, fixture.emitter.countEvents())
}

func TestWatchSkipsTickWhenLinkQueryFails(t *testing.T) {
	fixture := startRelayFixture(t, false, hdSelection(), hdSelection())
	fixture.links.mutex.Lock()
	fixture.links.err = errors.New("本机服务不可达")
	fixture.links.mutex.Unlock()

	fixture.tick(t)
	fixture.tick(t)

	assert.Empty(t, fixture.session.getSelections())
	assert.Equal(t, 0, fixture.emitter.countEvents())
}

func TestWatchRemovesSessionWhenCanceled(t *testing.T) {
	fixture := startRelayFixture(t, false, hdSelection(), hdSelection())
	fixture.tick(t)

	_, isFound := fixture.sessions.Get(testDeviceID)
	assert.True(t, isFound)

	fixture.cancel()
	<-fixture.done

	_, isFound = fixture.sessions.Get(testDeviceID)
	assert.False(t, isFound)
}

func TestRestorePresetFailsWhileStillRelay(t *testing.T) {
	fixture := startRelayFixture(t, false, hdSelection(), hdSelection())
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)
	fixture.tick(t)
	fixture.emitter.waitEvent(t)

	err := fixture.service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID})

	require.Error(t, err)
	assert.Equal(t, "当前仍为中继连接", err.Error())
	assert.Len(t, fixture.session.getSelections(), 1)
}

func TestRestorePresetRestreamsWithOriginalPresetWhenDirect(t *testing.T) {
	fixture := startRelayFixture(t, false, hdSelection(), hdSelection())
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)
	fixture.tick(t)
	fixture.emitter.waitEvent(t)

	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_DIRECT)

	require.NoError(t, fixture.service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID}))

	selections := fixture.session.getSelections()

	require.Len(t, selections, 2)
	assert.Equal(t, quality.PresetHD, selections[1].Preset)
	assert.Equal(t, uint32(3840), selections[1].Resolution.Width)

	state, isFound := fixture.sessions.Get(testDeviceID)
	require.True(t, isFound)
	assert.False(t, state.IsDowngraded)
	assert.Equal(t, quality.PresetHD, state.Selection.Preset)

	assert.ErrorIs(t, fixture.service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID}), ErrNothingToRestore)
}

func TestRestorePresetFailsWithoutSession(t *testing.T) {
	fixture := newServiceFixture(t)

	assert.ErrorIs(t, fixture.service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID}), ErrNoActiveSession)
	assert.ErrorIs(t, fixture.service.RestorePreset(context.Background(), DeviceRequest{}), ErrDeviceIDRequired)
}
