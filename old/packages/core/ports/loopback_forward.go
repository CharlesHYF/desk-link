// 控制端为每台远端设备管理 IPv6 回环地址上的转发，端口与远端 Sunshine 实际端口一致
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package ports

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"sync"
)

// LoopbackForwardHost 是控制端回环转发的监听地址；本机 Sunshine 只监听 IPv4 回环，同号端口不冲突。
const LoopbackForwardHost = "::1"

// ErrInvalidForwardConfig 表示转发配置缺少必填项。
var ErrInvalidForwardConfig = errors.New("转发配置无效")

// ErrLoopbackPortsInUse 表示远端实际端口组在本机回环地址上已被占用，常见于另一台实际端口相同的设备正在连接。
var ErrLoopbackPortsInUse = errors.New("回环端口已被占用")

// LoopbackConfig 是回环转发管理器的配置。
type LoopbackConfig struct {
	// Tailnet 是 tsnet 节点的 Transport，用于连接远端设备。
	Tailnet Transport
	// StandardSet 是远端对外监听的端口组，零值时取 Sunshine 标准端口组。
	StandardSet PortSet
	Options     ForwardOptions
}

// LoopbackForward 是某台远端设备当前的回环转发。
type LoopbackForward struct {
	DeviceID      string
	RemoteAddress netip.Addr
	// PortSet 是本机监听的端口组，等于远端 Sunshine 实际使用的端口组。
	PortSet PortSet
	// IsReused 为 true 表示沿用了该设备已有的转发。
	IsReused  bool
	forwarder *Forwarder
}

// LoopbackManager 管理各远端设备的回环转发，同一设备只保留一组。
type LoopbackManager struct {
	config   LoopbackConfig
	mutex    sync.Mutex
	forwards map[string]*LoopbackForward
}

// NewLoopbackManager 创建回环转发管理器。
func NewLoopbackManager(config LoopbackConfig) (*LoopbackManager, error) {
	if config.Tailnet == nil {
		return nil, fmt.Errorf("创建回环转发管理器失败: %w", ErrInvalidForwardConfig)
	}

	if config.StandardSet.Base == 0 {
		derived, err := DerivePortSet(StandardBase)

		if err != nil {
			return nil, err
		}

		config.StandardSet = derived
	}

	return &LoopbackManager{
		config:   config,
		forwards: make(map[string]*LoopbackForward),
	}, nil
}

// BuildLoopbackRoutes 组装控制端路由：IPv6 回环地址上的远端实际端口按偏移转发到远端地址的标准端口。
func BuildLoopbackRoutes(remoteActualSet PortSet, remoteAddress netip.Addr, standardSet PortSet) []Route {
	routes := make([]Route, 0, len(remoteActualSet.TCP)+len(remoteActualSet.UDP))
	listenTCP := ForwardedTCPPorts(remoteActualSet)
	standardTCP := ForwardedTCPPorts(standardSet)

	for index, listenPort := range listenTCP {
		routes = append(routes, Route{
			Network:       NetworkTCP,
			ListenAddress: net.JoinHostPort(LoopbackForwardHost, strconv.Itoa(listenPort)),
			TargetAddress: net.JoinHostPort(remoteAddress.String(), strconv.Itoa(standardTCP[index])),
			Purpose:       forwardedTCPPurposes[index],
		})
	}

	for index, listenPort := range remoteActualSet.UDP {
		routes = append(routes, Route{
			Network:       NetworkUDP,
			ListenAddress: net.JoinHostPort(LoopbackForwardHost, strconv.Itoa(listenPort)),
			TargetAddress: net.JoinHostPort(remoteAddress.String(), strconv.Itoa(standardSet.UDP[index])),
			Purpose:       udpPurposes[index],
		})
	}

	return routes
}

// MoonlightAddress 返回 Moonlight 连接回环转发使用的地址，IPv6 地址带方括号。
func (forward LoopbackForward) MoonlightAddress() string {
	return net.JoinHostPort(LoopbackForwardHost, strconv.Itoa(forward.PortSet.Base))
}

// Open 按远端 Sunshine 实际基准端口为远端设备开启回环转发；设备已有相同地址与端口的转发时直接沿用，否则先关闭再重开。
// 端口在本机回环地址上被占用时返回 ErrLoopbackPortsInUse。
func (manager *LoopbackManager) Open(deviceID string, remoteAddress netip.Addr, remoteActualBase int) (LoopbackForward, error) {
	if deviceID == "" || !remoteAddress.IsValid() {
		return LoopbackForward{}, fmt.Errorf("开启回环转发失败: %w", ErrInvalidForwardConfig)
	}

	remoteActualSet, err := DerivePortSet(remoteActualBase)

	if err != nil {
		return LoopbackForward{}, fmt.Errorf("开启回环转发失败: %w", err)
	}

	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	existing := manager.forwards[deviceID]

	if existing != nil {
		if existing.RemoteAddress == remoteAddress && existing.PortSet == remoteActualSet {
			reused := *existing
			reused.IsReused = true

			return reused, nil
		}

		_ = existing.forwarder.Close()
		delete(manager.forwards, deviceID)
	}

	routes := BuildLoopbackRoutes(remoteActualSet, remoteAddress, manager.config.StandardSet)
	forwarder, err := StartForwarder(LocalTransport{}, manager.config.Tailnet, routes, manager.config.Options)

	if err != nil {
		return LoopbackForward{}, fmt.Errorf("开启回环转发失败 %d: %w: %w", remoteActualBase, ErrLoopbackPortsInUse, err)
	}

	forward := &LoopbackForward{
		DeviceID:      deviceID,
		RemoteAddress: remoteAddress,
		PortSet:       remoteActualSet,
		forwarder:     forwarder,
	}
	manager.forwards[deviceID] = forward

	return *forward, nil
}

// Close 关闭某台设备的回环转发，设备没有转发时无副作用。
func (manager *LoopbackManager) Close(deviceID string) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	forward := manager.forwards[deviceID]

	if forward == nil {
		return
	}

	_ = forward.forwarder.Close()
	delete(manager.forwards, deviceID)
}

// CloseAll 关闭全部设备的回环转发。
func (manager *LoopbackManager) CloseAll() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	for deviceID, forward := range manager.forwards {
		_ = forward.forwarder.Close()
		delete(manager.forwards, deviceID)
	}
}

// List 返回当前全部回环转发的快照。
func (manager *LoopbackManager) List() []LoopbackForward {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	forwards := make([]LoopbackForward, 0, len(manager.forwards))

	for _, forward := range manager.forwards {
		forwards = append(forwards, *forward)
	}

	return forwards
}
