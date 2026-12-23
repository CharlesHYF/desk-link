// 设备 ID 解析器的测试，覆盖多实现优先级、tailnet 逐个询问与局域网广播发现
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connection

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/discovery"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// listingPeers 在 fakePeers 之上提供 ListPeers。
type listingPeers struct {
	*fakePeers
	peers []tailnet.PeerInfo
}

func (peers *listingPeers) ListPeers(_ context.Context) ([]tailnet.PeerInfo, error) {
	return peers.peers, nil
}

// staticResolver 返回预设结果。
type staticResolver struct {
	device ResolvedDevice
	err    error
}

func (resolver *staticResolver) ResolveDevice(_ context.Context, _ string) (ResolvedDevice, error) {
	return resolver.device, resolver.err
}

// discoverySource 是局域网发现应答器的固定状态。
type discoverySource struct{}

func (discoverySource) GetDeviceCode() string {
	return testHostDeviceCode
}

func (discoverySource) GetAnswerState(_ context.Context) (discovery.AnswerState, bool) {
	return discovery.AnswerState{IsRemoteControlAllowed: true, IsReachable: true}, true
}

func TestMultiResolverPrefersEarlierImplementation(t *testing.T) {
	tailnetResult := ResolvedDevice{Address: netip.MustParseAddr("100.64.0.9"), IsRemoteControlAllowed: true, IsReachable: true}
	lanResult := ResolvedDevice{Address: testLanPeer, IsRemoteControlAllowed: true, IsReachable: true}
	resolver := &multiDeviceResolver{resolvers: []DeviceResolver{
		&staticResolver{device: tailnetResult},
		&staticResolver{device: lanResult},
	}}

	resolved, err := resolver.ResolveDevice(context.Background(), testHostDeviceCode)
	require.NoError(t, err)
	require.Equal(t, tailnetResult, resolved)

	resolver.resolvers[0] = &staticResolver{err: ErrDeviceUnresolved}
	resolved, err = resolver.ResolveDevice(context.Background(), testHostDeviceCode)
	require.NoError(t, err)
	require.Equal(t, lanResult, resolved)

	resolver.resolvers[1] = &staticResolver{err: ErrDeviceUnresolved}
	_, err = resolver.ResolveDevice(context.Background(), testHostDeviceCode)
	require.ErrorIs(t, err, ErrDeviceUnresolved)
}

func TestTailnetResolverAsksOnlinePeersForDeviceCode(t *testing.T) {
	matching := &fakeRemote{recorder: &eventRecorder{}}
	other := &fakeRemote{recorder: &eventRecorder{}, hostDeviceCode: "100000000"}
	servers := map[netip.Addr]*httptest.Server{}

	for address, remote := range map[netip.Addr]*fakeRemote{
		netip.MustParseAddr("100.64.0.7"): other,
		netip.MustParseAddr("100.64.0.8"): matching,
	} {
		mux := http.NewServeMux()
		mux.Handle(desklinkv1connect.NewSessionServiceHandler(remote))
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)

		servers[address] = server
	}

	peers := &listingPeers{fakePeers: newFakePeers(), peers: []tailnet.PeerInfo{
		{DeviceID: "a", Address: netip.MustParseAddr("100.64.0.7"), IsOnline: true},
		{DeviceID: "b", Address: netip.MustParseAddr("100.64.0.8"), IsOnline: true},
		{DeviceID: "c", Address: netip.MustParseAddr("100.64.0.9"), IsOnline: false},
	}}
	resolver := &tailnetDeviceResolver{
		peers: peers,
		newSessionClient: func(peer netip.Addr, _ string) desklinkv1connect.SessionServiceClient {
			server := servers[peer]

			require.NotNil(t, server, "离线对端不应被询问")

			return desklinkv1connect.NewSessionServiceClient(server.Client(), server.URL)
		},
	}

	resolved, err := resolver.ResolveDevice(context.Background(), testHostDeviceCode)

	require.NoError(t, err)
	require.Equal(t, netip.MustParseAddr("100.64.0.8"), resolved.Address)
	require.True(t, resolved.IsRemoteControlAllowed)

	_, err = resolver.ResolveDevice(context.Background(), "999999999")
	require.ErrorIs(t, err, ErrDeviceUnresolved)
}

func TestTailnetResolverSkipsWhenNotLoggedInOrListingUnsupported(t *testing.T) {
	notLoggedIn := &listingPeers{fakePeers: newFakePeers()}
	notLoggedIn.status = tailnet.NodeStatus{}

	_, err := (&tailnetDeviceResolver{peers: notLoggedIn}).ResolveDevice(context.Background(), testHostDeviceCode)
	require.ErrorIs(t, err, ErrDeviceUnresolved)

	_, err = (&tailnetDeviceResolver{peers: newFakePeers()}).ResolveDevice(context.Background(), testHostDeviceCode)
	require.ErrorIs(t, err, ErrDeviceUnresolved)
}

func TestLANResolverFindsResponderOnLoopback(t *testing.T) {
	responder := discovery.NewResponder(slog.New(slog.DiscardHandler), discoverySource{}, 2)
	conn, err := responder.Listen("127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		responder.Serve(ctx, conn)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	target := netip.MustParseAddrPort(conn.LocalAddr().String())
	resolver := &lanDeviceResolver{listTargets: func() []netip.AddrPort {
		return []netip.AddrPort{target}
	}}

	resolved, err := resolver.ResolveDevice(context.Background(), testHostDeviceCode)

	require.NoError(t, err)
	require.Equal(t, netip.MustParseAddr("127.0.0.1"), resolved.Address)
	require.True(t, resolved.IsReachable)

	_, err = resolver.ResolveDevice(context.Background(), "999999999")
	require.ErrorIs(t, err, ErrDeviceUnresolved)
}
