// 被控端转发随被控开关与登录状态启停、会话结束后取消配对的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package daemon

import (
	"context"
	"errors"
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

func TestSessionEndUnpairsSessionClientOnly(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-control"},
		{Name: "Other PC", UUID: "uuid-other"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().EndSession(context.Background(), withSessionToken(&desklinkv1.EndSessionRequest{SessionId: response.GetSessionId()}, response.GetSessionToken()))

	require.NoError(t, err)
	assert.Equal(t, []string{"uuid-control"}, fixture.instance.api.getUnpairedUUIDs(), "会话结束后只取消该控制端的配对")
}

func TestSessionEndKeepsRunningWhenListingPairedClientsFails(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.listClientsError = errors.New("Sunshine 拒绝")
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().EndSession(context.Background(), withSessionToken(&desklinkv1.EndSessionRequest{SessionId: response.GetSessionId()}, response.GetSessionToken()))

	require.NoError(t, err)
	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs())
	assert.True(t, containsText(fixture.output, "无法取消配对"))
}

func TestSunshineStartClearsStalePairings(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "启动后清理遗留配对", func() bool { return fixture.instance.api.getUnpairAllCount() == 1 })
}
