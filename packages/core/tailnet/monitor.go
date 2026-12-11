// 周期读取对端状态并 ping，维护各对端的链路类型与延迟中位数
// 创建日期：2026-12-04
// 修改日期：2026-12-11

package tailnet

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"tailscale.com/ipn/ipnstate"
)

// DefaultLinkInterval 是读取对端状态并 ping 的默认间隔。
const DefaultLinkInterval = 5 * time.Second

// pingTimeout 是单次 ping 的超时时间，小于 DefaultLinkInterval 避免上一轮没结束下一轮已开始。
const pingTimeout = 3 * time.Second

// LinkMonitor 周期刷新对端链路快照。
type LinkMonitor struct {
	node     *Node
	tracker  *LatencyTracker
	interval time.Duration

	mu     sync.RWMutex
	latest []PeerLink
	// isLatestRunning 表示最近一次快照读取时节点已处于运行状态，运行前的快照没有对端
	isLatestRunning bool
}

// NewLinkMonitor 创建监视器，interval 不大于 0 时使用 DefaultLinkInterval。
func NewLinkMonitor(node *Node, interval time.Duration) *LinkMonitor {
	if interval <= 0 {
		interval = DefaultLinkInterval
	}

	return &LinkMonitor{
		node:     node,
		tracker:  NewLatencyTracker(),
		interval: interval,
	}
}

// GetLinks 返回最近一次刷新的对端链路快照副本，没有刷新过时返回空列表。
func (monitor *LinkMonitor) GetLinks() []PeerLink {
	monitor.mu.RLock()
	defer monitor.mu.RUnlock()

	return slices.Clone(monitor.latest)
}

// GetRunningLinks 返回节点运行后读取的链路快照，最近一次快照取自运行前时立即刷新一次。
func (monitor *LinkMonitor) GetRunningLinks(ctx context.Context) ([]PeerLink, error) {
	monitor.mu.RLock()
	isLatestRunning := monitor.isLatestRunning
	monitor.mu.RUnlock()

	if isLatestRunning {
		return monitor.GetLinks(), nil
	}

	return monitor.Refresh(ctx)
}

// Refresh 读取对端状态，对在线对端并发 ping，更新并返回链路快照。
func (monitor *LinkMonitor) Refresh(ctx context.Context) ([]PeerLink, error) {
	if err := monitor.node.validateStarted(); err != nil {
		return nil, err
	}

	status, err := monitor.node.backend.GetStatus(ctx, true)

	if err != nil {
		return nil, fmt.Errorf("读取对端状态失败: %w", err)
	}

	peers := make([]*ipnstate.PeerStatus, 0, len(status.Peer))

	for _, peer := range status.Peer {
		peers = append(peers, peer)
	}

	slices.SortFunc(peers, comparePeerName)

	links := make([]PeerLink, len(peers))
	pingResults := make([]*ipnstate.PingResult, len(peers))

	var group sync.WaitGroup

	for index, peer := range peers {
		if !peer.Online {
			continue
		}

		address, isFound := pickPeerAddress(peer)

		if !isFound {
			continue
		}

		links[index].Address = address
		group.Add(1)

		go func() {
			defer group.Done()

			pingResults[index] = monitor.pingPeer(ctx, address)
		}()
	}

	group.Wait()

	addresses := make([]netip.Addr, 0, len(peers))

	for index, peer := range peers {
		links[index].DeviceID = string(peer.ID)
		links[index].Name = pickPeerName(peer)
		links[index].DNSName = strings.TrimSuffix(peer.DNSName, ".")
		links[index].LinkInfo = ClassifyLink(*peer, pingResults[index])

		if !links[index].Address.IsValid() {
			continue
		}

		addresses = append(addresses, links[index].Address)

		if pingResults[index] != nil && pingResults[index].Err == "" {
			monitor.tracker.Record(links[index].Address, time.Duration(pingResults[index].LatencySeconds*float64(time.Second)))
		}

		links[index].Latency = monitor.tracker.GetMedian(links[index].Address)
	}

	monitor.tracker.Retain(addresses)

	monitor.mu.Lock()
	monitor.latest = links
	monitor.isLatestRunning = parseBackendStateText(status.BackendState) == LoginStateRunning
	monitor.mu.Unlock()

	return slices.Clone(links), nil
}

// Run 按间隔持续刷新直到 ctx 取消，每次成功刷新后调用 onUpdate；刷新失败时保留上一次快照并记录日志。
func (monitor *LinkMonitor) Run(ctx context.Context, onUpdate func([]PeerLink)) {
	ticker := time.NewTicker(monitor.interval)
	defer ticker.Stop()

	for {
		links, err := monitor.Refresh(ctx)

		if err != nil {
			if ctx.Err() != nil {
				return
			}

			monitor.node.logger.Warn("刷新对端链路失败，保留上一次结果", "error", err)
		} else if onUpdate != nil {
			onUpdate(links)
		}

		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

// pingPeer 对对端 ping 一次，失败时返回 nil，由链路判定退回到状态字段。
func (monitor *LinkMonitor) pingPeer(ctx context.Context, address netip.Addr) *ipnstate.PingResult {
	pingContext, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	result, err := monitor.node.backend.PingPeer(pingContext, address)

	if err != nil {
		return nil
	}

	return result
}

// pickPeerAddress 优先返回对端的 IPv4 地址，没有时返回第一个地址。
func pickPeerAddress(peer *ipnstate.PeerStatus) (netip.Addr, bool) {
	for _, address := range peer.TailscaleIPs {
		if address.Is4() {
			return address, true
		}
	}

	if len(peer.TailscaleIPs) > 0 {
		return peer.TailscaleIPs[0], true
	}

	return netip.Addr{}, false
}

// pickPeerName 优先使用 MagicDNS 短名，没有时使用主机名。
func pickPeerName(peer *ipnstate.PeerStatus) string {
	dnsName := strings.TrimSuffix(peer.DNSName, ".")
	shortName, _, _ := strings.Cut(dnsName, ".")

	if shortName != "" {
		return shortName
	}

	return peer.HostName
}

// comparePeerName 按显示名排序，名称相同时按 DNS 名排序保证顺序稳定。
func comparePeerName(left, right *ipnstate.PeerStatus) int {
	if byName := strings.Compare(pickPeerName(left), pickPeerName(right)); byName != 0 {
		return byName
	}

	return strings.Compare(left.DNSName, right.DNSName)
}
