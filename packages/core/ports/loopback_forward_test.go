// 控制端回环转发管理器的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-05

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

func TestLoopbackCandidateBases(t *testing.T) {
	bases := LoopbackCandidateBases()

	require.Len(t, bases, CandidateCount)
	assert.Equal(t, 44989, bases[0])
	assert.Equal(t, 45089, bases[1])
	assert.Equal(t, 46889, bases[len(bases)-1])
}

func TestBuildLoopbackRoutesMapsLoopbackPortsToRemoteStandardPorts(t *testing.T) {
	loopbackSet, err := DerivePortSet(44989)
	require.NoError(t, err)
	standardSet, err := DerivePortSet(StandardBase)
	require.NoError(t, err)

	routes := BuildLoopbackRoutes(loopbackSet, testRemoteAddress, standardSet)

	assert.Equal(t, []Route{
		{Network: NetworkTCP, ListenAddress: "127.0.0.1:44984", TargetAddress: "100.64.0.2:47984"},
		{Network: NetworkTCP, ListenAddress: "127.0.0.1:44989", TargetAddress: "100.64.0.2:47989"},
		{Network: NetworkTCP, ListenAddress: "127.0.0.1:45010", TargetAddress: "100.64.0.2:48010"},
		{Network: NetworkUDP, ListenAddress: "127.0.0.1:44998", TargetAddress: "100.64.0.2:47998"},
		{Network: NetworkUDP, ListenAddress: "127.0.0.1:44999", TargetAddress: "100.64.0.2:47999"},
		{Network: NetworkUDP, ListenAddress: "127.0.0.1:45000", TargetAddress: "100.64.0.2:48000"},
	}, routes)
}

func TestNewLoopbackManagerRequiresTailnet(t *testing.T) {
	manager, err := NewLoopbackManager(LoopbackConfig{})

	require.ErrorIs(t, err, ErrInvalidForwardConfig)
	assert.Nil(t, manager)
}

func TestLoopbackManagerOpenRejectsInvalidInput(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, PortSet{}, nil)

	_, err := manager.Open("", testRemoteAddress, 0)
	require.ErrorIs(t, err, ErrInvalidForwardConfig)

	_, err = manager.Open("laptop", netip.Addr{}, 0)
	require.ErrorIs(t, err, ErrInvalidForwardConfig)
}

func TestLoopbackManagerOpenUsesFirstCandidateAndReachesRemote(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	tailnet := &fakeTailnet{}
	startRemoteEchoServers(t, standardSet)

	expectedSet := findFreeLoopbackPortSet(t, 0)
	manager := newTestLoopbackManager(t, tailnet, standardSet, nil)

	forward, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)

	assert.Equal(t, expectedSet.Base, forward.PortSet.Base)
	assert.False(t, forward.IsReused)

	for index, port := range ForwardedTCPPorts(forward.PortSet) {
		connection := dialTCPClient(t, joinLoopback(port))
		message := "tcp-" + strconv.Itoa(index)

		assert.Equal(t, message, exchangeStream(t, connection, message))
	}

	for index, port := range forward.PortSet.UDP {
		connection := dialUDPClient(t, joinLoopback(port))
		message := "udp-" + strconv.Itoa(index)

		assert.Equal(t, message, exchangeDatagram(t, connection, message))
	}

	assert.Contains(t, tailnet.dialed(), net.JoinHostPort("100.64.0.2", strconv.Itoa(standardSet.TCP[1])))
}

func TestLoopbackManagerOpenReusesPreviousBase(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, findFreePortSet(t, testFirstBase), nil)
	previousBase := findFreeLoopbackPortSet(t, 0).Base

	forward, err := manager.Open("laptop", testRemoteAddress, previousBase)
	require.NoError(t, err)

	assert.Equal(t, previousBase, forward.PortSet.Base)
	assert.True(t, forward.IsReused)
}

func TestLoopbackManagerOpenSkipsBusyPreviousBase(t *testing.T) {
	previousBase := findFreeLoopbackPortSet(t, 0).Base
	expectedSet := findFreeLoopbackPortSet(t, previousBase)
	isFree := func(portSet PortSet) bool {
		return portSet.Base != previousBase && IsForwardPortSetFree(portSet)
	}
	manager := newTestLoopbackManager(t, &fakeTailnet{}, findFreePortSet(t, testFirstBase), isFree)

	forward, err := manager.Open("laptop", testRemoteAddress, previousBase)
	require.NoError(t, err)

	assert.Equal(t, expectedSet.Base, forward.PortSet.Base)
	assert.False(t, forward.IsReused)
}

func TestLoopbackManagerOpenFallsBackWhenBindFailsAfterProbe(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	firstSet := findFreeLoopbackPortSet(t, 0)

	// 探测说空闲但实际端口已被占用，管理器应排除该组并换下一组
	occupied, err := net.Listen(NetworkTCP, joinLoopback(firstSet.TCP[1]))
	require.NoError(t, err)

	defer func() {
		_ = occupied.Close()
	}()

	expectedSet := findFreeLoopbackPortSet(t, firstSet.Base)

	manager := newTestLoopbackManager(t, &fakeTailnet{}, standardSet, func(PortSet) bool {
		return true
	})

	forward, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)

	assert.NotEqual(t, firstSet.Base, forward.PortSet.Base)
	assert.Equal(t, expectedSet.Base, forward.PortSet.Base)
}

func TestLoopbackManagerOpenFailsWhenNoFreePortSet(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, findFreePortSet(t, testFirstBase), func(PortSet) bool {
		return false
	})

	_, err := manager.Open("laptop", testRemoteAddress, 0)

	require.ErrorIs(t, err, ErrNoFreePortSet)
	assert.Empty(t, manager.List())
}

func TestLoopbackManagerGivesEachDeviceItsOwnPortSet(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, findFreePortSet(t, testFirstBase), nil)

	first, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)
	second, err := manager.Open("desktop", netip.MustParseAddr("100.64.0.3"), 0)
	require.NoError(t, err)

	assert.NotEqual(t, first.PortSet.Base, second.PortSet.Base)
	assert.Len(t, manager.List(), 2)
}

func TestLoopbackManagerOpenSameDeviceAndAddressKeepsForward(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, findFreePortSet(t, testFirstBase), nil)

	first, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)
	second, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)

	assert.Equal(t, first.PortSet.Base, second.PortSet.Base)
	assert.Len(t, manager.List(), 1)
}

func TestLoopbackManagerOpenWithNewAddressKeepsPortsAndRetargets(t *testing.T) {
	standardSet := findFreePortSet(t, testFirstBase)
	tailnet := &fakeTailnet{}
	startRemoteEchoServers(t, standardSet)
	manager := newTestLoopbackManager(t, tailnet, standardSet, nil)

	first, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)

	newAddress := netip.MustParseAddr("100.64.0.9")
	second, err := manager.Open("laptop", newAddress, 0)
	require.NoError(t, err)

	assert.Equal(t, first.PortSet.Base, second.PortSet.Base)
	assert.True(t, second.IsReused)

	connection := dialTCPClient(t, joinLoopback(second.PortSet.TCP[1]))

	assert.Equal(t, "hi", exchangeStream(t, connection, "hi"))
	assert.Contains(t, tailnet.dialed(), net.JoinHostPort("100.64.0.9", strconv.Itoa(standardSet.TCP[1])))
}

func TestLoopbackManagerCloseReleasesPorts(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, findFreePortSet(t, testFirstBase), nil)

	forward, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)
	require.False(t, IsForwardPortSetFree(forward.PortSet))

	manager.Close("missing")
	manager.Close("laptop")

	assert.True(t, IsForwardPortSetFree(forward.PortSet))
	assert.Empty(t, manager.List())
}

func TestLoopbackManagerCloseAllReleasesEveryDevice(t *testing.T) {
	manager := newTestLoopbackManager(t, &fakeTailnet{}, findFreePortSet(t, testFirstBase), nil)

	first, err := manager.Open("laptop", testRemoteAddress, 0)
	require.NoError(t, err)
	second, err := manager.Open("desktop", netip.MustParseAddr("100.64.0.3"), 0)
	require.NoError(t, err)

	manager.CloseAll()

	assert.True(t, IsForwardPortSetFree(first.PortSet))
	assert.True(t, IsForwardPortSetFree(second.PortSet))
	assert.Empty(t, manager.List())
}

// newTestLoopbackManager 创建管理器，测试结束时关闭全部转发。
func newTestLoopbackManager(t *testing.T, tailnet Transport, standardSet PortSet, isFree func(PortSet) bool) *LoopbackManager {
	t.Helper()

	manager, err := NewLoopbackManager(LoopbackConfig{
		Tailnet:     tailnet,
		StandardSet: standardSet,
		IsFree:      isFree,
	})
	require.NoError(t, err)
	t.Cleanup(manager.CloseAll)

	return manager
}

// findFreeLoopbackPortSet 按候选顺序找出运行时全部转发端口空闲的回环端口组，跳过 excludedBase。
func findFreeLoopbackPortSet(t *testing.T, excludedBase int) PortSet {
	t.Helper()

	for _, base := range LoopbackCandidateBases() {
		if base == excludedBase {
			continue
		}

		portSet, err := DerivePortSet(base)
		require.NoError(t, err)

		if IsForwardPortSetFree(portSet) {
			return portSet
		}
	}

	require.FailNow(t, "找不到空闲的回环候选端口组")

	return PortSet{}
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
