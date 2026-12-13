// 被控端在 tailnet 地址上监听 Sunshine 标准端口并转发到本机实际端口
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package ports

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"
)

// LoopbackHost 是本机回环地址，Sunshine 只监听它，控制端回环转发也只绑定它。
const LoopbackHost = "127.0.0.1"

// HostForwardConfig 是被控端转发的配置。
type HostForwardConfig struct {
	// Tailnet 是 tsnet 节点的 Transport，用于在 tailnet 地址上监听。
	Tailnet Transport
	// TailnetAddress 是本机的 tailnet 地址。
	TailnetAddress netip.Addr
	// ActualSet 是 Sunshine 实际使用的端口组。
	ActualSet PortSet
	// StandardSet 是对端看到的端口组，零值时取 Sunshine 标准端口组。
	StandardSet PortSet
	Options     ForwardOptions
}

// ForwardedTCPPorts 返回需要转发的 TCP 端口：P-5、P、P+21，不含管理网页端口 P+1。
func ForwardedTCPPorts(portSet PortSet) [3]int {
	return [3]int{
		portSet.TCP[0],
		portSet.TCP[1],
		portSet.TCP[3],
	}
}

// BuildHostRoutes 组装被控端路由：tailnet 标准端口转发到本机实际端口，TCP 与 UDP 按相同偏移对应。
func BuildHostRoutes(tailnetAddress netip.Addr, standardSet PortSet, actualSet PortSet) []Route {
	return buildForwardRoutes(tailnetAddress.String(), standardSet, actualSet)
}

// BuildLANRoutes 组装被控端局域网路由：本机全部网卡的标准端口转发到本机实际端口，供未登录 tailnet 的控制端用连接码直连。
func BuildLANRoutes(standardSet PortSet, actualSet PortSet) []Route {
	return buildForwardRoutes("", standardSet, actualSet)
}

// buildForwardRoutes 组装监听在 listenHost 上的路由，listenHost 为空时监听全部网卡。
func buildForwardRoutes(listenHost string, standardSet PortSet, actualSet PortSet) []Route {
	routes := make([]Route, 0, len(standardSet.TCP)+len(standardSet.UDP))
	standardTCP := ForwardedTCPPorts(standardSet)
	actualTCP := ForwardedTCPPorts(actualSet)

	for index, standardPort := range standardTCP {
		routes = append(routes, Route{
			Network:       NetworkTCP,
			ListenAddress: net.JoinHostPort(listenHost, strconv.Itoa(standardPort)),
			TargetAddress: net.JoinHostPort(LoopbackHost, strconv.Itoa(actualTCP[index])),
			Purpose:       forwardedTCPPurposes[index],
		})
	}

	for index, standardPort := range standardSet.UDP {
		routes = append(routes, Route{
			Network:       NetworkUDP,
			ListenAddress: net.JoinHostPort(listenHost, strconv.Itoa(standardPort)),
			TargetAddress: net.JoinHostPort(LoopbackHost, strconv.Itoa(actualSet.UDP[index])),
			Purpose:       udpPurposes[index],
		})
	}

	return routes
}

// StartHostForwarding 在 tailnet 地址上开始转发，关闭"允许被远程控制"时调用返回值的 Close。
func StartHostForwarding(config HostForwardConfig) (*Forwarder, error) {
	if config.Tailnet == nil || !config.TailnetAddress.IsValid() {
		return nil, fmt.Errorf("启动被控端转发失败: %w", ErrInvalidForwardConfig)
	}

	standardSet := config.StandardSet

	if standardSet.Base == 0 {
		derived, err := DerivePortSet(StandardBase)

		if err != nil {
			return nil, err
		}

		standardSet = derived
	}

	if config.ActualSet.Base == 0 {
		return nil, fmt.Errorf("启动被控端转发失败: %w", ErrInvalidForwardConfig)
	}

	routes := BuildHostRoutes(config.TailnetAddress, standardSet, config.ActualSet)

	return StartForwarder(config.Tailnet, LocalTransport{}, routes, config.Options)
}

// StartLANForwarding 在本机全部网卡上按标准端口开始转发到 Sunshine 实际端口，actualSet 为空时返回配置无效错误。
func StartLANForwarding(actualSet PortSet, options ForwardOptions) (*Forwarder, error) {
	if actualSet.Base == 0 {
		return nil, fmt.Errorf("启动被控端局域网转发失败: %w", ErrInvalidForwardConfig)
	}

	standardSet, err := DerivePortSet(StandardBase)

	if err != nil {
		return nil, err
	}

	return StartForwarder(LocalTransport{}, LocalTransport{}, BuildLANRoutes(standardSet, actualSet), options)
}
