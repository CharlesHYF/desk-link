// 判定控制端每次连接实际走的路径与会话期间的链路变化并写入连接日志，保留最近若干条供诊断包导出
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connection

import (
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// MaxPathCount 是内存中保留的连接路径条数上限，超出时丢弃最早的一条。
const MaxPathCount = 20

// 连接路径的通道：DeskLink 局域网通道按 IP 直接拨号，tailnet 通道经 tsnet 拨号。
const (
	PathChannelLAN     = "lan"
	PathChannelTailnet = "tailnet"
)

// 连接路径的记录时机：发起成功、发起失败、会话期间链路变化、连接释放。
const (
	PathStageConnected = "connected"
	PathStageFailed    = "failed"
	PathStageChanged   = "changed"
	PathStageReleased  = "released"
)

// defaultPathWatchInterval 是会话期间读取链路快照的间隔，快照本身每 5 秒刷新一次。
const defaultPathWatchInterval = 2 * time.Second

// 端点地址族。
const (
	AddressFamilyIPv4 = "ipv4"
	AddressFamilyIPv6 = "ipv6"
)

// 端点地址范围，shared 是运营商级 NAT 共享地址段 100.64.0.0/10。
const (
	AddressScopeLoopback  = "loopback"
	AddressScopeLinkLocal = "link-local"
	AddressScopePrivate   = "private"
	AddressScopeShared    = "shared"
	AddressScopePublic    = "public"
	AddressScopeUnknown   = "unknown"
)

// sharedAddressPrefix 是 RFC 6598 运营商级 NAT 共享地址段，netip 的 IsPrivate 不包含它。
var sharedAddressPrefix = netip.MustParsePrefix("100.64.0.0/10")

// ConnectionPath 是一次连接在某一时机实际走的路径，只含地址与链路类型，不含任何凭据。
type ConnectionPath struct {
	RecordedAt time.Time `json:"recorded_at"`
	Stage      string    `json:"stage"`
	PeerName   string    `json:"peer_name"`
	// PeerAddress 是控制端拨号的对端地址：局域网通道为用户输入的 IP，tailnet 通道为对端 tailnet IP，查找对端失败时为空。
	PeerAddress string `json:"peer_address"`
	Channel     string `json:"channel"`
	// TailnetLink 只在 tailnet 通道有值，取 tailnet.LinkKind：direct、relay、peer-relay、offline 或 unknown。
	TailnetLink string `json:"tailnet_link,omitempty"`
	// RelayRegion 只在 DERP 中继时有值，是中继区域的显示名。
	RelayRegion string `json:"relay_region,omitempty"`
	// Endpoint 是数据实际发往的地址：局域网通道为对端 IP，tailnet 直连为 WireGuard 端点 ip:port，中继时为空。
	Endpoint       string `json:"endpoint,omitempty"`
	EndpointFamily string `json:"endpoint_family,omitempty"`
	EndpointScope  string `json:"endpoint_scope,omitempty"`
}

// pathHistory 保存最近 MaxPathCount 条连接路径，可并发使用。
type pathHistory struct {
	mutex sync.Mutex
	paths []ConnectionPath
}

// append 追加一条路径，超出上限时丢弃最早的一条。
func (history *pathHistory) append(path ConnectionPath) {
	history.mutex.Lock()
	defer history.mutex.Unlock()

	history.paths = append(history.paths, path)

	if len(history.paths) > MaxPathCount {
		history.paths = history.paths[len(history.paths)-MaxPathCount:]
	}
}

// list 返回路径副本，最新的在前。
func (history *pathHistory) list() []ConnectionPath {
	history.mutex.Lock()
	paths := slices.Clone(history.paths)
	history.mutex.Unlock()

	slices.Reverse(paths)

	return paths
}

// ListConnectionPaths 返回最近的连接路径，最新的在前，供诊断包导出。
func (service *Service) ListConnectionPaths() []ConnectionPath {
	return service.paths.list()
}

// isLANPeer 判断对端地址是否走 DeskLink 局域网通道：只有 tailnet 地址段之外的地址按 IP 直接拨号。
func isLANPeer(peerAddress netip.Addr) bool {
	return peerAddress.IsValid() && !isTailnetAddress(net.JoinHostPort(peerAddress.String(), "0"))
}

// describePath 按对端地址与最近一次链路快照判定连接路径，isLAN 为 true 时是局域网通道。
func (service *Service) describePath(stage string, peerName string, peerAddress netip.Addr, isLAN bool) ConnectionPath {
	path := ConnectionPath{
		RecordedAt: service.now(),
		Stage:      stage,
		PeerName:   peerName,
		Channel:    PathChannelTailnet,
	}

	if peerAddress.IsValid() {
		path.PeerAddress = peerAddress.String()
	}

	if isLAN {
		path.Channel = PathChannelLAN
		path.Endpoint = path.PeerAddress
		path.EndpointFamily, path.EndpointScope = classifyEndpoint(path.Endpoint)

		return path
	}

	link := service.findLink(peerAddress)
	path.TailnetLink = string(link.Kind)
	path.RelayRegion = link.RegionName

	if link.Endpoint != "" {
		path.Endpoint = link.Endpoint
		path.EndpointFamily, path.EndpointScope = classifyEndpoint(link.Endpoint)
	}

	return path
}

// findLink 在链路快照中按 tailnet 地址查找对端链路，没有快照来源或找不到时返回 unknown。
func (service *Service) findLink(peerAddress netip.Addr) tailnet.LinkInfo {
	if service.links == nil || !peerAddress.IsValid() {
		return tailnet.LinkInfo{Kind: tailnet.LinkKindUnknown}
	}

	for _, link := range service.links.GetLinks() {
		if link.Address == peerAddress.Unmap() {
			return link.LinkInfo
		}
	}

	return tailnet.LinkInfo{Kind: tailnet.LinkKindUnknown}
}

// recordPath 保存连接路径并写一行日志，发起失败时记 WARN 并附带失败原因。
func (service *Service) recordPath(path ConnectionPath, failure error) {
	service.paths.append(path)

	attributes := []any{
		"stage", path.Stage,
		"peer_name", path.PeerName,
		"peer_address", path.PeerAddress,
		"channel", path.Channel,
		"tailnet_link", path.TailnetLink,
		"relay_region", path.RelayRegion,
		"endpoint", path.Endpoint,
		"endpoint_family", path.EndpointFamily,
		"endpoint_scope", path.EndpointScope,
	}

	if failure != nil {
		attributes = append(attributes, "error", failure.Error())
		service.logger.Warn("记录连接路径", attributes...)

		return
	}

	service.logger.Info("记录连接路径", attributes...)
}

// recordAttemptPath 按发起信息记录连接路径，参数校验阶段的失败不记录。
func (service *Service) recordAttemptPath(attempt *connectAttempt, failure error) {
	if !attempt.isStarted {
		return
	}

	stage := PathStageConnected

	if failure != nil {
		stage = PathStageFailed
	}

	service.recordPath(service.describePath(stage, attempt.peerName, attempt.peerAddress, attempt.isLAN), failure)
}

// watchPathChanges 在 tailnet 会话期间按间隔读取链路快照，相对 initial 在直连、DERP 中继、对端中继之间切换或直连端点范围变化时记录一条 changed，连接结束时退出。
// 快照暂时找不到对端（unknown）不算变化，避免快照刷新失败时成对记录。
func (service *Service) watchPathChanges(conn *connection, initial tailnet.LinkInfo) {
	defer close(conn.pathWatchDone)

	if !conn.peerAddress.IsValid() || isLANPeer(conn.peerAddress) {
		return
	}

	previous := initial
	ticker := time.NewTicker(service.pathWatchInterval)
	defer ticker.Stop()

	for {
		select {
		case <-conn.context.Done():
			return
		case <-ticker.C:
		}

		current := service.findLink(conn.peerAddress)

		if current.Kind == tailnet.LinkKindUnknown || !isLinkChanged(previous, current) {
			continue
		}

		previous = current
		service.recordPath(service.describePath(PathStageChanged, conn.peerName, conn.peerAddress, false), nil)
	}
}

// isLinkChanged 判断链路类型、中继区域或直连端点的地址范围是否变化，同一范围内的端点端口变化不算。
func isLinkChanged(previous tailnet.LinkInfo, current tailnet.LinkInfo) bool {
	if previous.Kind != current.Kind || previous.RegionCode != current.RegionCode {
		return true
	}

	previousFamily, previousScope := classifyEndpoint(previous.Endpoint)
	currentFamily, currentScope := classifyEndpoint(current.Endpoint)

	return previousFamily != currentFamily || previousScope != currentScope
}

// netstackStatsSource 是能读取 tsnet netstack UDP 计数的对端目录，*tailnet.Node 满足它。
type netstackStatsSource interface {
	GetNetstackUDPStats() (tailnet.NetstackUDPStats, error)
}

var _ netstackStatsSource = (*tailnet.Node)(nil)

// readNetstackStats 读取 tailnet 会话的 netstack 累计计数，局域网通道、对端目录不支持或读取失败时返回 false。
func (service *Service) readNetstackStats(peerAddress netip.Addr) (tailnet.NetstackUDPStats, bool) {
	source, isSource := service.peers.(netstackStatsSource)

	if !isSource || isLANPeer(peerAddress) {
		return tailnet.NetstackUDPStats{}, false
	}

	stats, err := source.GetNetstackUDPStats()

	if err != nil {
		return tailnet.NetstackUDPStats{}, false
	}

	return stats, true
}

// logNetstackStats 记录本次 tailnet 会话期间 netstack 的 UDP 计数增量，receive_buffer_errors 大于 0 表示 tsnet 侧因接收缓冲满丢弃了回程数据报。
// netstack 计数是本机全部 tailnet 流量的合计，同时有多个会话时增量包含其他会话。
func (service *Service) logNetstackStats(conn *connection) {
	if !conn.hasNetstackAtStart {
		return
	}

	current, isRead := service.readNetstackStats(conn.peerAddress)

	if !isRead {
		service.logger.Info("读取 tsnet netstack 计数失败，跳过会话 UDP 统计", "peer_name", conn.peerName)

		return
	}

	delta := current.Subtract(conn.netstackAtStart)
	attributes := []any{
		"peer_name", conn.peerName,
		"udp_packets_received", delta.PacketsReceived,
		"udp_receive_buffer_errors", delta.ReceiveBufferErrors,
		"udp_packets_sent", delta.PacketsSent,
		"udp_packet_send_errors", delta.PacketSendErrors,
		"dropped_packets", delta.DroppedPackets,
	}

	if delta.ReceiveBufferErrors > 0 || delta.PacketSendErrors > 0 || delta.DroppedPackets > 0 {
		service.logger.Warn("记录会话 tsnet UDP 统计", attributes...)

		return
	}

	service.logger.Info("记录会话 tsnet UDP 统计", attributes...)
}

// classifyEndpoint 解析 IP 或 ip:port 文本，返回地址族与地址范围，无法解析时地址族为空、范围为 unknown。
func classifyEndpoint(endpoint string) (string, string) {
	address, err := netip.ParseAddr(endpoint)

	if err != nil {
		addressPort, portErr := netip.ParseAddrPort(endpoint)

		if portErr != nil {
			return "", AddressScopeUnknown
		}

		address = addressPort.Addr()
	}

	address = address.Unmap()
	family := AddressFamilyIPv6

	if address.Is4() {
		family = AddressFamilyIPv4
	}

	switch {
	case address.IsLoopback():
		return family, AddressScopeLoopback
	case address.IsLinkLocalUnicast():
		return family, AddressScopeLinkLocal
	case address.IsPrivate():
		return family, AddressScopePrivate
	case sharedAddressPrefix.Contains(address):
		return family, AddressScopeShared
	case address.IsGlobalUnicast():
		return family, AddressScopePublic
	default:
		return family, AddressScopeUnknown
	}
}
