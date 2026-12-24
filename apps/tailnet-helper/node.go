// 启动内置的 Tailscale 节点，处理登录并持续报告状态和可以访问的设备
// 创建日期：2026-12-23
// 修改日期：2026-12-24

package main

import (
	"context"
	"fmt"
	"log"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tailscale/wireguard-go/tun"
	"tailscale.com/client/local"
	"tailscale.com/envknob"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/logtail"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tsconst"
	"tailscale.com/tsnet"
)

// ownHostPrefix 是内置节点主机名的开头，由主程序设置，用来认出同一账号里装了 DeskLink 的电脑。
const ownHostPrefix = "desklink-"

// statusInterval 是没有收到通知时重新读取状态的间隔。
const statusInterval = 3 * time.Second

// nodeConfig 是启动节点需要的参数。
type nodeConfig struct {
	stateDir string
	hostname string
	// controlURL 只在测试时指定，为空表示使用 Tailscale 官方服务。
	controlURL string
	isVerbose  bool
}

// peerStatus 是同一 Tailscale 网络里的一台设备。
type peerStatus struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	IsOnline bool   `json:"is_online"`
	// Route 是当前线路，直连时为对方地址，经官方中转时为 "relay:" 加中转代号，没有流量时为空。
	Route string `json:"route,omitempty"`
	// deviceIdentity 在这台电脑回答询问后才有内容。
	deviceIdentity
}

// nodeStatus 是报告给父进程的节点状态。
type nodeStatus struct {
	// State 使用 Tailscale 自己的状态名，例如 NeedsLogin、Starting、Running。
	State    string `json:"state"`
	LoginURL string `json:"login_url,omitempty"`
	Address  string `json:"address,omitempty"`
	Account  string `json:"account,omitempty"`
	// KeyExpiry 是登录到期时间，未登录或不会到期时为空。
	KeyExpiry string `json:"key_expiry,omitempty"`
	// Problem 是影响连接的问题代号，启动中、未登录这类正常过程不算问题。
	Problem string `json:"problem,omitempty"`
	// ProblemDetail 是 Tailscale 给出的英文原因，只写进日志。
	ProblemDetail string       `json:"problem_detail,omitempty"`
	Peers         []peerStatus `json:"peers"`
}

// tailnetNode 持有 tsnet 服务和它的本地接口。
type tailnetNode struct {
	server *tsnet.Server
	client *local.Client
	finder *identityFinder
	// listener 用来指定 UDP 端口使用的网卡，不需要时为空。
	listener *realListener

	mutex sync.Mutex
	// warnings 是最近一次通知里 Tailscale 自己发现的问题。
	warnings map[health.WarnableCode]health.UnhealthyState
}

// startNode 启动节点并立即返回，需要登录时由状态给出链接。
func startNode(config nodeConfig, device tun.Device, finder *identityFinder) (*tailnetNode, error) {
	// 不向 Tailscale 上传日志，两个开关分别作用于后台服务和 tsnet 的日志器
	envknob.SetNoLogsNoSupport()
	logtail.Disable()

	// 默认目录属于用户自己安装的 Tailscale，不能写入
	if err := os.Setenv("TS_LOGS_DIR", config.stateDir); err != nil {
		return nil, fmt.Errorf("设置日志目录失败: %w", err)
	}

	// 测试服务器在虚拟机网段，绑定默认网卡会连不上
	netns.SetEnabled(config.controlURL == "")

	server := &tsnet.Server{
		Dir:        config.stateDir,
		Hostname:   config.hostname,
		ControlURL: config.controlURL,
		Tun:        device,
		UserLogf:   ignoreLog,
	}

	if config.isVerbose {
		server.Logf = log.Printf
	}

	client, err := server.LocalClient()

	if err != nil {
		return nil, fmt.Errorf("启动 Tailscale 节点失败: %w", err)
	}

	node := &tailnetNode{
		server: server,
		client: client,
		finder: finder,
	}

	if needsBypass {
		if err := node.prepareBypass(); err != nil {
			log.Printf("[ERROR] 不能绕开代理软件: %v", err)
		}
	}

	return node, nil
}

// ignoreLog 丢弃 tsnet 的用户日志，其中含有一次性登录链接。
func ignoreLog(string, ...any) {}

// startLogin 恢复运行并申请登录链接。
func (node *tailnetNode) startLogin(ctx context.Context) error {
	_, err := node.client.EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs:          ipn.Prefs{WantRunning: true},
		WantRunningSet: true,
	})

	if err != nil {
		return fmt.Errorf("恢复 Tailscale 运行失败: %w", err)
	}

	if err := node.client.StartLoginInteractive(ctx); err != nil {
		return fmt.Errorf("申请登录链接失败: %w", err)
	}

	return nil
}

// logout 退出账号并清除本机登录凭据。
func (node *tailnetNode) logout(ctx context.Context) error {
	if err := node.client.Logout(ctx); err != nil {
		return fmt.Errorf("退出 Tailscale 账号失败: %w", err)
	}

	return nil
}

// close 停止节点。
func (node *tailnetNode) close() {
	_ = node.server.Close()
}

// watch 在状态变化时调用 report，直到 ctx 取消。
func (node *tailnetNode) watch(ctx context.Context, report func(nodeStatus, localNetwork)) {
	changed := make(chan struct{}, 1)

	go node.finder.run(ctx)
	go node.notifyChanges(ctx, changed)

	ticker := time.NewTicker(statusInterval)
	defer ticker.Stop()

	for {
		status, err := node.client.Status(ctx)

		if err == nil {
			result, network := parseStatus(status)
			result.Problem, result.ProblemDetail = pickProblem(node.currentWarnings(), result.State)
			node.finder.updateDevices(network.selfAddress, network.ownDevices)

			for index := range result.Peers {
				address := netip.MustParseAddr(result.Peers[index].Address)
				result.Peers[index].deviceIdentity = node.finder.identityOf(address)
			}

			report(result, network)
		}

		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-node.finder.changed:
		case <-ticker.C:
		}
	}
}

// notifyChanges 在登录、连接状态或设备列表变化时发出通知，连接断开后重新订阅。
func (node *tailnetNode) notifyChanges(ctx context.Context, changed chan<- struct{}) {
	for ctx.Err() == nil {
		watcher, err := node.client.WatchIPNBus(ctx, ipn.NotifyInitialState|ipn.NotifyInitialHealthState)

		if err != nil {
			waitOrDone(ctx, time.Second)

			continue
		}

		for {
			notification, err := watcher.Next()

			if err != nil {
				break
			}

			if notification.Health != nil {
				node.rememberWarnings(notification.Health.Warnings)
			}

			select {
			case changed <- struct{}{}:
			default:
			}
		}

		_ = watcher.Close()
	}
}

func (node *tailnetNode) rememberWarnings(warnings map[health.WarnableCode]health.UnhealthyState) {
	node.mutex.Lock()
	defer node.mutex.Unlock()

	node.warnings = warnings
}

func (node *tailnetNode) currentWarnings() map[health.WarnableCode]health.UnhealthyState {
	node.mutex.Lock()
	defer node.mutex.Unlock()

	return node.warnings
}

// pickProblem 选出要告诉用户的问题代号和原因，没有时都为空。
func pickProblem(warnings map[health.WarnableCode]health.UnhealthyState, state string) (string, string) {
	if warning, isFound := warnings[tsconst.HealthWarnableNetworkStatus]; isFound {
		return string(warning.WarnableCode), warning.Text
	}

	// 还没有登录时也有这一项，带有错误原因才说明登录请求失败
	if warning, isFound := warnings[tsconst.HealthWarnableLoginState]; isFound && warning.Args[health.ArgError] != "" {
		return string(warning.WarnableCode), warning.Text
	}

	if state != ipn.Running.String() {
		return "", ""
	}

	problem, detail := "", ""

	for code, warning := range warnings {
		if warning.ImpactsConnectivity && (problem == "" || string(code) < problem) {
			problem, detail = string(code), warning.Text
		}
	}

	return problem, detail
}

func waitOrDone(ctx context.Context, duration time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(duration):
	}
}

// parseStatus 转换为报告给父进程的状态和转发需要的地址。
func parseStatus(status *ipnstate.Status) (nodeStatus, localNetwork) {
	result := nodeStatus{
		State:    status.BackendState,
		LoginURL: status.AuthURL,
		Peers:    []peerStatus{},
	}
	network := localNetwork{ownDevices: make(map[netip.Addr]bool)}

	if status.Self != nil && status.BackendState == ipn.Running.String() {
		network.selfAddress = pickIPv4(status.Self.TailscaleIPs)
		result.Account = getAccountName(status, status.Self.UserID)

		if network.selfAddress.IsValid() {
			result.Address = network.selfAddress.String()
		}

		if status.Self.KeyExpiry != nil {
			result.KeyExpiry = status.Self.KeyExpiry.UTC().Format(time.RFC3339)
		}
	}

	for _, peer := range status.Peer {
		address := pickIPv4(peer.TailscaleIPs)

		if !address.IsValid() || peer.Expired {
			continue
		}

		network.peerAddresses = append(network.peerAddresses, address)

		if network.selfAddress.IsValid() && isOwnDevice(status.Self, peer) {
			network.ownDevices[address] = peer.Online
		}

		result.Peers = append(result.Peers, peerStatus{
			Name:     pickPeerName(peer),
			Address:  address.String(),
			IsOnline: peer.Online,
			Route:    parseRoute(peer),
		})
	}

	slices.SortFunc(network.peerAddresses, netip.Addr.Compare)
	slices.SortFunc(result.Peers, func(left peerStatus, right peerStatus) int {
		return strings.Compare(left.Address, right.Address)
	})

	return result, network
}

// isOwnDevice 判断一台设备是不是同一账号里装了 DeskLink 的电脑，带标签的设备不属于任何账号。
func isOwnDevice(self *ipnstate.PeerStatus, peer *ipnstate.PeerStatus) bool {
	return self.UserID == peer.UserID && !self.IsTagged() && !peer.IsTagged() && !peer.ShareeNode &&
		strings.HasPrefix(peer.HostName, ownHostPrefix)
}

// getAccountName 返回登录账号，没有资料时为空。
func getAccountName(status *ipnstate.Status, userID tailcfg.UserID) string {
	profile, isFound := status.User[userID]

	if !isFound {
		return ""
	}

	return profile.LoginName
}

// pickIPv4 返回第一个 IPv4 地址，没有时返回无效地址。
func pickIPv4(addresses []netip.Addr) netip.Addr {
	for _, address := range addresses {
		if address.Is4() {
			return address
		}
	}

	return netip.Addr{}
}

// pickPeerName 优先使用 Tailscale 里的设备名，没有时使用系统主机名。
func pickPeerName(peer *ipnstate.PeerStatus) string {
	name, _, _ := strings.Cut(peer.DNSName, ".")

	if name != "" {
		return name
	}

	return peer.HostName
}

// parseRoute 返回和设备通信使用的线路。
func parseRoute(peer *ipnstate.PeerStatus) string {
	if peer.CurAddr != "" {
		return peer.CurAddr
	}

	if peer.Active && peer.Relay != "" {
		return "relay:" + peer.Relay
	}

	return ""
}
