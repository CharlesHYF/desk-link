// 检查本机程序的登记、令牌核对和数据转发
// 创建日期：2026-12-23
// 修改日期：2026-12-23

package main

import (
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const answerTimeout = 2 * time.Second

// silenceTimeout 是确认没有应答时等待的时间。
const silenceTimeout = 150 * time.Millisecond

// sentDatagram 是交给虚拟网卡的一个数据报。
type sentDatagram struct {
	source  netip.AddrPort
	target  netip.AddrPort
	payload string
}

// openTestLoopback 打开转发并记录要发往 Tailscale 网络的数据报。
func openTestLoopback(t *testing.T) (*loopback, <-chan sentDatagram) {
	t.Helper()

	relay, err := openLoopback()
	require.NoError(t, err)

	sent := make(chan sentDatagram, 8)
	relay.send = func(source netip.AddrPort, target netip.AddrPort, payload []byte) {
		sent <- sentDatagram{
			source:  source,
			target:  target,
			payload: string(payload),
		}
	}
	relay.updateNetwork(localNetwork{
		selfAddress:   netip.MustParseAddr("100.64.0.1"),
		peerAddresses: []netip.Addr{netip.MustParseAddr("100.64.0.2"), netip.MustParseAddr("100.64.0.9")},
	})

	go func() {
		_ = relay.serve()
	}()

	t.Cleanup(relay.close)

	return relay, sent
}

// dialLoopback 打开一个本机程序使用的 UDP 端口。
func dialLoopback(t *testing.T, relay *loopback) *net.UDPConn {
	t.Helper()

	conn, err := net.DialUDP("udp4", nil, relay.conn.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
	})

	return conn
}

// sendFrame 发送带对方地址的数据报。
func sendFrame(t *testing.T, conn *net.UDPConn, target string, payload []byte) {
	t.Helper()

	address := netip.MustParseAddrPort(target)
	frame := binary.BigEndian.AppendUint16(address.Addr().AsSlice(), address.Port())
	_, err := conn.Write(append(frame, payload...))
	require.NoError(t, err)
}

// readFrame 读取一个应答，超时返回 nil。
func readFrame(t *testing.T, conn *net.UDPConn, timeout time.Duration) []byte {
	t.Helper()

	buffer := make([]byte, 2048)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(timeout)))
	size, err := conn.Read(buffer)

	if err != nil {
		return nil
	}

	return buffer[:size]
}

func TestRegisteredClientSendsAndReceives(t *testing.T) {
	relay, sent := openTestLoopback(t)
	id := token{1, 2, 3}
	require.NoError(t, relay.allowClient(id, 47820))
	conn := dialLoopback(t, relay)

	sendFrame(t, conn, "0.0.0.0:0", id[:])
	answer := readFrame(t, conn, answerTimeout)
	expected := []byte{0, 0, 0, 0, 0, 0, 100, 64, 0, 1, 0xba, 0xcc, 100, 64, 0, 2, 100, 64, 0, 9}
	require.Equal(t, expected, answer)

	sendFrame(t, conn, "100.64.0.2:50000", []byte("hello"))
	require.Equal(t, sentDatagram{
		source:  testSource,
		target:  testTarget,
		payload: "hello",
	}, <-sent)

	relay.receiveFromTailnet(testTarget, 47820, []byte("world"))
	require.Equal(t, append([]byte{100, 64, 0, 2, 0xc3, 0x50}, "world"...), readFrame(t, conn, answerTimeout))
}

func TestUnknownTokenGetsNothing(t *testing.T) {
	relay, sent := openTestLoopback(t)
	require.NoError(t, relay.allowClient(token{1}, 47820))
	conn := dialLoopback(t, relay)

	sendFrame(t, conn, "0.0.0.0:0", make([]byte, tokenSize))
	sendFrame(t, conn, "100.64.0.2:50000", []byte("hello"))
	relay.receiveFromTailnet(testTarget, 47820, []byte("world"))

	require.Nil(t, readFrame(t, conn, silenceTimeout))
	require.Empty(t, sent)
}

func TestRevokedClientIsForgotten(t *testing.T) {
	relay, sent := openTestLoopback(t)
	id := token{7}
	require.NoError(t, relay.allowClient(id, 47820))
	conn := dialLoopback(t, relay)
	sendFrame(t, conn, "0.0.0.0:0", id[:])
	require.NotNil(t, readFrame(t, conn, answerTimeout))

	relay.revokeClient(id)
	sendFrame(t, conn, "100.64.0.2:50000", []byte("hello"))
	relay.receiveFromTailnet(testTarget, 47820, []byte("world"))

	require.Nil(t, readFrame(t, conn, silenceTimeout))
	require.Empty(t, sent)
}

func TestClientMovesToNewLocalPort(t *testing.T) {
	relay, sent := openTestLoopback(t)
	id := token{9}
	require.NoError(t, relay.allowClient(id, 47820))
	first := dialLoopback(t, relay)
	sendFrame(t, first, "0.0.0.0:0", id[:])
	require.NotNil(t, readFrame(t, first, answerTimeout))
	second := dialLoopback(t, relay)
	sendFrame(t, second, "0.0.0.0:0", id[:])
	require.NotNil(t, readFrame(t, second, answerTimeout))

	sendFrame(t, first, "100.64.0.2:50000", []byte("old"))
	relay.receiveFromTailnet(testTarget, 47820, []byte("world"))

	require.NotNil(t, readFrame(t, second, answerTimeout))
	require.Nil(t, readFrame(t, first, silenceTimeout))
	require.Empty(t, sent)
}

func TestSilentClientStopsReceiving(t *testing.T) {
	relay, _ := openTestLoopback(t)
	id := token{5}
	require.NoError(t, relay.allowClient(id, 47820))
	conn := dialLoopback(t, relay)
	sendFrame(t, conn, "0.0.0.0:0", id[:])
	require.NotNil(t, readFrame(t, conn, answerTimeout))

	relay.mutex.Lock()
	relay.clients[id].lastSeen = time.Now().Add(-clientIdleTimeout)
	relay.mutex.Unlock()
	relay.receiveFromTailnet(testTarget, 47820, []byte("world"))

	require.Nil(t, readFrame(t, conn, silenceTimeout))
}

func TestPortsAreNotShared(t *testing.T) {
	relay, _ := openTestLoopback(t)
	require.NoError(t, relay.allowClient(token{1}, 47820))
	require.ErrorIs(t, relay.allowClient(token{2}, 47820), errPortInUse)
	require.NoError(t, relay.allowClient(token{1}, 47820))
	require.NoError(t, relay.allowClient(token{3}, 0))
	require.GreaterOrEqual(t, relay.clients[token{3}].port, uint16(firstDynamicPort))
}

func TestAnswerWithoutLoginHasNoAddresses(t *testing.T) {
	require.Equal(t, make([]byte, addressSize), buildAnswer(localNetwork{}, 47820))
}

func TestAnswerFitsOnePacket(t *testing.T) {
	network := localNetwork{selfAddress: netip.MustParseAddr("100.64.0.1")}

	for range maxListedPeers + 10 {
		network.peerAddresses = append(network.peerAddresses, netip.MustParseAddr("100.64.0.2"))
	}

	require.Len(t, buildAnswer(network, 1), addressSize*2+maxListedPeers*4)
}

func TestUnusedSessionTokensAreRemoved(t *testing.T) {
	relay, _ := openTestLoopback(t)
	node, closedSession, openSession := token{1}, token{2}, token{3}
	require.NoError(t, relay.allowClient(node, 47820))
	require.NoError(t, relay.allowClient(closedSession, 0))
	require.NoError(t, relay.allowClient(openSession, 0))

	unusedSince := time.Now().Add(-2 * sessionTokenLifetime)
	relay.mutex.Lock()
	relay.clients[node].lastSeen = unusedSince
	relay.clients[closedSession].lastSeen = unusedSince
	relay.mutex.Unlock()

	require.NoError(t, relay.allowClient(token{4}, 0))

	relay.mutex.RLock()
	defer relay.mutex.RUnlock()

	require.Contains(t, relay.clients, node)
	require.Contains(t, relay.clients, openSession)
	require.NotContains(t, relay.clients, closedSession)
	require.Len(t, relay.byPort, 3)
}
