// 画质 Wails 服务单元测试，使用假本地接口客户端、假能力查询与假事件推送
// 创建日期：2026-12-07
// 修改日期：2026-12-10

package streaming

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// testWait 是等待异步结果的上限，只在测试失败时才会耗尽。
const testWait = 2 * time.Second

// testDeviceID 是测试用的对端设备 ID。
const testDeviceID = "node-b"

// recordedEvent 是一次被推送的事件。
type recordedEvent struct {
	name    string
	payload any
}

// fakeEmitter 记录推送的事件。
type fakeEmitter struct {
	mutex  sync.Mutex
	events []recordedEvent
	signal chan recordedEvent
}

func newFakeEmitter() *fakeEmitter {
	return &fakeEmitter{signal: make(chan recordedEvent, 32)}
}

func (emitter *fakeEmitter) Emit(name string, data ...any) bool {
	event := recordedEvent{name: name, payload: data[0]}

	emitter.mutex.Lock()
	emitter.events = append(emitter.events, event)
	emitter.mutex.Unlock()

	emitter.signal <- event

	return true
}

// waitEvent 等待下一个事件。
func (emitter *fakeEmitter) waitEvent(t *testing.T) recordedEvent {
	t.Helper()

	select {
	case event := <-emitter.signal:
		return event
	case <-time.After(testWait):
		t.Fatal("没有等到事件")

		return recordedEvent{}
	}
}

// countEvents 返回已记录的事件数量。
func (emitter *fakeEmitter) countEvents() int {
	emitter.mutex.Lock()
	defer emitter.mutex.Unlock()

	return len(emitter.events)
}

// fakeStream 是由测试推送快照的假 WatchPeerHostInfo 流。
type fakeStream struct {
	messages chan *desklinkv1.HostInfo
	closed   chan struct{}
	current  *desklinkv1.HostInfo
	once     sync.Once
}

func newFakeStream() *fakeStream {
	return &fakeStream{messages: make(chan *desklinkv1.HostInfo, 8), closed: make(chan struct{})}
}

func (stream *fakeStream) Receive() bool {
	select {
	case host := <-stream.messages:
		stream.current = host

		return true
	case <-stream.closed:
		return false
	}
}

func (stream *fakeStream) Msg() *desklinkv1.WatchPeerHostInfoResponse {
	return &desklinkv1.WatchPeerHostInfoResponse{HostInfo: stream.current}
}

func (stream *fakeStream) Err() error {
	return nil
}

func (stream *fakeStream) Close() error {
	stream.once.Do(func() { close(stream.closed) })

	return nil
}

// fakePeer 是假 PeerClient。
type fakePeer struct {
	mutex          sync.Mutex
	host           *desklinkv1.HostInfo
	hostError      error
	stream         *fakeStream
	watchCount     int
	switchRequests []*desklinkv1.SwitchPeerDisplayRequest
	switchError    error
	hostInfoCount  int
	// isSessionEnded 模拟被控端已结束会话：要求核验会话的请求返回 FailedPrecondition，其余请求仍返回设备信息。
	isSessionEnded bool
}

func (peer *fakePeer) GetPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.GetPeerHostInfoRequest]) (*connect.Response[desklinkv1.GetPeerHostInfoResponse], error) {
	peer.mutex.Lock()
	defer peer.mutex.Unlock()

	peer.hostInfoCount++

	if peer.hostError != nil {
		return nil, peer.hostError
	}

	if peer.isSessionEnded && request.Msg.GetRequireActiveSession() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("被控端已结束会话"))
	}

	return connect.NewResponse(&desklinkv1.GetPeerHostInfoResponse{HostInfo: peer.host}), nil
}

func (peer *fakePeer) WatchPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.WatchPeerHostInfoRequest]) (HostInfoStream, error) {
	peer.mutex.Lock()
	defer peer.mutex.Unlock()

	peer.watchCount++

	return peer.stream, nil
}

func (peer *fakePeer) SwitchPeerDisplay(ctx context.Context, request *connect.Request[desklinkv1.SwitchPeerDisplayRequest]) (*connect.Response[desklinkv1.SwitchPeerDisplayResponse], error) {
	peer.mutex.Lock()
	defer peer.mutex.Unlock()

	peer.switchRequests = append(peer.switchRequests, request.Msg)

	if peer.switchError != nil {
		return nil, peer.switchError
	}

	return connect.NewResponse(&desklinkv1.SwitchPeerDisplayResponse{}), nil
}

func (peer *fakePeer) getWatchCount() int {
	peer.mutex.Lock()
	defer peer.mutex.Unlock()

	return peer.watchCount
}

// fakeLinks 是假 LinkClient，链路类型可在测试中修改。
type fakeLinks struct {
	mutex sync.Mutex
	kind  desklinkv1.LinkKind
	err   error
}

func (links *fakeLinks) ListPeerLinks(ctx context.Context, request *connect.Request[desklinkv1.ListPeerLinksRequest]) (*connect.Response[desklinkv1.ListPeerLinksResponse], error) {
	links.mutex.Lock()
	defer links.mutex.Unlock()

	if links.err != nil {
		return nil, links.err
	}

	return connect.NewResponse(&desklinkv1.ListPeerLinksResponse{PeerLinks: []*desklinkv1.PeerLink{
		{DeviceId: "other", Kind: desklinkv1.LinkKind_LINK_KIND_RELAY},
		{DeviceId: testDeviceID, Kind: links.kind},
	}}), nil
}

func (links *fakeLinks) setKind(kind desklinkv1.LinkKind) {
	links.mutex.Lock()
	defer links.mutex.Unlock()

	links.kind = kind
}

// newTestHost 返回 Windows 被控端快照，含 4K 主屏与 1080p 副屏。
func newTestHost() *desklinkv1.HostInfo {
	return &desklinkv1.HostInfo{
		DeviceName:      "办公室电脑",
		Os:              desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		ActiveDisplayId: "display-1",
		Displays: []*desklinkv1.Display{
			{
				Id:           "display-1",
				Name:         "主显示器",
				IsPrimary:    true,
				NativeMode:   &desklinkv1.DisplayMode{Width: 3840, Height: 2160, RefreshHz: 144},
				MaxRefreshHz: 144,
			},
			{
				Id:           "display-2",
				Name:         "副显示器",
				NativeMode:   &desklinkv1.DisplayMode{Width: 1920, Height: 1080, RefreshHz: 60},
				MaxRefreshHz: 60,
			},
		},
		Encoder: &desklinkv1.Encoder{
			Codecs: []*desklinkv1.CodecSupport{
				{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_H264},
				{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_HEVC, Supports_10Bit: true},
			},
			Limits: []*desklinkv1.EncodeLimit{
				{Width: 3840, Height: 2160, MaxFps: 120},
				{Width: 1920, Height: 1080, MaxFps: 240},
			},
		},
	}
}

// serviceFixture 汇总一个测试服务及其全部替身。
type serviceFixture struct {
	service  *Service
	peer     *fakePeer
	links    *fakeLinks
	emitter  *fakeEmitter
	store    *Store
	sessions *SessionRegistry
}

// newServiceFixture 创建使用假依赖的画质服务。
func newServiceFixture(t *testing.T) *serviceFixture {
	t.Helper()

	peer := &fakePeer{host: newTestHost(), stream: newFakeStream()}
	links := &fakeLinks{kind: desklinkv1.LinkKind_LINK_KIND_DIRECT}
	emitter := newFakeEmitter()
	logger := slog.New(slog.DiscardHandler)
	store, err := NewStore(filepath.Join(t.TempDir(), "quality.json"), logger)
	require.NoError(t, err)

	sessions := NewSessionRegistry()
	clients := func() (Clients, error) {
		return Clients{Peer: peer, Links: links}, nil
	}
	capabilityGetter := func(ctx context.Context) (quality.ControllerCapability, error) {
		return quality.ControllerCapability{
			Width:          3024,
			Height:         1964,
			RefreshHz:      120,
			IsHDRSupported: true,
			DecoderCodecs:  []quality.Codec{quality.CodecH264, quality.CodecHEVC},
		}, nil
	}
	resolver := NewResolver(clients, capabilityGetter)
	relay := NewRelayMonitor(RelayOptions{Resolver: resolver, Sessions: sessions, Emitter: emitter, Logger: logger})
	service := NewService(Options{
		Emitter:    emitter,
		Clients:    clients,
		Capability: capabilityGetter,
		Store:      store,
		Sessions:   sessions,
		Relay:      relay,
		Logger:     logger,
	})

	t.Cleanup(func() { _ = service.ServiceShutdown() })

	return &serviceFixture{service: service, peer: peer, links: links, emitter: emitter, store: store, sessions: sessions}
}

func TestGetQualityOptionsReturnsContractJSON(t *testing.T) {
	fixture := newServiceFixture(t)

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)

	encoded, err := json.Marshal(response)
	require.NoError(t, err)

	decoded := map[string]any{}
	require.NoError(t, json.Unmarshal(encoded, &decoded))

	for _, key := range []string{
		"deviceId", "host", "controller", "selectedDisplayId", "isVirtualDisplay", "isRelay",
		"resolutions", "frameRates", "codecs", "hdr", "bitrate", "presets", "selection", "adjustments",
	} {
		assert.Contains(t, decoded, key)
	}

	host, isMap := decoded["host"].(map[string]any)
	require.True(t, isMap)

	for _, key := range []string{"deviceName", "os", "activeDisplayId", "displays"} {
		assert.Contains(t, host, key)
	}

	displays, isList := host["displays"].([]any)
	require.True(t, isList)

	firstDisplay, isMap := displays[0].(map[string]any)
	require.True(t, isMap)

	for _, key := range []string{"id", "name", "isPrimary", "width", "height", "maxRefreshHz", "isHdrEnabled"} {
		assert.Contains(t, firstDisplay, key)
	}

	assertKeys(t, decoded["controller"], "width", "height", "refreshHz", "isHdrSupported", "decoderCodecs")
	assertKeys(t, decoded["hdr"], "isDisabled", "reason")
	assertKeys(t, decoded["bitrate"], "minMbps", "maxMbps", "stepMbps", "recommendedMbps", "isHigh")
	assertKeys(t, decoded["selection"], "preset", "width", "height", "fps", "bitrateMbps", "codec", "isHdr")
	assertKeys(t, firstOf(t, decoded["resolutions"]), "width", "height", "label", "isDisabled", "reason")
	assertKeys(t, firstOf(t, decoded["frameRates"]), "value", "label", "isDisabled", "reason")
	assertKeys(t, firstOf(t, decoded["codecs"]), "value", "label", "isDisabled", "reason")
	assertKeys(t, firstOf(t, decoded["presets"]), "value", "label", "width", "height", "fps", "bitrateMbps")

	assert.Equal(t, testDeviceID, response.DeviceID)
	assert.Equal(t, "windows", response.Host.OS)
	assert.Equal(t, "办公室电脑", response.Host.DeviceName)
	assert.Equal(t, "display-1", response.SelectedDisplayID)
	assert.False(t, response.IsVirtualDisplay)
	assert.False(t, response.IsRelay)
	assert.Equal(t, "balanced", response.Selection.Preset)
	assert.Equal(t, []string{"H.264", "HEVC"}, response.Controller.DecoderCodecs)
	assert.Len(t, response.Presets, 3)
	assert.Len(t, response.Host.Displays, 2)
}

// assertKeys 断言 JSON 对象包含全部键。
func assertKeys(t *testing.T, value any, keys ...string) {
	t.Helper()

	object, isMap := value.(map[string]any)
	require.True(t, isMap)

	for _, key := range keys {
		assert.Contains(t, object, key)
	}
}

// firstOf 返回 JSON 数组的第一个元素。
func firstOf(t *testing.T, value any) any {
	t.Helper()

	list, isList := value.([]any)
	require.True(t, isList)
	require.NotEmpty(t, list)

	return list[0]
}

func TestGetQualityOptionsAppendsVirtualDisplayInPrivacyMode(t *testing.T) {
	fixture := newServiceFixture(t)

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{
		DeviceID:      testDeviceID,
		IsPrivacyMode: true,
	})

	require.NoError(t, err)
	assert.True(t, response.IsVirtualDisplay)
	assert.Equal(t, "virtual-privacy", response.SelectedDisplayID)

	last := response.Host.Displays[len(response.Host.Displays)-1]
	assert.Equal(t, DisplayResponse{ID: "virtual-privacy", Name: "虚拟显示器（防窥）"}, last)
}

func TestGetQualityOptionsMarksRelayLink(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)
	assert.True(t, response.IsRelay)
	assert.Equal(t, "smooth", response.Selection.Preset)
	assert.LessOrEqual(t, response.Selection.BitrateMbps, 10.0)
}

func TestGetQualityOptionsEmitsEventWhenHostChanges(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
	require.NoError(t, err)

	changedHost := newTestHost()
	changedHost.Displays = changedHost.Displays[:1]
	changedHost.DeviceName = "新名称"
	fixture.peer.stream.messages <- changedHost

	event := fixture.emitter.waitEvent(t)

	assert.Equal(t, "quality:options", event.name)

	payload, isResponse := event.payload.(QualityOptionsResponse)
	require.True(t, isResponse)
	assert.Equal(t, "新名称", payload.Host.DeviceName)
	assert.Len(t, payload.Host.Displays, 1)
	assert.Equal(t, testDeviceID, payload.DeviceID)
}

func TestGetQualityOptionsSubscribesOnlyOncePerDevice(t *testing.T) {
	fixture := newServiceFixture(t)

	for range 3 {
		_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
		require.NoError(t, err)
	}

	assert.Equal(t, 1, fixture.peer.getWatchCount())
}

func TestStopWatchingHostInfoAllowsResubscribe(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
	require.NoError(t, err)
	require.NoError(t, fixture.service.StopWatchingHostInfo(DeviceRequest{DeviceID: testDeviceID}))

	fixture.peer.mutex.Lock()
	fixture.peer.stream = newFakeStream()
	fixture.peer.mutex.Unlock()

	_, err = fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
	require.NoError(t, err)
	assert.Equal(t, 2, fixture.peer.getWatchCount())
	assert.NoError(t, fixture.service.StopWatchingHostInfo(DeviceRequest{DeviceID: "unknown"}))
}

func TestSaveQualitySelectionReturnsRecomputedResult(t *testing.T) {
	fixture := newServiceFixture(t)

	response, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{
		DeviceID:    testDeviceID,
		Preset:      "custom",
		Width:       1920,
		Height:      1080,
		FPS:         120,
		BitrateMbps: 22,
		Codec:       "HEVC",
	})

	require.NoError(t, err)
	assert.Equal(t, "custom", response.Selection.Preset)
	assert.Equal(t, uint32(1920), response.Selection.Width)
	assert.Equal(t, uint32(120), response.Selection.FPS)
	assert.Equal(t, 22.0, response.Selection.BitrateMbps)
	assert.Equal(t, "HEVC", response.Selection.Codec)
	assert.Greater(t, response.Bitrate.RecommendedMbps, 0.0)

	hasFrameRate120 := false

	for _, frameRate := range response.FrameRates {
		if frameRate.Value == 120 && !frameRate.IsDisabled {
			hasFrameRate120 = true
		}
	}

	assert.True(t, hasFrameRate120)

	saved := fixture.store.GetDevice(testDeviceID)
	assert.Equal(t, "custom", saved.Preset)
	require.NotNil(t, saved.Custom)
	assert.Equal(t, uint32(120), saved.Custom.FPS)

	next, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
	require.NoError(t, err)
	assert.Equal(t, "custom", next.Selection.Preset)
}

func TestSaveQualitySelectionRejectsUnknownPreset(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "ultra"})

	assert.ErrorIs(t, err, ErrUnsupportedPreset)
}

func TestSaveQualitySelectionKeepsPresetSelection(t *testing.T) {
	fixture := newServiceFixture(t)

	response, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "hd"})

	require.NoError(t, err)
	assert.Equal(t, "hd", response.Selection.Preset)
	assert.Equal(t, uint32(3840), response.Selection.Width)
}

func TestDefaultPresetAcceptsOnlyThreePresets(t *testing.T) {
	fixture := newServiceFixture(t)

	preset, err := fixture.service.GetDefaultPreset()
	require.NoError(t, err)
	assert.Equal(t, "balanced", preset)

	require.NoError(t, fixture.service.SetDefaultPreset(DefaultPresetRequest{Preset: "smooth"}))

	preset, err = fixture.service.GetDefaultPreset()
	require.NoError(t, err)
	assert.Equal(t, "smooth", preset)

	for _, invalid := range []string{"custom", "ultra", ""} {
		err = fixture.service.SetDefaultPreset(DefaultPresetRequest{Preset: invalid})

		require.Error(t, err)
		assert.Equal(t, "不支持的档位", err.Error())
	}

	preset, _ = fixture.service.GetDefaultPreset()
	assert.Equal(t, "smooth", preset)
}

func TestNewDeviceUsesDefaultPreset(t *testing.T) {
	fixture := newServiceFixture(t)
	require.NoError(t, fixture.service.SetDefaultPreset(DefaultPresetRequest{Preset: "hd"}))

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)
	assert.Equal(t, "hd", response.Selection.Preset)
}

func TestSwitchDisplayCallsPeerWhenSessionActive(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.sessions.Set(testDeviceID, SessionState{Session: &fakeSession{}})

	response, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})

	require.NoError(t, err)
	require.Len(t, fixture.peer.switchRequests, 1)
	assert.Equal(t, "display-2", fixture.peer.switchRequests[0].GetDisplayId())
	assert.Equal(t, testDeviceID, fixture.peer.switchRequests[0].GetDeviceId())
	assert.Equal(t, "display-2", response.SelectedDisplayID)
	assert.Equal(t, "display-2", fixture.store.GetDevice(testDeviceID).DisplayID)
}

func TestSwitchDisplayOnlyRemembersWithoutSession(t *testing.T) {
	fixture := newServiceFixture(t)

	response, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})

	require.NoError(t, err)
	assert.Empty(t, fixture.peer.switchRequests)
	assert.Equal(t, "display-2", response.SelectedDisplayID)

	next, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
	require.NoError(t, err)
	assert.Equal(t, "display-2", next.SelectedDisplayID)
}

func TestSwitchDisplayKeepsFollowingDefaultPreset(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})
	require.NoError(t, err)

	require.NoError(t, fixture.service.SetDefaultPreset(DefaultPresetRequest{Preset: "hd"}))

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)
	assert.Equal(t, "hd", response.Selection.Preset)
	assert.Equal(t, "display-2", response.SelectedDisplayID)
}

func TestSwitchDisplayUpdatesSessionDisplayAndRestreamsOnNewScreen(t *testing.T) {
	fixture := newServiceFixture(t)
	session := &fakeSession{}
	fixture.sessions.Set(testDeviceID, SessionState{
		Session:   session,
		DisplayID: "display-1",
		Selection: hdSelection(),
	})

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})
	require.NoError(t, err)

	state, isFound := fixture.sessions.Get(testDeviceID)
	require.True(t, isFound)
	assert.Equal(t, "display-2", state.DisplayID)

	selections := session.getSelections()

	require.Len(t, selections, 1)
	assert.Equal(t, uint32(1920), selections[0].Resolution.Width)
	assert.Equal(t, selections[0], state.Selection)
}

func TestRestorePresetAfterSwitchDisplayUsesNewDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	session := &fakeSession{}
	fixture.sessions.Set(testDeviceID, SessionState{
		Session:           session,
		DisplayID:         "display-1",
		Selection:         smoothSelection(),
		IsDowngraded:      true,
		PreviousSelection: hdSelection(),
	})

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})
	require.NoError(t, err)
	require.NoError(t, fixture.service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID}))

	selections := session.getSelections()

	require.NotEmpty(t, selections)
	last := selections[len(selections)-1]
	assert.Equal(t, quality.PresetHD, last.Preset)
	assert.Equal(t, uint32(1920), last.Resolution.Width)
}

func TestSwitchDisplayReturnsPeerError(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.sessions.Set(testDeviceID, SessionState{Session: &fakeSession{}})
	fixture.peer.switchError = connect.NewError(connect.CodeFailedPrecondition, errors.New("没有活动连接"))

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})

	assert.Error(t, err)
}

func TestSwitchDisplayRejectsVirtualDisplayWhenSessionActive(t *testing.T) {
	fixture := newServiceFixture(t)
	session := &fakeSession{}
	fixture.sessions.Set(testDeviceID, SessionState{Session: session, Selection: quality.Selection{Preset: quality.PresetHD}})

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: virtualDisplayID})

	assert.ErrorIs(t, err, ErrPrivacyDisplayInSession)
	assert.Empty(t, fixture.peer.switchRequests)
	assert.Empty(t, session.getSelections())
	assert.Empty(t, fixture.store.GetDevice(testDeviceID).DisplayID)

	state, _ := fixture.sessions.Get(testDeviceID)
	assert.Empty(t, state.DisplayID)
	assert.False(t, state.IsPrivacyMode)
}

func TestSwitchDisplayRemembersVirtualDisplayWithoutSession(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: virtualDisplayID})

	require.NoError(t, err)
	assert.Empty(t, fixture.peer.switchRequests)
	assert.Equal(t, virtualDisplayID, fixture.store.GetDevice(testDeviceID).DisplayID)
}

func TestErrorsUseChineseMessages(t *testing.T) {
	fixture := newServiceFixture(t)

	failure, detailError := connect.NewErrorDetail(&desklinkv1.ConnectFailure{Reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE})
	require.NoError(t, detailError)

	offline := connect.NewError(connect.CodeUnavailable, errors.New("对端无响应"))
	offline.AddDetail(failure)
	fixture.peer.hostError = offline

	_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
	require.Error(t, err)
	assert.Equal(t, "对方设备不在线", err.Error())

	unreachable := NewService(Options{
		Store: fixture.store,
		Clients: func() (Clients, error) {
			return Clients{}, ErrLocalServiceUnavailable
		},
	})

	_, err = unreachable.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})
	require.Error(t, err)
	assert.Equal(t, "无法连接本机 DeskLink 服务", err.Error())
}

func TestGetQualityOptionsRejectsEmptyDeviceID(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{})

	assert.ErrorIs(t, err, ErrDeviceIDRequired)
}

func TestGetQualityOptionsFailsWhenCapabilityUnavailable(t *testing.T) {
	fixture := newServiceFixture(t)
	service := NewService(Options{
		Store: fixture.store,
		Clients: func() (Clients, error) {
			return Clients{Peer: fixture.peer, Links: fixture.links}, nil
		},
		Capability: func(ctx context.Context) (quality.ControllerCapability, error) {
			return quality.ControllerCapability{}, errors.New("显示查询失败")
		},
	})

	_, err := service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "读取本机显示能力失败")
}

func TestRestorePresetWithoutRelayMonitorReturnsNoSession(t *testing.T) {
	fixture := newServiceFixture(t)
	service := NewService(Options{Store: fixture.store, Sessions: fixture.sessions})

	assert.ErrorIs(t, service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID}), ErrNoActiveSession)
}

func TestBuildConnectQualityReturnsSavedCustomSelection(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{
		DeviceID:    testDeviceID,
		Preset:      "custom",
		Width:       1920,
		Height:      1080,
		FPS:         120,
		BitrateMbps: 22,
		Codec:       "HEVC",
	})
	require.NoError(t, err)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Equal(t, quality.PresetCustom, plan.Requested.Preset)
	assert.Equal(t, uint32(1920), plan.Requested.Resolution.Width)
	assert.Equal(t, uint32(120), plan.Requested.FPS)
	assert.Equal(t, 22.0, plan.Requested.BitrateMbps)
	assert.Equal(t, quality.PresetCustom, plan.Selection.Preset)
	assert.False(t, plan.IsRelay)
}

func TestBuildConnectQualityUsesRelaySmoothAndKeepsRequested(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)

	_, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "hd"})
	require.NoError(t, err)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.True(t, plan.IsRelay)
	assert.Equal(t, quality.PresetSmooth, plan.Selection.Preset)
	assert.Equal(t, quality.PresetHD, plan.Requested.Preset)
}

func TestBuildConnectQualityFallsBackToDirectWhenLinkUnavailable(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.links.err = errors.New("链路接口不可用")

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.False(t, plan.IsRelay)
	assert.Equal(t, quality.PresetBalanced, plan.Selection.Preset)
}

func TestBuildConnectQualityReturnsUnavailableForIPAddressWithoutQueryingPeer(t *testing.T) {
	fixture := newServiceFixture(t)

	for _, address := range []string{"192.168.37.128", "fe80::1", "100.64.0.2"} {
		_, err := fixture.service.BuildConnectQuality(context.Background(), address)

		assert.ErrorIs(t, err, deskservice.ErrConnectQualityUnavailable, address)
	}

	fixture.peer.mutex.Lock()
	defer fixture.peer.mutex.Unlock()

	assert.Zero(t, fixture.peer.hostInfoCount, "IP 直连在会话建立前不查询对端设备信息")
}

func TestBuildConnectQualityReadsDisplayFromMemoryThenStore(t *testing.T) {
	fixture := newServiceFixture(t)
	require.NoError(t, fixture.store.SetDeviceDisplay(testDeviceID, "display-2"))

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Equal(t, "display-2", plan.DisplayID, "内存没有状态时取已保存的显示器")
	assert.False(t, plan.IsPrivacyMode)

	_, err = fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID, DisplayID: "display-1", IsPrivacyMode: true})
	require.NoError(t, err)

	plan, err = fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Equal(t, "display-1", plan.DisplayID, "内存状态优先")
	assert.False(t, plan.IsPrivacyMode, "被控端未实现防窥，连接计划不使用界面传入的防窥标记")
}

// setHostPrimaryNative 把被控端主屏原生分辨率改为指定值。
func setHostPrimaryNative(fixture *serviceFixture, width uint32, height uint32) {
	fixture.peer.host.Displays[0].NativeMode = &desklinkv1.DisplayMode{Width: width, Height: height, RefreshHz: 60}
}

// assertWithinResolution 断言选择的分辨率不超过给定上限。
func assertWithinResolution(t *testing.T, selection quality.Selection, width uint32, height uint32) {
	t.Helper()

	assert.LessOrEqual(t, selection.Resolution.Width, width)
	assert.LessOrEqual(t, selection.Resolution.Height, height)
}

func TestBuildConnectQuality_PrivacyOn_UsesPhysicalDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)

	_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID, IsPrivacyMode: true})
	require.NoError(t, err)

	_, err = fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "hd", IsPrivacyMode: true})
	require.NoError(t, err)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assertWithinResolution(t, plan.Selection, 1920, 1080)
	assert.False(t, plan.IsPrivacyMode)
}

func TestBuildConnectQualityUsesPhysicalDisplayForVirtualDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)
	require.NoError(t, fixture.store.SaveDevice(testDeviceID, DeviceSetting{Preset: "hd", DisplayID: virtualDisplayID}))

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Empty(t, plan.DisplayID, "虚拟显示器编号不能作为连接的显示器编号发给被控端")
	assert.False(t, plan.IsPrivacyMode)
	assertWithinResolution(t, plan.Selection, 1920, 1080)
}

func TestBuildConnectQualityUsesPhysicalDisplayForMemoryVirtualDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: virtualDisplayID})
	require.NoError(t, err)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Empty(t, plan.DisplayID)
	assert.False(t, plan.IsPrivacyMode)
	assertWithinResolution(t, plan.Selection, 1920, 1080)
}

func TestSaveQualitySelectionAfterWatchSessionUsesPhysicalDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)

	_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID, IsPrivacyMode: true})
	require.NoError(t, err)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)
	require.NoError(t, err)

	session := &fakeSession{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		fixture.service.WatchSession(ctx, testDeviceID, nil, plan)
	}()

	require.Eventually(t, func() bool {
		state, isFound := fixture.sessions.Get(testDeviceID)

		if !isFound {
			return false
		}

		state.Session = session
		fixture.sessions.Set(testDeviceID, state)

		return true
	}, testWait, time.Millisecond)

	t.Cleanup(func() {
		cancel()
		<-done
	})

	state, _ := fixture.sessions.Get(testDeviceID)

	assert.False(t, state.IsPrivacyMode, "会话状态由连接计划派生，不带防窥标记")

	_, err = fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "hd", IsPrivacyMode: true})
	require.NoError(t, err)

	selections := session.getSelections()

	require.NotEmpty(t, selections, "档位变化时会话重新串流")
	assertWithinResolution(t, selections[len(selections)-1], 1920, 1080)
}

// startFixtureSession 按连接计划登记会话并写入假会话，返回假会话与结束会话的函数。
func startFixtureSession(t *testing.T, fixture *serviceFixture, plan deskservice.ConnectQuality) (*fakeSession, func()) {
	t.Helper()

	session := &fakeSession{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		fixture.service.WatchSession(ctx, testDeviceID, nil, plan)
	}()

	require.Eventually(t, func() bool {
		state, isFound := fixture.sessions.Get(testDeviceID)

		if !isFound {
			return false
		}

		state.Session = session
		fixture.sessions.Set(testDeviceID, state)

		return true
	}, testWait, time.Millisecond)

	var isStopped bool

	stopSession := func() {
		if isStopped {
			return
		}

		isStopped = true

		cancel()
		<-done
	}

	t.Cleanup(stopSession)

	return session, stopSession
}

// waitOptionsEvent 等待下一个 quality:options 事件并返回其 payload，跳过其他事件。
func waitOptionsEvent(t *testing.T, emitter *fakeEmitter) QualityOptionsResponse {
	t.Helper()

	for range 8 {
		event := emitter.waitEvent(t)

		if event.name != optionsEventName {
			continue
		}

		payload, isResponse := event.payload.(QualityOptionsResponse)
		require.True(t, isResponse)

		return payload
	}

	t.Fatal("没有等到 quality:options 事件")

	return QualityOptionsResponse{}
}

func TestQualityResponse_SessionWithPrivacyOn_MatchesActualStream(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)
	require.NoError(t, err)

	session, _ := startFixtureSession(t, fixture, plan)
	state, _ := fixture.sessions.Get(testDeviceID)

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID, IsPrivacyMode: true})

	require.NoError(t, err)
	assert.Equal(t, buildSelectionResponse(state.Selection), response.Selection, "有会话时响应与会话实际档位一致")
	assert.LessOrEqual(t, response.Selection.Width, uint32(1920))
	assert.LessOrEqual(t, response.Selection.Height, uint32(1080))
	assert.False(t, response.IsVirtualDisplay)

	saved, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "hd", IsPrivacyMode: true})

	require.NoError(t, err)

	selections := session.getSelections()

	require.NotEmpty(t, selections, "档位变化时会话重新串流")

	streamed := selections[len(selections)-1]

	assert.Equal(t, buildSelectionResponse(streamed), saved.Selection, "保存响应与实际重新串流的档位一致")
	assertWithinResolution(t, streamed, 1920, 1080)
	assert.LessOrEqual(t, saved.Selection.Width, uint32(1920))
	assert.LessOrEqual(t, saved.Selection.Height, uint32(1080))
	assert.False(t, saved.IsVirtualDisplay)
}

func TestQualityResponse_SessionWithMemoryVirtualDisplay_UsesPhysicalDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: virtualDisplayID})
	require.NoError(t, err)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)
	require.NoError(t, err)

	startFixtureSession(t, fixture, plan)

	state, _ := fixture.sessions.Get(testDeviceID)

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)
	assert.Equal(t, buildSelectionResponse(state.Selection), response.Selection)
	assert.LessOrEqual(t, response.Selection.Width, uint32(1920))
	assert.LessOrEqual(t, response.Selection.Height, uint32(1080))
	assert.False(t, response.IsVirtualDisplay)
	assert.NotEqual(t, virtualDisplayID, response.SelectedDisplayID)
}

func TestQualityOptionsEvent_SessionWithPrivacyOn_MatchesSessionSelection(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)
	require.NoError(t, err)

	startFixtureSession(t, fixture, plan)

	state, _ := fixture.sessions.Get(testDeviceID)

	_, err = fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID, IsPrivacyMode: true})
	require.NoError(t, err)

	fixture.peer.stream.messages <- fixture.peer.host

	payload := waitOptionsEvent(t, fixture.emitter)

	assert.Equal(t, buildSelectionResponse(state.Selection), payload.Selection)
	assert.LessOrEqual(t, payload.Selection.Width, uint32(1920))
	assert.LessOrEqual(t, payload.Selection.Height, uint32(1080))
	assert.False(t, payload.IsVirtualDisplay)
}

func TestGetQualityOptions_NoSessionPrivacyOn_StillUsesVirtualDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	setHostPrimaryNative(fixture, 1920, 1080)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)
	require.NoError(t, err)

	_, stopSession := startFixtureSession(t, fixture, plan)

	stopSession()

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID, IsPrivacyMode: true})

	require.NoError(t, err)
	assert.True(t, response.IsVirtualDisplay, "会话结束后连接前预览仍按防窥虚拟显示器计算")
	assert.Equal(t, virtualDisplayID, response.SelectedDisplayID)
}

func TestBuildConnectQualityFallsBackWhenSavedDisplayMissing(t *testing.T) {
	fixture := newServiceFixture(t)
	require.NoError(t, fixture.store.SetDeviceDisplay(testDeviceID, "display-9"))

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Equal(t, "display-1", plan.DisplayID, "保存的显示器不存在时使用回退后的显示器编号")
	assert.Equal(t, "display-9", fixture.store.GetDevice(testDeviceID).DisplayID, "不改写已保存的显示器")
}

func TestBuildConnectQualityFallsBackWhenMemoryDisplayMissing(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID, DisplayID: "display-9"})
	require.NoError(t, err)

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Equal(t, "display-1", plan.DisplayID, "内存状态里的显示器不存在时使用回退后的显示器编号")
}

func TestBuildConnectDisplayID(t *testing.T) {
	host := newTestHost()
	options := quality.Options{Display: host.GetDisplays()[0]}

	assert.Empty(t, BuildConnectDisplayID("", options), "请求为空时保持由被控端选择默认显示器")
	assert.Equal(t, "display-1", BuildConnectDisplayID("display-1", options))
	assert.Equal(t, "display-1", BuildConnectDisplayID("display-9", options), "请求的显示器不存在时使用 options 里的显示器编号")

	secondary := quality.Options{Display: host.GetDisplays()[1]}

	assert.Equal(t, "display-2", BuildConnectDisplayID("display-2", secondary), "请求存在时返回原值")
}

func TestBuildConnectQualityDoesNotChangeDeviceState(t *testing.T) {
	fixture := newServiceFixture(t)
	require.NoError(t, fixture.store.SetDeviceDisplay(testDeviceID, "display-2"))

	_, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)
	require.NoError(t, err)

	fixture.service.mutex.Lock()
	defer fixture.service.mutex.Unlock()

	assert.Empty(t, fixture.service.devices, "构建连接画质不创建内存设备状态")
}

func TestBuildConnectQualityRejectsEmptyDeviceID(t *testing.T) {
	fixture := newServiceFixture(t)

	_, err := fixture.service.BuildConnectQuality(context.Background(), "")

	assert.ErrorIs(t, err, ErrDeviceIDRequired)
}

func TestBuildConnectQualityReturnsHostError(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.peer.hostError = errors.New("被控端不可读")

	_, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	assert.Error(t, err)
}

// startSessionWatch 在后台启动 WatchSession 并等待会话登记，返回取消函数与退出信号。
func startSessionWatch(t *testing.T, fixture *serviceFixture, plan deskservice.ConnectQuality) (context.CancelFunc, chan struct{}) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		fixture.service.WatchSession(ctx, testDeviceID, nil, plan)
	}()

	require.Eventually(t, func() bool {
		_, isFound := fixture.sessions.Get(testDeviceID)

		return isFound
	}, testWait, time.Millisecond)

	t.Cleanup(cancel)

	return cancel, done
}

// waitSessionDone 等待 WatchSession 返回。
func waitSessionDone(t *testing.T, done chan struct{}) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("WatchSession 没有在 ctx 取消后返回")
	}
}

func TestWatchSessionEnablesSwitchDisplayAndRemovesAfterCancel(t *testing.T) {
	fixture := newServiceFixture(t)
	cancel, done := startSessionWatch(t, fixture, deskservice.ConnectQuality{DisplayID: "display-1"})

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})

	require.NoError(t, err)
	require.Len(t, fixture.peer.switchRequests, 1, "会话期间切换显示器会通知被控端")
	assert.Equal(t, "display-2", fixture.peer.switchRequests[0].GetDisplayId())

	cancel()
	waitSessionDone(t, done)

	_, isFound := fixture.sessions.Get(testDeviceID)

	assert.False(t, isFound, "ctx 取消后会话登记已删除")

	_, err = fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-1"})

	require.NoError(t, err)
	assert.Len(t, fixture.peer.switchRequests, 1, "会话结束后不再通知被控端")
}

func TestWatchSessionWithoutRelayMonitorStillRegistersSession(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.service.relay = nil
	plan := deskservice.ConnectQuality{DisplayID: "display-1", IsPrivacyMode: true, Selection: smoothSelection()}
	cancel, done := startSessionWatch(t, fixture, plan)

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-1", state.DisplayID)
	assert.True(t, state.IsPrivacyMode)
	assert.Equal(t, smoothSelection(), state.Selection)

	cancel()
	waitSessionDone(t, done)

	_, isFound = fixture.sessions.Get(testDeviceID)

	assert.False(t, isFound)
}

func TestWatchSessionMarksRelayDowngradeSoRestorePresetWorks(t *testing.T) {
	fixture := newServiceFixture(t)
	plan := deskservice.ConnectQuality{
		DisplayID: "display-1",
		Selection: smoothSelection(),
		Requested: hdSelection(),
		IsRelay:   true,
	}
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)
	startSessionWatch(t, fixture, plan)

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.True(t, state.IsDowngraded)
	assert.Equal(t, hdSelection(), state.PreviousSelection)

	err := fixture.service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID})

	assert.ErrorIs(t, err, ErrStillRelay, "会话已登记，恢复档位能找到会话并按链路判定")
}

// registerSession 登记一个使用假会话的活动会话并返回该假会话。
func registerSession(fixture *serviceFixture, state SessionState) *fakeSession {
	session := &fakeSession{}
	state.Session = session
	state.DisplayID = "display-1"
	fixture.sessions.Set(testDeviceID, state)

	return session
}

func TestSaveQualitySelectionDuringSessionRestreams(t *testing.T) {
	fixture := newServiceFixture(t)
	session := registerSession(fixture, SessionState{Selection: quality.Selection{Preset: quality.PresetBalanced}})

	response, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "smooth"})

	require.NoError(t, err)

	selections := session.getSelections()

	require.Len(t, selections, 1)
	assert.Equal(t, quality.PresetSmooth, selections[0].Preset)
	assert.Equal(t, "smooth", response.Selection.Preset)

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, quality.PresetSmooth, state.Selection.Preset)
	assert.False(t, state.IsDowngraded)
	assert.Equal(t, quality.Selection{}, state.PreviousSelection)
	assert.Equal(t, "smooth", fixture.store.GetDevice(testDeviceID).Preset)
}

func TestSaveQualitySelectionDuringSessionSkipsRestreamWhenUnchanged(t *testing.T) {
	fixture := newServiceFixture(t)
	result, err := fixture.service.resolver.Resolve(context.Background(), ResolveParams{
		DeviceID:  testDeviceID,
		DisplayID: "display-1",
		Selection: quality.Selection{Preset: quality.PresetSmooth},
	})
	require.NoError(t, err)

	session := registerSession(fixture, SessionState{Selection: result.Options.Selection})

	_, err = fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "smooth"})

	require.NoError(t, err)
	assert.Empty(t, session.getSelections())
}

func TestGetQualityOptionsReturnsSessionSelectionInsteadOfSaved(t *testing.T) {
	fixture := newServiceFixture(t)
	registerSession(fixture, SessionState{Selection: quality.Selection{Preset: quality.PresetBalanced}})
	require.NoError(t, fixture.store.SaveDevice(testDeviceID, DeviceSetting{Preset: "hd"}))

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)
	assert.Equal(t, "balanced", response.Selection.Preset)

	fixture.sessions.Remove(testDeviceID)

	response, err = fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)
	assert.Equal(t, "hd", response.Selection.Preset, "会话结束后回到已保存设置")
}

func TestGetQualityOptionsReturnsDowngradedSessionSelectionAfterDirectRestored(t *testing.T) {
	fixture := newServiceFixture(t)
	registerSession(fixture, SessionState{
		Selection:         smoothSelection(),
		IsDowngraded:      true,
		PreviousSelection: hdSelection(),
	})
	require.NoError(t, fixture.store.SaveDevice(testDeviceID, DeviceSetting{Preset: "hd"}))

	response, err := fixture.service.GetQualityOptions(context.Background(), QualityOptionsRequest{DeviceID: testDeviceID})

	require.NoError(t, err)
	assert.False(t, response.IsRelay)
	assert.Equal(t, "smooth", response.Selection.Preset)
}

func TestSaveQualitySelectionDuringRelayUpdatesRestoreTarget(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)

	relayResult, err := fixture.service.resolver.Resolve(context.Background(), ResolveParams{
		DeviceID:  testDeviceID,
		DisplayID: "display-1",
		Selection: quality.Selection{Preset: quality.PresetHD},
		IsRelay:   true,
	})
	require.NoError(t, err)

	session := registerSession(fixture, SessionState{
		Selection:         relayResult.Options.Selection,
		IsDowngraded:      true,
		PreviousSelection: quality.Selection{Preset: quality.PresetBalanced},
	})

	response, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "hd"})

	require.NoError(t, err)
	assert.True(t, response.IsRelay)
	assert.Empty(t, session.getSelections(), "中继期间保存不升档")

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, quality.PresetHD, state.PreviousSelection.Preset)
	assert.True(t, state.IsDowngraded)
	assert.Equal(t, quality.PresetSmooth, state.Selection.Preset)

	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_DIRECT)
	require.NoError(t, fixture.service.RestorePreset(context.Background(), DeviceRequest{DeviceID: testDeviceID}))

	selections := session.getSelections()

	require.Len(t, selections, 1)
	assert.Equal(t, quality.PresetHD, selections[0].Preset)
}

func TestSaveQualitySelectionDuringRelayWithSmoothClearsDowngrade(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.links.setKind(desklinkv1.LinkKind_LINK_KIND_RELAY)

	relayResult, err := fixture.service.resolver.Resolve(context.Background(), ResolveParams{
		DeviceID:  testDeviceID,
		DisplayID: "display-1",
		Selection: quality.Selection{Preset: quality.PresetSmooth},
		IsRelay:   true,
	})
	require.NoError(t, err)

	session := registerSession(fixture, SessionState{
		Selection:         relayResult.Options.Selection,
		IsDowngraded:      true,
		PreviousSelection: hdSelection(),
	})

	_, err = fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "smooth"})

	require.NoError(t, err)
	assert.Empty(t, session.getSelections())

	state, _ := fixture.sessions.Get(testDeviceID)

	assert.False(t, state.IsDowngraded)
	assert.Equal(t, quality.PresetSmooth, state.PreviousSelection.Preset)
}

func TestSaveQualitySelectionReturnsErrorWhenRestreamFails(t *testing.T) {
	fixture := newServiceFixture(t)
	session := registerSession(fixture, SessionState{Selection: quality.Selection{Preset: quality.PresetBalanced}})
	session.err = errors.New("串流进程已退出")

	_, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "smooth"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "按新档位重新串流失败")
	assert.ErrorIs(t, err, session.err)

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, quality.PresetBalanced, state.Selection.Preset)
	assert.Equal(t, "smooth", fixture.store.GetDevice(testDeviceID).Preset)
}

func TestSaveQualitySelectionWithoutSessionDoesNotRestream(t *testing.T) {
	fixture := newServiceFixture(t)

	response, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "smooth"})

	require.NoError(t, err)
	assert.Equal(t, "smooth", response.Selection.Preset)

	_, isFound := fixture.sessions.Get(testDeviceID)

	assert.False(t, isFound)
}

func TestSaveQualitySelectionWithNilSessionOnlySaves(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.sessions.Set(testDeviceID, SessionState{Selection: quality.Selection{Preset: quality.PresetBalanced}})

	_, err := fixture.service.SaveQualitySelection(context.Background(), SaveQualitySelectionRequest{DeviceID: testDeviceID, Preset: "smooth"})

	require.NoError(t, err)

	state, _ := fixture.sessions.Get(testDeviceID)

	assert.Equal(t, quality.PresetBalanced, state.Selection.Preset)
}

// fakeSwitchSession 记录切换显示器重新串流的调用，并执行传入的 switchFn。
type fakeSwitchSession struct {
	mutex             sync.Mutex
	restreamCount     int
	switchRestreamLog []quality.Selection
	switchFnCount     int
	restreamError     error
}

func (session *fakeSwitchSession) Restream(ctx context.Context, selection quality.Selection) error {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	session.restreamCount++

	return nil
}

func (session *fakeSwitchSession) RestreamWithSwitch(ctx context.Context, selection quality.Selection, switchFn func(ctx context.Context) error) error {
	session.mutex.Lock()
	session.switchRestreamLog = append(session.switchRestreamLog, selection)
	session.mutex.Unlock()

	switchError := switchFn(ctx)

	session.mutex.Lock()
	session.switchFnCount++
	session.mutex.Unlock()

	if switchError != nil {
		return switchError
	}

	return session.restreamError
}

func (session *fakeSwitchSession) getSwitchRestreamLog() []quality.Selection {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	return append([]quality.Selection(nil), session.switchRestreamLog...)
}

func (session *fakeSwitchSession) getSwitchFnCount() int {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	return session.switchFnCount
}

func (session *fakeSwitchSession) getRestreamCount() int {
	session.mutex.Lock()
	defer session.mutex.Unlock()

	return session.restreamCount
}

// useSameModeDisplays 把两块显示器都改为 1920x1080@60，使切换前后算出的画质选择相同。
func useSameModeDisplays(fixture *serviceFixture) {
	for _, display := range fixture.peer.host.GetDisplays() {
		display.NativeMode = &desklinkv1.DisplayMode{Width: 1920, Height: 1080, RefreshHz: 60}
		display.MaxRefreshHz = 60
	}
}

func TestSwitchDisplay_SameSelection_Restreams(t *testing.T) {
	fixture := newServiceFixture(t)
	useSameModeDisplays(fixture)

	result, err := fixture.service.resolver.Resolve(context.Background(), ResolveParams{
		DeviceID:  testDeviceID,
		DisplayID: "display-1",
		Selection: quality.Selection{Preset: quality.PresetBalanced},
	})
	require.NoError(t, err)

	session := &fakeSwitchSession{}
	fixture.sessions.Set(testDeviceID, SessionState{
		Session:   session,
		DisplayID: "display-1",
		Selection: result.Options.Selection,
	})

	_, err = fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})
	require.NoError(t, err)

	switchLog := session.getSwitchRestreamLog()

	require.Len(t, switchLog, 1, "选择不变时也必须重新串流")
	assert.Equal(t, result.Options.Selection, switchLog[0])
	assert.Equal(t, 1, session.getSwitchFnCount(), "switchFn 在重新串流过程中执行")
	require.Len(t, fixture.peer.switchRequests, 1)
	assert.Equal(t, "display-2", fixture.peer.switchRequests[0].GetDisplayId())
	assert.Equal(t, 0, session.getRestreamCount(), "切换显示器不走普通 Restream")

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-2", state.DisplayID)
	assert.Equal(t, result.Options.Selection, state.Selection)
}

func TestSwitchDisplayWhenSwitchFnFailsKeepsSessionAndStore(t *testing.T) {
	fixture := newServiceFixture(t)
	useSameModeDisplays(fixture)
	fixture.peer.switchError = connect.NewError(connect.CodeUnavailable, errors.New("被控端回滚了原显示器"))

	session := &fakeSwitchSession{}
	oldSelection := quality.Selection{Preset: quality.PresetBalanced, Resolution: quality.Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 20, Codec: quality.CodecAuto}
	fixture.sessions.Set(testDeviceID, SessionState{
		Session:   session,
		DisplayID: "display-1",
		Selection: oldSelection,
	})
	require.NoError(t, fixture.store.SetDeviceDisplay(testDeviceID, "display-1"))

	_, err := fixture.service.SwitchDisplay(context.Background(), SwitchDisplayRequest{DeviceID: testDeviceID, DisplayID: "display-2"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "切换显示器失败")
	assert.Equal(t, 1, session.getSwitchFnCount())

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-1", state.DisplayID)
	assert.Equal(t, oldSelection, state.Selection)
	assert.Equal(t, "display-1", fixture.store.GetDevice(testDeviceID).DisplayID)
}

// RestreamWithSwitch 让通用假会话也满足 Session 接口，记录画质选择并执行 switchFn。
func (session *fakeSession) RestreamWithSwitch(ctx context.Context, selection quality.Selection, switchFn func(ctx context.Context) error) error {
	session.mutex.Lock()
	session.selections = append(session.selections, selection)
	session.mutex.Unlock()

	if err := switchFn(ctx); err != nil {
		return err
	}

	return session.err
}

func TestCheckSessionExitReturnsNewSelectionWhenHostSwitchedDisplay(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.peer.host.ActiveDisplayId = "display-2"
	fixture.sessions.Set(testDeviceID, SessionState{DisplayID: "display-1", Selection: hdSelection()})

	selection, isSwitched := fixture.service.checkSessionExit(context.Background(), testDeviceID)

	require.True(t, isSwitched)
	assert.Equal(t, uint32(1920), selection.Resolution.Width, "按被控端新显示器重算画质")

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-2", state.DisplayID)
	assert.Equal(t, selection, state.Selection)
}

func TestCheckSessionExitDoesNotReconnectAfterHostEndedSession(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.peer.isSessionEnded = true
	fixture.peer.host.ActiveDisplayId = "display-1"
	fixture.sessions.Set(testDeviceID, SessionState{DisplayID: "display-2", Selection: hdSelection()})

	_, isSwitched := fixture.service.checkSessionExit(context.Background(), testDeviceID)

	assert.False(t, isSwitched, "被控端结束会话后改报主屏，不能当作切换显示器重新启动 Moonlight")
}

func TestCheckSessionExitTreatsMissingDisplayAsSwitched(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.peer.host.Displays = fixture.peer.host.Displays[:1]
	fixture.sessions.Set(testDeviceID, SessionState{DisplayID: "display-2", Selection: hdSelection()})

	_, isSwitched := fixture.service.checkSessionExit(context.Background(), testDeviceID)

	assert.True(t, isSwitched, "原显示器已不在被控端列表中")

	state, _ := fixture.sessions.Get(testDeviceID)

	assert.Equal(t, "display-1", state.DisplayID)
}

func TestCheckSessionExitReportsUnchangedWhenDisplayStillActive(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.sessions.Set(testDeviceID, SessionState{DisplayID: "display-1", Selection: hdSelection()})

	_, isSwitched := fixture.service.checkSessionExit(context.Background(), testDeviceID)

	assert.False(t, isSwitched, "用户关闭窗口时被控端显示器没有变化")

	state, _ := fixture.sessions.Get(testDeviceID)

	assert.Equal(t, "display-1", state.DisplayID)
	assert.Equal(t, hdSelection(), state.Selection)
}

func TestCheckSessionExitReportsUnchangedWhenHostInfoFails(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.peer.hostError = errors.New("被控端不可读")
	fixture.sessions.Set(testDeviceID, SessionState{DisplayID: "display-1", Selection: hdSelection()})

	_, isSwitched := fixture.service.checkSessionExit(context.Background(), testDeviceID)

	assert.False(t, isSwitched)
}

func TestCheckSessionExitSkipsSessionWhenQualityPlanBuildFailed(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.peer.host.ActiveDisplayId = "display-2"
	fixture.sessions.Set(testDeviceID, SessionState{Selection: hdSelection()})

	_, isSwitched := fixture.service.checkSessionExit(context.Background(), testDeviceID)

	assert.False(t, isSwitched, "画质计划构建失败、会话未登记显示器时不判断")

	_, isSwitched = fixture.service.checkSessionExit(context.Background(), "node-unknown")

	assert.False(t, isSwitched, "没有会话时不判断")
}

// removeHostPrimaryDisplay 模拟被控端主屏被拔掉后切到 display-2：列表只剩 display-2 且它成为活动显示器。
func removeHostPrimaryDisplay(fixture *serviceFixture) {
	fixture.peer.host.Displays = fixture.peer.host.Displays[1:]
	fixture.peer.host.ActiveDisplayId = "display-2"
}

// assertSessionReconnectsAfterPrimaryRemoved 断言按连接计划登记的会话在主屏被拔掉后判定为被控端切换显示器。
func assertSessionReconnectsAfterPrimaryRemoved(t *testing.T, fixture *serviceFixture) {
	t.Helper()

	plan, err := fixture.service.BuildConnectQuality(context.Background(), testDeviceID)

	require.NoError(t, err)
	assert.Empty(t, plan.DisplayID, "发给被控端的显示器编号保持为空")
	assert.Equal(t, "display-1", plan.StreamDisplayID, "会话登记被控端实际串流的物理主屏")

	startSessionWatch(t, fixture, plan)
	removeHostPrimaryDisplay(fixture)

	_, isSwitched := fixture.service.checkSessionExit(context.Background(), testDeviceID)

	assert.True(t, isSwitched, "主屏被拔掉后被控端切到新主屏，Moonlight 退出应触发重连")

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-2", state.DisplayID)
}

func TestCheckSessionExitReconnectsDefaultSessionWhenPrimaryDisplayRemoved(t *testing.T) {
	fixture := newServiceFixture(t)

	assertSessionReconnectsAfterPrimaryRemoved(t, fixture)
}

func TestCheckSessionExitReconnectsVirtualPrivacySessionWhenPrimaryDisplayRemoved(t *testing.T) {
	fixture := newServiceFixture(t)
	require.NoError(t, fixture.store.SaveDevice(testDeviceID, DeviceSetting{Preset: "hd", DisplayID: virtualDisplayID}))

	assertSessionReconnectsAfterPrimaryRemoved(t, fixture)
}

func TestWatchSessionRegistersStreamDisplayIDWithoutRelayMonitor(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.service.relay = nil
	startSessionWatch(t, fixture, deskservice.ConnectQuality{DisplayID: "display-2", StreamDisplayID: "display-1"})

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-1", state.DisplayID, "没有中继监视时优先登记 StreamDisplayID")
}

func TestWatchSessionRegistersStreamDisplayIDWithRelayMonitor(t *testing.T) {
	fixture := newServiceFixture(t)
	startSessionWatch(t, fixture, deskservice.ConnectQuality{DisplayID: "display-2", StreamDisplayID: "display-1"})

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-1", state.DisplayID, "有中继监视时优先登记 StreamDisplayID")
}

func TestWatchSessionFallsBackToDisplayIDWhenStreamDisplayIDEmpty(t *testing.T) {
	fixture := newServiceFixture(t)
	fixture.service.relay = nil
	cancel, done := startSessionWatch(t, fixture, deskservice.ConnectQuality{DisplayID: "display-2"})

	state, isFound := fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-2", state.DisplayID, "没有中继监视时 StreamDisplayID 为空回退 DisplayID")

	cancel()
	waitSessionDone(t, done)

	fixture.service.relay = NewRelayMonitor(RelayOptions{
		Resolver: fixture.service.resolver,
		Sessions: fixture.sessions,
		Emitter:  fixture.emitter,
		Logger:   slog.New(slog.DiscardHandler),
	})
	startSessionWatch(t, fixture, deskservice.ConnectQuality{DisplayID: "display-2"})

	state, isFound = fixture.sessions.Get(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, "display-2", state.DisplayID, "有中继监视时 StreamDisplayID 为空回退 DisplayID")
}
