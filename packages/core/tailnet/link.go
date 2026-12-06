// 依据对端状态与 ping 结果判定链路类型、中继区域与延迟
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package tailnet

import (
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"tailscale.com/ipn/ipnstate"
)

// LatencySampleCount 是计算延迟中位数使用的最近 ping 次数。
const LatencySampleCount = 3

// LinkKind 是本机到对端的链路类型。
type LinkKind string

// 链路类型取值。
const (
	LinkKindUnknown   LinkKind = "unknown"
	LinkKindOffline   LinkKind = "offline"
	LinkKindDirect    LinkKind = "direct"
	LinkKindRelay     LinkKind = "relay"
	LinkKindPeerRelay LinkKind = "peer-relay"
)

// regionNames 是 Tailscale 中继区域代码对应的中文名，只用于界面显示，没有收录的区域显示大写代码。
var regionNames = map[string]string{
	"hkg": "香港",
	"tok": "东京",
	"sin": "新加坡",
	"sfo": "旧金山",
	"sea": "西雅图",
	"lax": "洛杉矶",
	"nyc": "纽约",
	"fra": "法兰克福",
	"lhr": "伦敦",
	"syd": "悉尼",
}

// LinkInfo 是链路类型判定结果。
type LinkInfo struct {
	Kind LinkKind
	// RegionCode 与 RegionName 只在 LinkKindRelay 时有值。
	RegionCode string
	RegionName string
	// Endpoint 只在 LinkKindDirect 时有值，形如 1.2.3.4:41641。
	Endpoint string
}

// PeerLink 是一个对端的链路快照，延迟为 0 表示还没有成功的 ping。
type PeerLink struct {
	// DeviceID 是对端的 Tailscale StableNodeID。
	DeviceID string
	Name     string
	DNSName  string
	Address  netip.Addr
	LinkInfo
	Latency time.Duration
}

// GetRegionName 返回中继区域的显示名，没有收录时返回大写区域代码。
func GetRegionName(regionCode string) string {
	name, isFound := regionNames[strings.ToLower(regionCode)]

	if isFound {
		return name
	}

	return strings.ToUpper(regionCode)
}

// ClassifyLink 判定链路类型，pingResult 为 nil 或带错误时只按对端状态判定。
// 状态里 Relay 是对端的归属中继区域，不代表正在使用，所以必须有发包记录且没有直连地址才算中继。
func ClassifyLink(peer ipnstate.PeerStatus, pingResult *ipnstate.PingResult) LinkInfo {
	if !peer.Online {
		return LinkInfo{Kind: LinkKindOffline}
	}

	if pingResult != nil && pingResult.Err == "" {
		switch {
		case pingResult.Endpoint != "":
			return LinkInfo{Kind: LinkKindDirect, Endpoint: pingResult.Endpoint}
		case pingResult.PeerRelay != "":
			return LinkInfo{Kind: LinkKindPeerRelay}
		case pingResult.DERPRegionCode != "":
			return buildRelayInfo(pingResult.DERPRegionCode)
		}
	}

	switch {
	case peer.CurAddr != "":
		return LinkInfo{Kind: LinkKindDirect, Endpoint: peer.CurAddr}
	case peer.PeerRelay != "":
		return LinkInfo{Kind: LinkKindPeerRelay}
	case peer.LastWrite.IsZero() || peer.Relay == "":
		return LinkInfo{Kind: LinkKindUnknown}
	default:
		return buildRelayInfo(peer.Relay)
	}
}

// buildRelayInfo 按区域代码组装中继链路信息。
func buildRelayInfo(regionCode string) LinkInfo {
	return LinkInfo{
		Kind:       LinkKindRelay,
		RegionCode: regionCode,
		RegionName: GetRegionName(regionCode),
	}
}

// LatencyTracker 按对端地址保存最近几次 ping 延迟并计算中位数，可并发使用。
type LatencyTracker struct {
	mu      sync.Mutex
	samples map[netip.Addr][]time.Duration
}

// NewLatencyTracker 创建空的延迟记录。
func NewLatencyTracker() *LatencyTracker {
	return &LatencyTracker{samples: make(map[netip.Addr][]time.Duration)}
}

// Record 记录一次成功的 ping 延迟，只保留最近 LatencySampleCount 次。
func (tracker *LatencyTracker) Record(address netip.Addr, latency time.Duration) {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	recent := append(tracker.samples[address], latency)

	if len(recent) > LatencySampleCount {
		recent = recent[len(recent)-LatencySampleCount:]
	}

	tracker.samples[address] = recent
}

// GetMedian 返回最近延迟的中位数，没有记录时返回 0，两次记录时取平均。
func (tracker *LatencyTracker) GetMedian(address netip.Addr) time.Duration {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	recent := slices.Clone(tracker.samples[address])

	if len(recent) == 0 {
		return 0
	}

	slices.Sort(recent)

	middle := len(recent) / 2

	if len(recent)%2 == 1 {
		return recent[middle]
	}

	return (recent[middle-1] + recent[middle]) / 2
}

// Retain 只保留 addresses 中对端的记录，清理已经从 tailnet 消失的对端。
func (tracker *LatencyTracker) Retain(addresses []netip.Addr) {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	for address := range tracker.samples {
		if !slices.Contains(addresses, address) {
			delete(tracker.samples, address)
		}
	}
}
