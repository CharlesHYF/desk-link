// 被控端转发的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package ports

import (
	"net/netip"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForwardedTCPPortsSkipsAdminPort(t *testing.T) {
	portSet, err := DerivePortSet(StandardBase)
	require.NoError(t, err)

	assert.Equal(t, [3]int{47984, 47989, 48010}, ForwardedTCPPorts(portSet))
}

func TestBuildHostRoutesMapsStandardPortsToActualPorts(t *testing.T) {
	standardSet, err := DerivePortSet(StandardBase)
	require.NoError(t, err)
	actualSet, err := DerivePortSet(FirstCandidateBase + 200)
	require.NoError(t, err)

	routes := BuildHostRoutes(netip.MustParseAddr("100.64.0.1"), standardSet, actualSet)

	assert.Equal(t, []Route{
		{Network: NetworkTCP, ListenAddress: "100.64.0.1:47984", TargetAddress: "127.0.0.1:42184", Purpose: PurposeHTTPS},
		{Network: NetworkTCP, ListenAddress: "100.64.0.1:47989", TargetAddress: "127.0.0.1:42189", Purpose: PurposeHTTP},
		{Network: NetworkTCP, ListenAddress: "100.64.0.1:48010", TargetAddress: "127.0.0.1:42210", Purpose: PurposeRTSP},
		{Network: NetworkUDP, ListenAddress: "100.64.0.1:47998", TargetAddress: "127.0.0.1:42198", Purpose: PurposeVideo},
		{Network: NetworkUDP, ListenAddress: "100.64.0.1:47999", TargetAddress: "127.0.0.1:42199", Purpose: PurposeControl},
		{Network: NetworkUDP, ListenAddress: "100.64.0.1:48000", TargetAddress: "127.0.0.1:42200", Purpose: PurposeAudio},
	}, routes)
}

func TestStartHostForwardingValidatesConfig(t *testing.T) {
	actualSet, err := DerivePortSet(FirstCandidateBase)
	require.NoError(t, err)

	cases := []struct {
		name   string
		config HostForwardConfig
	}{
		{
			name: "缺少 tailnet",
			config: HostForwardConfig{
				TailnetAddress: netip.MustParseAddr("100.64.0.1"),
				ActualSet:      actualSet,
			},
		},
		{
			name: "缺少 tailnet 地址",
			config: HostForwardConfig{
				Tailnet:   &fakeTailnet{},
				ActualSet: actualSet,
			},
		},
		{
			name: "缺少实际端口组",
			config: HostForwardConfig{
				Tailnet:        &fakeTailnet{},
				TailnetAddress: netip.MustParseAddr("100.64.0.1"),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forwarder, err := StartHostForwarding(tc.config)

			require.ErrorIs(t, err, ErrInvalidForwardConfig)
			assert.Nil(t, forwarder)
		})
	}
}

func TestStartHostForwardingDeliversTrafficOnStandardPorts(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	actualSet := findFreePortSet(t, standardSet.Base+100)
	tailnet := &fakeTailnet{}
	tailnetAddress := netip.MustParseAddr("100.64.0.1")

	// 假 Sunshine 在本机实际端口上监听，管理网页端口也监听用来确认不被转发
	for _, port := range ForwardedTCPPorts(actualSet) {
		defer startTCPEchoServer(t, joinLoopback(port))()
	}

	defer startTCPEchoServer(t, joinLoopback(actualSet.TCP[2]))()

	for _, port := range actualSet.UDP {
		defer startUDPEchoServer(t, joinLoopback(port), nil)()
	}

	forwarder, err := StartHostForwarding(HostForwardConfig{
		Tailnet:        tailnet,
		TailnetAddress: tailnetAddress,
		ActualSet:      actualSet,
		StandardSet:    standardSet,
	})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	for _, port := range ForwardedTCPPorts(standardSet) {
		connection := dialTCPClient(t, joinLoopback(port))

		assert.Equal(t, "tcp-"+strconv.Itoa(port), exchangeStream(t, connection, "tcp-"+strconv.Itoa(port)))
	}

	for _, port := range standardSet.UDP {
		connection := dialUDPClient(t, joinLoopback(port))

		assert.Equal(t, "udp-"+strconv.Itoa(port), exchangeDatagram(t, connection, "udp-"+strconv.Itoa(port)))
	}

	listened := tailnet.listened()

	assert.Len(t, listened, 6)
	assert.NotContains(t, listened, "100.64.0.1:"+strconv.Itoa(standardSet.TCP[2]))
	assert.True(t, isLoopbackTCPPortFree(standardSet.TCP[2]), "管理网页端口不应被转发")
}

func TestStartHostForwardingStopsListeningAfterClose(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	actualSet := findFreePortSet(t, standardSet.Base+100)

	forwarder, err := StartHostForwarding(HostForwardConfig{
		Tailnet:        &fakeTailnet{},
		TailnetAddress: netip.MustParseAddr("100.64.0.1"),
		ActualSet:      actualSet,
		StandardSet:    standardSet,
	})
	require.NoError(t, err)
	require.False(t, IsForwardPortSetFree(standardSet))

	require.NoError(t, forwarder.Close())
	assert.True(t, IsForwardPortSetFree(standardSet))
}

func TestBuildLANRoutesListensOnAllInterfaces(t *testing.T) {
	standardSet, err := DerivePortSet(StandardBase)
	require.NoError(t, err)
	actualSet, err := DerivePortSet(FirstCandidateBase + 200)
	require.NoError(t, err)

	routes := BuildLANRoutes(standardSet, actualSet)

	assert.Equal(t, []Route{
		{Network: NetworkTCP, ListenAddress: ":47984", TargetAddress: "127.0.0.1:42184", Purpose: PurposeHTTPS},
		{Network: NetworkTCP, ListenAddress: ":47989", TargetAddress: "127.0.0.1:42189", Purpose: PurposeHTTP},
		{Network: NetworkTCP, ListenAddress: ":48010", TargetAddress: "127.0.0.1:42210", Purpose: PurposeRTSP},
		{Network: NetworkUDP, ListenAddress: ":47998", TargetAddress: "127.0.0.1:42198", Purpose: PurposeVideo},
		{Network: NetworkUDP, ListenAddress: ":47999", TargetAddress: "127.0.0.1:42199", Purpose: PurposeControl},
		{Network: NetworkUDP, ListenAddress: ":48000", TargetAddress: "127.0.0.1:42200", Purpose: PurposeAudio},
	}, routes)
}

func TestStartLANForwardingRejectsEmptyActualSet(t *testing.T) {
	forwarder, err := StartLANForwarding(PortSet{}, ForwardOptions{})

	require.ErrorIs(t, err, ErrInvalidForwardConfig)
	assert.Nil(t, forwarder)
}
