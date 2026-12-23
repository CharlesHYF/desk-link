// 局域网设备 ID 发现的应答条件、随机数核对与报文格式测试，只使用回环地址
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package discovery

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testWait 是测试中收集应答的时间。
const testWait = 300 * time.Millisecond

// fakeSource 返回固定的设备 ID 与应答状态。
type fakeSource struct {
	deviceCode string
	state      AnswerState
	isAllowed  bool
}

func (source *fakeSource) GetDeviceCode() string {
	return source.deviceCode
}

func (source *fakeSource) GetAnswerState(_ context.Context) (AnswerState, bool) {
	return source.state, source.isAllowed
}

// startResponder 在回环随机端口启动应答器并返回其地址。
func startResponder(t *testing.T, source AnswerSource) netip.AddrPort {
	t.Helper()

	responder := NewResponder(slog.New(slog.DiscardHandler), source, 2)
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

	return netip.MustParseAddrPort(conn.LocalAddr().String())
}

func TestQueryFindsMatchingDevice(t *testing.T) {
	address := startResponder(t, &fakeSource{
		deviceCode: "541995352",
		state:      AnswerState{IsRemoteControlAllowed: true, IsReachable: true},
		isAllowed:  true,
	})

	answer, err := Query(context.Background(), "541995352", []netip.AddrPort{address}, testWait)

	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("127.0.0.1"), answer.Address)
	assert.True(t, answer.IsReachable)
	assert.True(t, answer.IsRemoteControlAllowed)
	assert.Equal(t, 2, answer.AuthProtocolVersion)
}

func TestQueryReportsDisabledRemoteControl(t *testing.T) {
	address := startResponder(t, &fakeSource{
		deviceCode: "541995352",
		state:      AnswerState{IsRemoteControlAllowed: false},
		isAllowed:  true,
	})

	answer, err := Query(context.Background(), "541995352", []netip.AddrPort{address}, testWait)

	require.NoError(t, err)
	assert.False(t, answer.IsRemoteControlAllowed)
}

func TestQueryIgnoresOtherDeviceAndSilentHost(t *testing.T) {
	other := startResponder(t, &fakeSource{deviceCode: "100000000", isAllowed: true})
	silent := startResponder(t, &fakeSource{deviceCode: "541995352", isAllowed: false})

	_, err := Query(context.Background(), "541995352", []netip.AddrPort{other, silent}, testWait)

	require.ErrorIs(t, err, ErrNoAnswer)
}

func TestResponderIgnoresMalformedAndOversizedQueries(t *testing.T) {
	responder := NewResponder(slog.New(slog.DiscardHandler), &fakeSource{deviceCode: "541995352", isAllowed: true}, 2)
	valid, err := json.Marshal(queryMessage{Type: messageTypeQuery, Version: protocolVersion, DeviceCode: "541995352", Nonce: "0011223344556677"})
	require.NoError(t, err)

	_, isMatched := responder.buildReply(context.Background(), valid)
	assert.True(t, isMatched)

	invalidQueries := []queryMessage{
		{Type: "other", Version: protocolVersion, DeviceCode: "541995352", Nonce: "0011223344556677"},
		{Type: messageTypeQuery, Version: 9, DeviceCode: "541995352", Nonce: "0011223344556677"},
		{Type: messageTypeQuery, Version: protocolVersion, DeviceCode: "541995352", Nonce: "short"},
		{Type: messageTypeQuery, Version: protocolVersion, DeviceCode: "", Nonce: "0011223344556677"},
	}

	for _, query := range invalidQueries {
		content, err := json.Marshal(query)
		require.NoError(t, err)

		_, isMatched = responder.buildReply(context.Background(), content)
		assert.False(t, isMatched, "%+v", query)
	}

	_, isMatched = responder.buildReply(context.Background(), []byte("{broken"))
	assert.False(t, isMatched)

	oversized := make([]byte, maxMessageSize+1)
	_, isMatched = responder.buildReply(context.Background(), oversized)
	assert.False(t, isMatched)
}

func TestQueryRejectsAnswerWithWrongNonce(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)

	defer func() {
		_ = conn.Close()
	}()

	go func() {
		buffer := make([]byte, maxMessageSize)
		_, remote, readErr := conn.ReadFromUDP(buffer)

		if readErr != nil {
			return
		}

		forged, _ := json.Marshal(answerMessage{Type: messageTypeAnswer, Version: protocolVersion, DeviceCode: "541995352", Nonce: "ffffffffffffffff", IsReachable: true, IsRemoteControlAllowed: true})
		_, _ = conn.WriteToUDP(forged, remote)
	}()

	target := netip.MustParseAddrPort(conn.LocalAddr().String())
	_, err = Query(context.Background(), "541995352", []netip.AddrPort{target}, testWait)

	require.ErrorIs(t, err, ErrNoAnswer, "随机数不一致的应答不得被接受")
}

func TestDirectedBroadcastSkipsTailnetAndComputesBroadcast(t *testing.T) {
	broadcast, isBroadcast := getDirectedBroadcast(&net.IPNet{IP: net.IPv4(192, 168, 1, 20), Mask: net.CIDRMask(24, 32)})
	assert.True(t, isBroadcast)
	assert.Equal(t, netip.MustParseAddr("192.168.1.255"), broadcast)

	_, isBroadcast = getDirectedBroadcast(&net.IPNet{IP: net.IPv4(100, 64, 0, 5), Mask: net.CIDRMask(10, 32)})
	assert.False(t, isBroadcast)

	_, isBroadcast = getDirectedBroadcast(&net.IPNet{IP: net.ParseIP("fd00::1"), Mask: net.CIDRMask(64, 128)})
	assert.False(t, isBroadcast)

	targets := ListBroadcastTargets(47980)
	require.NotEmpty(t, targets)
	assert.Equal(t, netip.MustParseAddrPort("255.255.255.255:47980"), targets[0])
}
