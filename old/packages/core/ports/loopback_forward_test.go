// 控制端回环转发管理器的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package ports

import (
	"net"
	"net/netip"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testRemoteAddress = netip.MustParseAddr("100.64.0.2")

func TestBuildLoopbackRoutesListensOnRemoteActualPortsAtIPv6Loopback(t *testing.T) {
	remoteActualSet, err := DerivePortSet(41989)
	require.NoError(t, err)
	standardSet, err := DerivePortSet(StandardBase)
	require.NoError(t, err)

	routes := BuildLoopbackRoutes(remoteActualSet, testRemoteAddress, standardSet)

	assert.Equal(t, []Route{
		{Network: NetworkTCP, ListenAddress: "[::1]:41984", TargetAddress: "100.64.0.2:47984", Purpose: PurposeHTTPS},
		{Network: NetworkTCP, ListenAddress: "[::1]:41989", TargetAddress: "100.64.0.2:47989", Purpose: PurposeHTTP},
		{Network: NetworkTCP, ListenAddress: "[::1]:42010", TargetAddress: "100.64.0.2:48010", Purpose: PurposeRTSP},
		{Network: NetworkUDP, ListenAddress: "[::1]:41998", TargetAddress: "100.64.0.2:47998", Purpose: PurposeVideo},
		{Network: NetworkUDP, ListenAddress: "[::1]:41999", TargetAddress: "100.64.0.2:47999", Purpose: PurposeControl},
		{Network: NetworkUDP, ListenAddress: "[::1]:42000", TargetAddress: "100.64.0.2:48000", Purpose: PurposeAudio},
	}, routes)
}

func TestNewLoopbackManagerRequiresTailnet(t *testing.T) {
	manager, err := NewLoopbackManager(LoopbackConfig{})

	require.ErrorIs(t, err, ErrInvalidForwardConfig)
	assert.Nil(t, manager)
}

func TestLoopbackManagerOpenRejectsInvalidInput(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, PortSet{})

	_, err := manager.Open("", testRemoteAddress, 41989)
	require.ErrorIs(t, err, ErrInvalidForwardConfig)

	_, err = manager.Open("laptop", netip.Addr{}, 41989)
	require.ErrorIs(t, err, ErrInvalidForwardConfig)

	_, err = manager.Open("laptop", testRemoteAddress, 0)
	require.ErrorIs(t, err, ErrBaseOutOfRange)
}

func TestLoopbackManagerOpenListensOnRemoteActualPortsAndReachesRemote(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	remoteActualSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	tailnet := &fakeTailnet{}
	startRemoteEchoServers(t, standardSet)
	manager := newTestLoopbackManager(t, tailnet, standardSet)

	forward, err := manager.Open("laptop", testRemoteAddress, remoteActualSet.Base)
	require.NoError(t, err)

	assert.Equal(t, remoteActualSet, forward.PortSet)
	assert.False(t, forward.IsReused)
	assert.Equal(t, "[::1]:"+strconv.Itoa(remoteActualSet.Base), forward.MoonlightAddress())

	for index, port := range ForwardedTCPPorts(forward.PortSet) {
		connection := dialTCPClient(t, joinIPv6Loopback(port))
		message := "tcp-" + strconv.Itoa(index)

		assert.Equal(t, message, exchangeStream(t, connection, message))
	}

	for index, port := range forward.PortSet.UDP {
		connection := dialUDPClient(t, joinIPv6Loopback(port))
		message := "udp-" + strconv.Itoa(index)

		assert.Equal(t, message, exchangeDatagram(t, connection, message))
	}

	assert.Contains(t, tailnet.dialed(), net.JoinHostPort("100.64.0.2", strconv.Itoa(standardSet.TCP[1])))
}

func TestLoopbackManagerOpenDoesNotConflictWithLocalIPv4Sunshine(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	sharedSet := findFreePortSet(t, standardSet.Base+100)
	localSunshine, err := net.Listen(NetworkTCP, joinLoopback(sharedSet.TCP[1]))
	require.NoError(t, err)

	defer func() {
		_ = localSunshine.Close()
	}()

	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet)

	forward, err := manager.Open("laptop", testRemoteAddress, sharedSet.Base)
	require.NoError(t, err)

	assert.Equal(t, sharedSet, forward.PortSet)
}

func TestLoopbackManagerOpenFailsWhenRemoteActualPortsInUse(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	remoteActualSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	occupied, err := net.Listen(NetworkTCP, joinIPv6Loopback(remoteActualSet.TCP[1]))
	require.NoError(t, err)

	defer func() {
		_ = occupied.Close()
	}()

	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet)

	_, err = manager.Open("laptop", testRemoteAddress, remoteActualSet.Base)

	require.ErrorIs(t, err, ErrLoopbackPortsInUse)
	assert.Empty(t, manager.List())
}

func TestLoopbackManagerRejectsSecondDeviceWithSameActualPorts(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	remoteActualSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet)

	_, err := manager.Open("laptop", testRemoteAddress, remoteActualSet.Base)
	require.NoError(t, err)
	_, err = manager.Open("desktop", netip.MustParseAddr("100.64.0.3"), remoteActualSet.Base)

	require.ErrorIs(t, err, ErrLoopbackPortsInUse)
	assert.Len(t, manager.List(), 1)
}

func TestLoopbackManagerOpenSameDeviceAddressAndPortsReusesForward(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	remoteActualSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet)

	_, err := manager.Open("laptop", testRemoteAddress, remoteActualSet.Base)
	require.NoError(t, err)
	second, err := manager.Open("laptop", testRemoteAddress, remoteActualSet.Base)
	require.NoError(t, err)

	assert.True(t, second.IsReused)
	assert.Len(t, manager.List(), 1)
}

func TestLoopbackManagerOpenWithNewActualPortsReopensForward(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	firstSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	secondSet := findFreeIPv6LoopbackPortSet(t, firstSet.Base+100)
	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet)

	_, err := manager.Open("laptop", testRemoteAddress, firstSet.Base)
	require.NoError(t, err)
	second, err := manager.Open("laptop", testRemoteAddress, secondSet.Base)
	require.NoError(t, err)

	assert.Equal(t, secondSet, second.PortSet)
	assert.False(t, second.IsReused)
	assert.True(t, isIPv6LoopbackPortSetFree(firstSet))
	assert.Len(t, manager.List(), 1)
}

func TestLoopbackManagerOpenWithNewAddressRetargets(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	remoteActualSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	tailnet := &fakeTailnet{}
	startRemoteEchoServers(t, standardSet)
	manager := newTestLoopbackManager(t, tailnet, standardSet)

	_, err := manager.Open("laptop", testRemoteAddress, remoteActualSet.Base)
	require.NoError(t, err)

	newAddress := netip.MustParseAddr("100.64.0.9")
	second, err := manager.Open("laptop", newAddress, remoteActualSet.Base)
	require.NoError(t, err)

	assert.False(t, second.IsReused)

	connection := dialTCPClient(t, joinIPv6Loopback(second.PortSet.TCP[1]))

	assert.Equal(t, "hi", exchangeStream(t, connection, "hi"))
	assert.Contains(t, tailnet.dialed(), net.JoinHostPort("100.64.0.9", strconv.Itoa(standardSet.TCP[1])))
}

func TestLoopbackManagerCloseReleasesPorts(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	remoteActualSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet)

	forward, err := manager.Open("laptop", testRemoteAddress, remoteActualSet.Base)
	require.NoError(t, err)
	require.False(t, isIPv6LoopbackPortSetFree(forward.PortSet))

	manager.Close("missing")
	manager.Close("laptop")

	assert.True(t, isIPv6LoopbackPortSetFree(forward.PortSet))
	assert.Empty(t, manager.List())
}

func TestLoopbackManagerCloseAllReleasesEveryDevice(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	firstSet := findFreeIPv6LoopbackPortSet(t, standardSet.Base+100)
	secondSet := findFreeIPv6LoopbackPortSet(t, firstSet.Base+100)
	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet)

	_, err := manager.Open("laptop", testRemoteAddress, firstSet.Base)
	require.NoError(t, err)
	_, err = manager.Open("desktop", netip.MustParseAddr("100.64.0.3"), secondSet.Base)
	require.NoError(t, err)

	manager.CloseAll()

	assert.True(t, isIPv6LoopbackPortSetFree(firstSet))
	assert.True(t, isIPv6LoopbackPortSetFree(secondSet))
	assert.Empty(t, manager.List())
}

// newTestLoopbackManager 创建管理器，测试结束时关闭全部转发。
func newTestLoopbackManager(t *testing.T, tailnet Transport, standardSet PortSet) *LoopbackManager {
	t.Helper()

	manager, err := NewLoopbackManager(LoopbackConfig{
		Tailnet:     tailnet,
		StandardSet: standardSet,
	})
	require.NoError(t, err)
	t.Cleanup(manager.CloseAll)

	return manager
}

// findFreeIPv6LoopbackPortSet 从 start 起每次加 100 找一组在 IPv6 回环地址上全部转发端口空闲的端口组。
func findFreeIPv6LoopbackPortSet(t *testing.T, start int) PortSet {
	t.Helper()

	for base := start; base <= MaxBase-100; base += 100 {
		portSet, err := DerivePortSet(base)
		require.NoError(t, err)

		if isIPv6LoopbackPortSetFree(portSet) && IsForwardPortSetFree(portSet) {
			return portSet
		}
	}

	require.FailNow(t, "找不到 IPv6 回环地址上空闲的端口组")

	return PortSet{}
}

// isIPv6LoopbackPortSetFree 尝试在 IPv6 回环地址上绑定端口组中需要转发的全部端口。
func isIPv6LoopbackPortSetFree(portSet PortSet) bool {
	for _, port := range ForwardedTCPPorts(portSet) {
		listener, err := net.Listen(NetworkTCP, joinIPv6Loopback(port))

		if err != nil {
			return false
		}

		_ = listener.Close()
	}

	for _, port := range portSet.UDP {
		packetConn, err := net.ListenPacket(NetworkUDP, joinIPv6Loopback(port))

		if err != nil {
			return false
		}

		_ = packetConn.Close()
	}

	return true
}

// joinIPv6Loopback 拼接 IPv6 回环地址与端口。
func joinIPv6Loopback(port int) string {
	return net.JoinHostPort(LoopbackForwardHost, strconv.Itoa(port))
}

// startRemoteEchoServers 在标准端口组上启动模拟远端 Sunshine 的回显服务。
func startRemoteEchoServers(t *testing.T, standardSet PortSet) {
	t.Helper()

	for _, port := range ForwardedTCPPorts(standardSet) {
		t.Cleanup(startTCPEchoServer(t, joinLoopback(port)))
	}

	for _, port := range standardSet.UDP {
		t.Cleanup(startUDPEchoServer(t, joinLoopback(port), nil))
	}
}
