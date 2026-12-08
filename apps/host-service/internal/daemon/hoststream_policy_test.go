// 被控端转发随被控开关与登录状态启停、会话结束后取消配对的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-08

package daemon

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// quietPeriod 是确认某件事没有发生时等待的时间。
const quietPeriod = 100 * time.Millisecond

// setRemoteControlAllowed 通过本地接口切换被控开关。
func (fixture *streamFixture) setRemoteControlAllowed(t *testing.T, isAllowed bool) {
	t.Helper()

	_, err := fixture.newLocalClient(t).SetRemoteControlAllowed(context.Background(), connect.NewRequest(&desklinkv1.SetRemoteControlAllowedRequest{IsAllowed: isAllowed}))

	require.NoError(t, err)
}

// containsCall 判断记录里是否出现过指定调用。
func containsCall(recorder *callRecorder, call string) bool {
	for _, recorded := range recorder.getCalls() {
		if recorded == call {
			return true
		}
	}

	return false
}

func TestLANForwardingFollowsRemoteControlSwitch(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.IsLANForwardingEnabled = true
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "开关开启时启动局域网转发", func() bool { return fixture.getLANStartCount() == 1 })

	fixture.setRemoteControlAllowed(t, false)

	waitUntil(t, "关闭开关后停止局域网转发", func() bool { return containsCall(fixture.recorder, "lan-forwarding-close") })

	fixture.setRemoteControlAllowed(t, true)

	waitUntil(t, "重新开启开关后恢复局域网转发", func() bool { return fixture.getLANStartCount() == 2 })
}

func TestForwardingIsNotStartedWhenRemoteControlIsDisabledAtStartup(t *testing.T) {
	fixture := newStreamFixture(t)
	settingsPath := filepath.Join(t.TempDir(), hostinfo.SettingsFileName)
	require.NoError(t, os.WriteFile(settingsPath, []byte(`{"is_remote_control_allowed":false}`), 0o600))

	fixture.options.RemoteSettingsPath = settingsPath
	fixture.options.IsLANForwardingEnabled = true
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning, TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.5")}})
	stop := fixture.runFixture(t)
	defer stop()

	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}
	time.Sleep(quietPeriod)

	assert.Equal(t, 0, fixture.getLANStartCount(), "被控开关关闭时不应监听局域网 Sunshine 端口")
	assert.Empty(t, fixture.getForwardConfigs(), "被控开关关闭时不应监听 tailnet Sunshine 端口")
}

func TestTailnetForwardingStopsWhenRemoteControlIsDisabled(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning, TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.5")}})
	stop := fixture.runFixture(t)
	defer stop()

	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}

	waitUntil(t, "tailnet 转发启动", func() bool { return len(fixture.getForwardConfigs()) == 1 })

	fixture.setRemoteControlAllowed(t, false)

	waitUntil(t, "关闭开关后停止 tailnet 转发", func() bool { return containsCall(fixture.recorder, "forwarding-close") })
}

func TestLANForwardingStartsWithoutLoginEvenWhenLANSettingIsOff(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.IsLANForwardingEnabled = false
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateNeedsLogin})
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "未登录时启动局域网转发", func() bool { return fixture.getLANStartCount() == 1 })
}

func TestLANForwardingStopsAfterLoginWhenLANSettingIsOff(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.IsLANForwardingEnabled = false
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateNeedsLogin})
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "未登录时启动局域网转发", func() bool { return fixture.getLANStartCount() == 1 })

	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning})
	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}

	waitUntil(t, "登录后按设置关闭局域网转发", func() bool { return containsCall(fixture.recorder, "lan-forwarding-close") })
}

// openCodeSession 在局域网地址上用临时连接码申请会话，返回响应。
func (fixture *streamFixture) openCodeSession(t *testing.T) *desklinkv1.RequestSessionResponse {
	t.Helper()

	return fixture.openCodeSessionAs(t, "Control Mac")
}

// openCodeSessionAs 在局域网地址上以指定客户端名用临时连接码申请会话。
func (fixture *streamFixture) openCodeSessionAs(t *testing.T, clientName string) *desklinkv1.RequestSessionResponse {
	t.Helper()

	localClient := fixture.newLocalClient(t)
	_, err := localClient.SetConnectConfirmRequired(context.Background(), connect.NewRequest(&desklinkv1.SetConnectConfirmRequiredRequest{IsRequired: false}))
	require.NoError(t, err)

	info, err := localClient.GetConnectCodeInfo(context.Background(), connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)

	lanClient := desklinkv1connect.NewSessionServiceClient(newLANTestHTTPClient(), "https://"+fixture.options.LANRemoteAPIAddress)
	response, err := lanClient.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: clientName,
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE,
		Credential: info.Msg.GetTemporaryCode(),
	}))
	require.NoError(t, err)

	return response.Msg
}

// submitCodeSessionPin 经局域网地址为连接码会话提交配对 PIN。
func (fixture *streamFixture) submitCodeSessionPin(t *testing.T, response *desklinkv1.RequestSessionResponse, clientName string) {
	t.Helper()

	lanClient := desklinkv1connect.NewSessionServiceClient(newLANTestHTTPClient(), "https://"+fixture.options.LANRemoteAPIAddress)
	_, err := lanClient.SubmitPairingPin(context.Background(), withSessionToken(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  response.GetSessionId(),
		Pin:        "1234",
		ClientName: clientName,
	}, response.GetSessionToken()))

	require.NoError(t, err)
}

// endCodeSession 经局域网地址结束连接码会话。
func (fixture *streamFixture) endCodeSession(t *testing.T, response *desklinkv1.RequestSessionResponse) {
	t.Helper()

	lanClient := desklinkv1connect.NewSessionServiceClient(newLANTestHTTPClient(), "https://"+fixture.options.LANRemoteAPIAddress)
	_, err := lanClient.EndSession(context.Background(), withSessionToken(&desklinkv1.EndSessionRequest{SessionId: response.GetSessionId()}, response.GetSessionToken()))

	require.NoError(t, err)
}

// isListening 判断地址当前是否能建立 TCP 连接。
func isListening(address string) bool {
	conn, err := net.DialTimeout("tcp", address, quietPeriod)

	if err != nil {
		return false
	}

	_ = conn.Close()

	return true
}

func TestCodeSessionEndUnpairsOnlyPairingCreatedBySession(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Other PC", UUID: "uuid-other"},
	}
	fixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-control"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openCodeSession(t)
	fixture.submitCodeSessionPin(t, response, "Control Mac")
	fixture.endCodeSession(t, response)

	assert.Equal(t, []string{"uuid-control"}, fixture.instance.api.getUnpairedUUIDs(), "连接码会话结束后只取消本次新增的配对")
}

func TestCodeSessionEndKeepsSameNameDevicePairedBefore(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Office Mac", UUID: "uuid-same-account-office-mac"},
	}
	fixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Office Mac", UUID: "uuid-code-session"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openCodeSessionAs(t, "Office Mac")
	fixture.submitCodeSessionPin(t, response, "Office Mac")
	fixture.endCodeSession(t, response)

	assert.Equal(t, []string{"uuid-code-session"}, fixture.instance.api.getUnpairedUUIDs(), "同名的已配对设备不能被取消配对")
}

func TestCodeSessionEndWithoutSubmittedPinKeepsSameNameDevicePaired(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Office Mac", UUID: "uuid-same-account-office-mac"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openCodeSessionAs(t, "Office Mac")
	fixture.endCodeSession(t, response)

	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs(), "没有提交过 PIN 的会话没有新增配对，不取消任何配对")
}

func TestReplacedCodeSessionPairingIsRevokedWhenReplacementEnds(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-same-account-control-mac"},
	}
	fixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-session-a"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	firstResponse := fixture.openCodeSession(t)
	fixture.submitCodeSessionPin(t, firstResponse, "Control Mac")

	secondResponse := fixture.openCodeSession(t)
	fixture.endCodeSession(t, secondResponse)

	assert.Equal(t, []string{"uuid-session-a"}, fixture.instance.api.getUnpairedUUIDs(), "被替换的连接码会话新增的配对在新会话结束时取消，同名的已有配对保留")
}

func TestReplacedCodeSessionPairingIsRevokedTogetherWithReplacementPairing(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-session-a"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	firstResponse := fixture.openCodeSession(t)
	fixture.submitCodeSessionPin(t, firstResponse, "Control Mac")

	secondResponse := fixture.openCodeSession(t)
	fixture.instance.api.setPendingPairingID("pair-2")
	fixture.instance.api.setPairedAfterSubmit([]sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-session-b"},
	})
	fixture.submitCodeSessionPin(t, secondResponse, "Control Mac")
	fixture.endCodeSession(t, secondResponse)

	assert.ElementsMatch(t, []string{"uuid-session-a", "uuid-session-b"}, fixture.instance.api.getUnpairedUUIDs(), "新会话结束时同时取消两个会话新增的配对")
}

func TestReplacedCodeSessionWithoutPinLeavesNoPairingToRevoke(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-same-account-control-mac"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	_ = fixture.openCodeSession(t)
	secondResponse := fixture.openCodeSession(t)
	fixture.endCodeSession(t, secondResponse)

	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs(), "旧会话没有提交过 PIN 时不取消任何配对")
}

func TestSameAccountSessionEndKeepsPairing(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-control"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().EndSession(context.Background(), withSessionToken(&desklinkv1.EndSessionRequest{SessionId: response.GetSessionId()}, response.GetSessionToken()))

	require.NoError(t, err)
	assert.Equal(t, 1, fixture.instance.api.getCloseCount(), "同账号会话结束后仍关闭串流")
	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs(), "同账号会话结束后保留配对，控制端不必重新配对")
}

func TestCodeSessionEndKeepsRunningWhenListingPairedClientsFails(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.listClientsError = errors.New("Sunshine 拒绝")
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openCodeSession(t)
	fixture.submitCodeSessionPin(t, response, "Control Mac")
	fixture.endCodeSession(t, response)

	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs())
	assert.True(t, containsText(fixture.output, "无法取消配对"))
}

func TestLANAPIFollowsRemoteControlSwitch(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "开关开启时监听局域网接口", func() bool { return isListening(fixture.options.LANRemoteAPIAddress) })

	fixture.setRemoteControlAllowed(t, false)

	waitUntil(t, "关闭开关后停止监听局域网接口", func() bool { return !isListening(fixture.options.LANRemoteAPIAddress) })

	fixture.setRemoteControlAllowed(t, true)

	waitUntil(t, "重新开启开关后恢复监听局域网接口", func() bool { return isListening(fixture.options.LANRemoteAPIAddress) })
}

func TestLANAPIIsNotListeningWhenRemoteControlIsDisabledAtStartup(t *testing.T) {
	fixture := newStreamFixture(t)
	settingsPath := filepath.Join(t.TempDir(), hostinfo.SettingsFileName)
	require.NoError(t, os.WriteFile(settingsPath, []byte(`{"is_remote_control_allowed":false}`), 0o600))

	fixture.options.RemoteSettingsPath = settingsPath
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	stop := fixture.runFixture(t)
	defer stop()

	time.Sleep(quietPeriod)

	assert.False(t, isListening(fixture.options.LANRemoteAPIAddress), "被控开关关闭时不应监听局域网接口")
}

func TestLANAPIIsNotListeningAfterLoginWhenLANSettingIsOff(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = false
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning})
	stop := fixture.runFixture(t)
	defer stop()

	time.Sleep(quietPeriod)

	assert.False(t, isListening(fixture.options.LANRemoteAPIAddress), "已登录且不允许局域网连接码连接时不应监听局域网接口")
}

func TestLANAPIListensWithoutLoginAndStopsAfterLoginWhenLANSettingIsOff(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = false
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateNeedsLogin})
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "未登录时监听局域网接口", func() bool { return isListening(fixture.options.LANRemoteAPIAddress) })

	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning})
	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}

	waitUntil(t, "登录后按设置停止监听局域网接口", func() bool { return !isListening(fixture.options.LANRemoteAPIAddress) })
}

func TestSunshineStartKeepsExistingPairings(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.IsLANForwardingEnabled = true
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "Sunshine 启动完成并开始转发", func() bool { return fixture.getLANStartCount() == 1 })
	time.Sleep(quietPeriod)

	require.Equal(t, 0, fixture.instance.api.getUnpairAllCount(), "同账号设备的配对由控制端本地持久化，被控端重启不能取消全部配对")
}

// countCalls 统计记录里指定调用出现的次数。
func countCalls(recorder *callRecorder, call string) int {
	total := 0

	for _, recorded := range recorder.getCalls() {
		if recorded == call {
			total++
		}
	}

	return total
}

// listConnectionRecords 经本地接口读取全部连接记录。
func (fixture *streamFixture) listConnectionRecords(t *testing.T) []*desklinkv1.ConnectionRecord {
	t.Helper()

	response, err := fixture.newLocalClient(t).ListConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ListConnectionRecordsRequest{}))
	require.NoError(t, err)

	return response.Msg.GetRecords()
}

func TestDisablingRemoteControlEndsSessionWithinOneSecondAndStopsSunshine(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.ConnectionStatePath = filepath.Join(t.TempDir(), "connections.json")
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "Sunshine 启动", func() bool { return countCalls(fixture.recorder, "sunshine-start") == 1 })

	opened := fixture.openSession(t)
	localClient := fixture.newLocalClient(t)

	status, err := localClient.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	require.True(t, status.Msg.GetHasActiveSession())

	disabledAt := time.Now()
	fixture.setRemoteControlAllowed(t, false)

	waitUntil(t, "关闭开关后会话结束", func() bool {
		current, err := localClient.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))

		return err == nil && !current.Msg.GetHasActiveSession()
	})
	assert.Less(t, time.Since(disabledAt), time.Second, "关闭被控开关后 1 秒内必须结束当前会话")

	waitUntil(t, "关闭开关后停止 Sunshine", func() bool { return countCalls(fixture.recorder, "sunshine-stop") == 1 })
	assert.Equal(t, 1, fixture.instance.api.getCloseCount(), "结束会话时应先关闭串流")

	_, err = fixture.newSessionClient().Heartbeat(context.Background(), withSessionToken(&desklinkv1.HeartbeatRequest{SessionId: opened.GetSessionId()}, opened.GetSessionToken()))
	require.Error(t, err, "会话令牌必须失效")

	connectionRecords := fixture.listConnectionRecords(t)

	require.Len(t, connectionRecords, 1)
	assert.False(t, connectionRecords[0].GetIsInProgress())
	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_REMOTE_CONTROL_DISABLED, connectionRecords[0].GetEndReason())

	fixture.setRemoteControlAllowed(t, true)

	waitUntil(t, "重新开启开关后启动 Sunshine", func() bool { return countCalls(fixture.recorder, "sunshine-start") == 2 })

	_, err = fixture.newSessionClient().RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "Control Mac",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))
	require.NoError(t, err, "重新开启后应能再次建立会话")
}

func TestRemoteControlDisabledAtStartupDoesNotStartSunshineUntilEnabled(t *testing.T) {
	fixture := newStreamFixture(t)
	settingsPath := filepath.Join(t.TempDir(), hostinfo.SettingsFileName)
	require.NoError(t, os.WriteFile(settingsPath, []byte(`{"is_remote_control_allowed":false}`), 0o600))

	fixture.options.RemoteSettingsPath = settingsPath
	stop := fixture.runFixture(t)
	defer stop()

	time.Sleep(quietPeriod)

	assert.Equal(t, 0, countCalls(fixture.recorder, "sunshine-start"), "开关关闭时不应启动 Sunshine")

	fixture.setRemoteControlAllowed(t, true)

	waitUntil(t, "开启开关后启动 Sunshine", func() bool { return countCalls(fixture.recorder, "sunshine-start") == 1 })
}

func TestDisablingRemoteControlWithoutSessionStillStopsSunshine(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "Sunshine 启动", func() bool { return countCalls(fixture.recorder, "sunshine-start") == 1 })

	fixture.setRemoteControlAllowed(t, false)

	waitUntil(t, "关闭开关后停止 Sunshine", func() bool { return countCalls(fixture.recorder, "sunshine-stop") == 1 })
	assert.Equal(t, 0, fixture.instance.api.getCloseCount())
}

func TestLANConnectSettingPersistsAndStopsLANAPIAfterRestart(t *testing.T) {
	first := newStreamFixture(t)
	first.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	first.options.IsLANForwardingEnabled = true
	first.options.ConnectCodeSettingsPath = filepath.Join(t.TempDir(), "connect-code.json")
	first.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning})
	stopFirst := first.runFixture(t)

	waitUntil(t, "已登录且允许时监听局域网接口", func() bool { return isListening(first.options.LANRemoteAPIAddress) })
	waitUntil(t, "启动局域网转发", func() bool { return first.getLANStartCount() == 1 })

	localClient := first.newLocalClient(t)
	_, err := localClient.SetLANConnectAllowed(context.Background(), connect.NewRequest(&desklinkv1.SetLANConnectAllowedRequest{IsAllowed: false}))
	require.NoError(t, err)

	waitUntil(t, "关闭后停止监听局域网接口", func() bool { return !isListening(first.options.LANRemoteAPIAddress) })
	waitUntil(t, "关闭后停止局域网转发", func() bool { return containsCall(first.recorder, "lan-forwarding-close") })

	stopFirst()

	second := newStreamFixture(t)
	second.options.LANRemoteAPIAddress = first.options.LANRemoteAPIAddress
	second.options.IsLANForwardingEnabled = true
	second.options.ConnectCodeSettingsPath = first.options.ConnectCodeSettingsPath
	second.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning})
	stopSecond := second.runFixture(t)
	defer stopSecond()

	time.Sleep(quietPeriod)

	info, err := second.newLocalClient(t).GetConnectCodeInfo(context.Background(), connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)
	assert.False(t, info.Msg.GetIsLanConnectAllowed(), "重启后设置仍为不允许")
	assert.False(t, isListening(second.options.LANRemoteAPIAddress), "重启后不应监听局域网接口")
	assert.Equal(t, 0, second.getLANStartCount(), "重启后不应启动局域网转发")

	_, err = second.newLocalClient(t).SetLANConnectAllowed(context.Background(), connect.NewRequest(&desklinkv1.SetLANConnectAllowedRequest{IsAllowed: true}))
	require.NoError(t, err)

	waitUntil(t, "重新允许后恢复监听局域网接口", func() bool { return isListening(second.options.LANRemoteAPIAddress) })
}
