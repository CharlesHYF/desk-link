// netstack UDP 计数读取与增量计算的单元测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package tailnet

import (
	"expvar"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// statsBackend 是能返回固定 netstack 计数的假后端。
type statsBackend struct {
	*fakeBackend
	stats NetstackUDPStats
}

func (backend *statsBackend) GetNetstackUDPStats() (NetstackUDPStats, error) {
	return backend.stats, nil
}

// buildNetstackExpVar 按 netstack ExpVar 的键名组装计数集合，values 为 nil 的键不写入。
func buildNetstackExpVar(values map[string]any) *expvar.Map {
	collection := new(expvar.Map)

	for key, value := range values {
		counterValue := value
		collection.Set(key, expvar.Func(func() any {
			return counterValue
		}))
	}

	return collection
}

func TestParseNetstackUDPStatsReadsCounters(t *testing.T) {
	variable := buildNetstackExpVar(map[string]any{
		netstackUDPPacketsReceivedKey:     int64(1200),
		netstackUDPReceiveBufferErrorsKey: int64(37),
		netstackUDPPacketsSentKey:         int64(300),
		netstackUDPPacketSendErrorsKey:    int64(2),
		netstackDroppedPacketsKey:         int64(5),
		"gauge_tcp_current_established":   int64(4),
	})

	stats, err := parseNetstackUDPStats(variable)

	require.NoError(t, err)
	assert.Equal(t, NetstackUDPStats{
		PacketsReceived:     1200,
		ReceiveBufferErrors: 37,
		PacketsSent:         300,
		PacketSendErrors:    2,
		DroppedPackets:      5,
	}, stats)
}

func TestParseNetstackUDPStatsRejectsMissingOrInvalidCounter(t *testing.T) {
	missing := buildNetstackExpVar(map[string]any{
		netstackUDPPacketsReceivedKey: int64(1),
	})
	_, err := parseNetstackUDPStats(missing)
	require.ErrorIs(t, err, ErrNetstackStatsUnavailable)

	invalid := buildNetstackExpVar(map[string]any{
		netstackUDPPacketsReceivedKey:     "1",
		netstackUDPReceiveBufferErrorsKey: int64(0),
		netstackUDPPacketsSentKey:         int64(0),
		netstackUDPPacketSendErrorsKey:    int64(0),
		netstackDroppedPacketsKey:         int64(0),
	})
	_, err = parseNetstackUDPStats(invalid)
	require.ErrorIs(t, err, ErrNetstackStatsUnavailable)

	_, err = parseNetstackUDPStats(new(expvar.Int))
	require.ErrorIs(t, err, ErrNetstackStatsUnavailable, "不是集合")
}

func TestNetstackUDPStatsSubtract(t *testing.T) {
	end := NetstackUDPStats{PacketsReceived: 900, ReceiveBufferErrors: 40, PacketsSent: 50, PacketSendErrors: 1, DroppedPackets: 3}
	start := NetstackUDPStats{PacketsReceived: 100, ReceiveBufferErrors: 10, PacketsSent: 20, PacketSendErrors: 1, DroppedPackets: 0}

	assert.Equal(t, NetstackUDPStats{PacketsReceived: 800, ReceiveBufferErrors: 30, PacketsSent: 30, PacketSendErrors: 0, DroppedPackets: 3}, end.Subtract(start))
}

func TestNodeGetNetstackUDPStats(t *testing.T) {
	notStarted := newTestNode(t, newFakeBackend())
	_, err := notStarted.GetNetstackUDPStats()
	require.ErrorIs(t, err, ErrNotStarted)

	unsupported := newStartedNode(t, newFakeBackend())
	_, err = unsupported.GetNetstackUDPStats()
	require.ErrorIs(t, err, ErrNetstackStatsUnavailable, "后端没有 netstack 计数")

	backend := &statsBackend{fakeBackend: newFakeBackend(), stats: NetstackUDPStats{ReceiveBufferErrors: 7}}
	node, err := NewNode(Config{Hostname: "work-mac", StateDir: t.TempDir()}, backend)
	require.NoError(t, err)
	require.NoError(t, node.Start(t.Context()))
	t.Cleanup(func() {
		_ = node.Stop()
	})

	stats, err := node.GetNetstackUDPStats()
	require.NoError(t, err)
	assert.Equal(t, int64(7), stats.ReceiveBufferErrors)
}
