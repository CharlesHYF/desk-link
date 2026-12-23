// 对端链路监视器的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-11

package tailnet

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

var (
	directAddress  = netip.MustParseAddr("100.64.0.2")
	relayedAddress = netip.MustParseAddr("100.64.0.3")
	offlineAddress = netip.MustParseAddr("100.64.0.4")
)

func newPeerBackend() *fakeBackend {
	backend := newFakeBackend()
	backend.status = &ipnstate.Status{
		BackendState: "Running",
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): {
				ID:           "nOffice1CNTRL",
				HostName:     "office-pc",
				DNSName:      "office-pc.tail1234.ts.net.",
				TailscaleIPs: []netip.Addr{netip.MustParseAddr("fd7a::2"), directAddress},
				Online:       true,
				CurAddr:      "1.2.3.4:41641",
				Relay:        "hkg",
				LastWrite:    testLastWrite,
			},
			key.NewNode().Public(): {
				ID:           "nLaptop1CNTRL",
				HostName:     "laptop",
				DNSName:      "laptop.tail1234.ts.net.",
				TailscaleIPs: []netip.Addr{relayedAddress},
				Online:       true,
				Relay:        "tok",
				LastWrite:    testLastWrite,
			},
			key.NewNode().Public(): {
				ID:           "nPhone1CNTRL",
				HostName:     "old-phone",
				DNSName:      "old-phone.tail1234.ts.net.",
				TailscaleIPs: []netip.Addr{offlineAddress},
				Online:       false,
				Relay:        "sin",
			},
		},
	}
	backend.pingResults[directAddress] = []*ipnstate.PingResult{{LatencySeconds: 0.012, Endpoint: "1.2.3.4:41641"}}
	backend.pingResults[relayedAddress] = []*ipnstate.PingResult{{LatencySeconds: 0.086, DERPRegionCode: "tok"}}

	return backend
}

func TestRefreshBuildsLinksSortedByName(t *testing.T) {
	backend := newPeerBackend()
	monitor := NewLinkMonitor(newStartedNode(t, backend), time.Second)

	links, err := monitor.Refresh(context.Background())

	require.NoError(t, err)
	require.Len(t, links, 3)

	assert.Equal(t, "nLaptop1CNTRL", links[0].DeviceID)
	assert.Equal(t, "laptop", links[0].Name)
	assert.Equal(t, "laptop.tail1234.ts.net", links[0].DNSName)
	assert.Equal(t, relayedAddress, links[0].Address)
	assert.Equal(t, LinkInfo{Kind: LinkKindRelay, RegionCode: "tok", RegionName: "东京"}, links[0].LinkInfo)
	assert.Equal(t, 86*time.Millisecond, links[0].Latency)

	assert.Equal(t, "nOffice1CNTRL", links[1].DeviceID)
	assert.Equal(t, "office-pc", links[1].Name)
	assert.Equal(t, directAddress, links[1].Address)
	assert.Equal(t, LinkInfo{Kind: LinkKindDirect, Endpoint: "1.2.3.4:41641"}, links[1].LinkInfo)
	assert.Equal(t, 12*time.Millisecond, links[1].Latency)

	assert.Equal(t, "nPhone1CNTRL", links[2].DeviceID)
	assert.Equal(t, "old-phone", links[2].Name)
	assert.Equal(t, LinkInfo{Kind: LinkKindOffline}, links[2].LinkInfo)
	assert.Equal(t, time.Duration(0), links[2].Latency)
	assert.False(t, links[2].Address.IsValid())
}

func TestRefreshDoesNotPingOfflinePeers(t *testing.T) {
	backend := newPeerBackend()
	monitor := NewLinkMonitor(newStartedNode(t, backend), time.Second)

	_, err := monitor.Refresh(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 1, backend.pingCounts[directAddress])
	assert.Equal(t, 1, backend.pingCounts[relayedAddress])
	assert.Zero(t, backend.pingCounts[offlineAddress])
}

func TestRefreshReportsMedianOfLastThreePings(t *testing.T) {
	backend := newPeerBackend()
	backend.pingResults[directAddress] = []*ipnstate.PingResult{
		{LatencySeconds: 0.100, Endpoint: "1.2.3.4:41641"},
		{LatencySeconds: 0.010, Endpoint: "1.2.3.4:41641"},
		{LatencySeconds: 0.020, Endpoint: "1.2.3.4:41641"},
		{LatencySeconds: 0.030, Endpoint: "1.2.3.4:41641"},
	}
	monitor := NewLinkMonitor(newStartedNode(t, backend), time.Second)
	wantMedians := []time.Duration{
		100 * time.Millisecond,
		55 * time.Millisecond,
		20 * time.Millisecond,
		20 * time.Millisecond,
	}

	for _, wantMedian := range wantMedians {
		links, err := monitor.Refresh(context.Background())

		require.NoError(t, err)
		assert.Equal(t, wantMedian, links[1].Latency)
	}
}

func TestRefreshFallsBackToStatusWhenPingFails(t *testing.T) {
	backend := newPeerBackend()
	backend.pingErr = errors.New("ping 超时")
	monitor := NewLinkMonitor(newStartedNode(t, backend), time.Second)

	links, err := monitor.Refresh(context.Background())

	require.NoError(t, err)
	assert.Equal(t, LinkKindRelay, links[0].Kind)
	assert.Equal(t, "东京", links[0].RegionName)
	assert.Equal(t, LinkKindDirect, links[1].Kind)
	assert.Equal(t, time.Duration(0), links[0].Latency)
	assert.Equal(t, time.Duration(0), links[1].Latency)
}

func TestRefreshKeepsPreviousLinksWhenStatusFails(t *testing.T) {
	backend := newPeerBackend()
	monitor := NewLinkMonitor(newStartedNode(t, backend), time.Second)

	_, err := monitor.Refresh(context.Background())
	require.NoError(t, err)

	backend.mu.Lock()
	backend.statusErr = errors.New("无法连接 Tailscale 服务器")
	backend.mu.Unlock()

	_, err = monitor.Refresh(context.Background())

	require.ErrorIs(t, err, backend.statusErr)
	assert.Len(t, monitor.GetLinks(), 3)
}

func TestGetLinksReturnsCopy(t *testing.T) {
	monitor := NewLinkMonitor(newStartedNode(t, newPeerBackend()), time.Second)

	assert.Empty(t, monitor.GetLinks())

	_, err := monitor.Refresh(context.Background())
	require.NoError(t, err)

	links := monitor.GetLinks()
	links[0].Name = "被改写"

	assert.Equal(t, "laptop", monitor.GetLinks()[0].Name)
}

func TestGetRunningLinksRefreshesWhenSnapshotTakenBeforeRunning(t *testing.T) {
	backend := newPeerBackend()
	runningStatus := backend.status
	backend.status = &ipnstate.Status{BackendState: "Starting"}
	monitor := NewLinkMonitor(newStartedNode(t, backend), time.Hour)

	_, err := monitor.Refresh(context.Background())
	require.NoError(t, err)
	require.Empty(t, monitor.GetLinks(), "节点运行前的快照没有对端")

	backend.mu.Lock()
	backend.status = runningStatus
	backend.mu.Unlock()

	links, err := monitor.GetRunningLinks(context.Background())

	require.NoError(t, err)
	assert.Len(t, links, 3, "节点已运行而快照取自运行前时立即刷新，不返回空列表")
}

func TestGetRunningLinksReusesSnapshotTakenWhileRunning(t *testing.T) {
	backend := newPeerBackend()
	monitor := NewLinkMonitor(newStartedNode(t, backend), time.Hour)

	_, err := monitor.Refresh(context.Background())
	require.NoError(t, err)

	backend.mu.Lock()
	backend.statusErr = errors.New("不应再次读取状态")
	backend.mu.Unlock()

	links, err := monitor.GetRunningLinks(context.Background())

	require.NoError(t, err)
	assert.Len(t, links, 3)
}

func TestNewLinkMonitorUsesDefaultInterval(t *testing.T) {
	node := newTestNode(t, newFakeBackend())

	assert.Equal(t, DefaultLinkInterval, NewLinkMonitor(node, 0).interval)
	assert.Equal(t, DefaultLinkInterval, NewLinkMonitor(node, -time.Second).interval)
	assert.Equal(t, 2*time.Second, NewLinkMonitor(node, 2*time.Second).interval)
}

func TestRunRefreshesPeriodicallyUntilCanceled(t *testing.T) {
	monitor := NewLinkMonitor(newStartedNode(t, newPeerBackend()), 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	updates := make(chan []PeerLink, 16)
	done := make(chan struct{})

	go func() {
		defer close(done)

		monitor.Run(ctx, func(links []PeerLink) {
			updates <- links
		})
	}()

	for range 2 {
		select {
		case links := <-updates:
			assert.Len(t, links, 3)
		case <-time.After(2 * time.Second):
			t.Fatal("2 秒内没有收到链路更新")
		}
	}

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后 Run 没有退出")
	}
}

func TestRunKeepsRunningAfterRefreshFailure(t *testing.T) {
	backend := newPeerBackend()
	backend.statusErr = errors.New("无法连接 Tailscale 服务器")
	monitor := NewLinkMonitor(newStartedNode(t, backend), 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	updates := make(chan []PeerLink, 16)
	done := make(chan struct{})

	go func() {
		defer close(done)

		monitor.Run(ctx, func(links []PeerLink) {
			updates <- links
		})
	}()

	time.Sleep(50 * time.Millisecond)

	backend.mu.Lock()
	backend.statusErr = nil
	backend.mu.Unlock()

	select {
	case links := <-updates:
		assert.Len(t, links, 3)
	case <-time.After(2 * time.Second):
		t.Fatal("状态恢复后没有收到链路更新")
	}

	cancel()
	<-done
}
