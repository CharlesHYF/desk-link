// 读取 tsnet 内置 gVisor netstack 的 UDP 累计计数，用于判断控制端 tsnet 侧是否因接收缓冲满而丢包
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package tailnet

import (
	"errors"
	"expvar"
	"fmt"

	"tailscale.com/wgengine/netstack"
)

// netstack ExpVar 中 UDP 计数的键名，取自 tailscale.com v1.102.4 wgengine/netstack/netstack.go 的 ExpVar。
const (
	netstackUDPPacketsReceivedKey     = "counter_udp_packets_received"
	netstackUDPReceiveBufferErrorsKey = "counter_udp_receive_buffer_errors"
	netstackUDPPacketsSentKey         = "counter_udp_packets_sent"
	netstackUDPPacketSendErrorsKey    = "counter_udp_packet_send_errors"
	netstackDroppedPacketsKey         = "counter_dropped_packets"
)

// ErrNetstackStatsUnavailable 表示当前后端没有 netstack 或计数无法读取。
var ErrNetstackStatsUnavailable = errors.New("tsnet netstack 计数不可用")

// NetstackUDPStats 是 netstack 自启动以来的 UDP 累计计数，ReceiveBufferErrors 是因接收缓冲满被丢弃的数据报数。
type NetstackUDPStats struct {
	PacketsReceived     int64
	ReceiveBufferErrors int64
	PacketsSent         int64
	PacketSendErrors    int64
	DroppedPackets      int64
}

// Subtract 返回 stats 相对 previous 的增量。
func (stats NetstackUDPStats) Subtract(previous NetstackUDPStats) NetstackUDPStats {
	return NetstackUDPStats{
		PacketsReceived:     stats.PacketsReceived - previous.PacketsReceived,
		ReceiveBufferErrors: stats.ReceiveBufferErrors - previous.ReceiveBufferErrors,
		PacketsSent:         stats.PacketsSent - previous.PacketsSent,
		PacketSendErrors:    stats.PacketSendErrors - previous.PacketSendErrors,
		DroppedPackets:      stats.DroppedPackets - previous.DroppedPackets,
	}
}

// netstackStatsReader 是能读取 netstack 计数的后端，tsnetBackend 满足它，测试假后端可不实现。
type netstackStatsReader interface {
	GetNetstackUDPStats() (NetstackUDPStats, error)
}

// GetNetstackUDPStats 读取 netstack 的 UDP 累计计数，节点未启动返回 ErrNotStarted，后端不支持返回 ErrNetstackStatsUnavailable。
func (node *Node) GetNetstackUDPStats() (NetstackUDPStats, error) {
	if err := node.validateStarted(); err != nil {
		return NetstackUDPStats{}, err
	}

	reader, isReader := node.backend.(netstackStatsReader)

	if !isReader {
		return NetstackUDPStats{}, ErrNetstackStatsUnavailable
	}

	return reader.GetNetstackUDPStats()
}

// GetNetstackUDPStats 经 tsnet.Server.Sys 取 netstack 并读取它的 ExpVar，Sys 不是稳定接口，取不到时返回 ErrNetstackStatsUnavailable。
func (backend *tsnetBackend) GetNetstackUDPStats() (NetstackUDPStats, error) {
	system := backend.server.Sys()

	if system == nil {
		return NetstackUDPStats{}, ErrNetstackStatsUnavailable
	}

	impl, isImpl := system.Netstack.GetOK()

	if !isImpl {
		return NetstackUDPStats{}, ErrNetstackStatsUnavailable
	}

	stack, isNetstack := impl.(*netstack.Impl)

	if !isNetstack {
		return NetstackUDPStats{}, ErrNetstackStatsUnavailable
	}

	return parseNetstackUDPStats(stack.ExpVar())
}

// expvarGetter 是按键读取子变量的 expvar 集合，netstack ExpVar 返回的 *metrics.Set 满足它。
type expvarGetter interface {
	Get(key string) expvar.Var
}

// parseNetstackUDPStats 从 netstack ExpVar 读取 UDP 计数，集合类型或任一键不符合预期时返回 ErrNetstackStatsUnavailable。
func parseNetstackUDPStats(variable expvar.Var) (NetstackUDPStats, error) {
	getter, isGetter := variable.(expvarGetter)

	if !isGetter {
		return NetstackUDPStats{}, ErrNetstackStatsUnavailable
	}

	stats := NetstackUDPStats{}
	fields := []struct {
		key    string
		target *int64
	}{
		{key: netstackUDPPacketsReceivedKey, target: &stats.PacketsReceived},
		{key: netstackUDPReceiveBufferErrorsKey, target: &stats.ReceiveBufferErrors},
		{key: netstackUDPPacketsSentKey, target: &stats.PacketsSent},
		{key: netstackUDPPacketSendErrorsKey, target: &stats.PacketSendErrors},
		{key: netstackDroppedPacketsKey, target: &stats.DroppedPackets},
	}

	for _, field := range fields {
		counter, isFunc := getter.Get(field.key).(expvar.Func)

		if !isFunc {
			return NetstackUDPStats{}, fmt.Errorf("缺少计数 %s: %w", field.key, ErrNetstackStatsUnavailable)
		}

		value, isInt := counter.Value().(int64)

		if !isInt {
			return NetstackUDPStats{}, fmt.Errorf("计数 %s 不是整数: %w", field.key, ErrNetstackStatsUnavailable)
		}

		*field.target = value
	}

	return stats, nil
}
