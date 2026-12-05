// 控制端为每台远端设备管理 127.0.0.1 上的弹性回环转发
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package ports

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"sync"
)

// ErrInvalidForwardConfig 表示转发配置缺少必填项。
var ErrInvalidForwardConfig = errors.New("转发配置无效")

// LoopbackConfig 是回环转发管理器的配置。
type LoopbackConfig struct {
	// Tailnet 是 tsnet 节点的 Transport，用于连接远端设备。
	Tailnet Transport
	// StandardSet 是远端看到的端口组，零值时取 Sunshine 标准端口组。
	StandardSet PortSet
	// IsFree 判断回环端口组是否空闲，零值时用本机探测。
	IsFree  func(PortSet) bool
	Options ForwardOptions
}

// LoopbackForward 是某台远端设备当前的回环转发。
type LoopbackForward struct {
	DeviceID      string
	RemoteAddress netip.Addr
	PortSet       PortSet
	// IsReused 为 true 表示沿用了上次的回环基准端口。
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

	if config.IsFree == nil {
		config.IsFree = IsForwardPortSetFree
	}

	return &LoopbackManager{
		config:   config,
		forwards: make(map[string]*LoopbackForward),
	}, nil
}

// BuildLoopbackRoutes 组装控制端路由：回环端口按偏移转发到远端 tailnet 地址的标准端口。
func BuildLoopbackRoutes(loopbackSet PortSet, remoteAddress netip.Addr, standardSet PortSet) []Route {
	routes := make([]Route, 0, len(loopbackSet.TCP)+len(loopbackSet.UDP))
	loopbackTCP := ForwardedTCPPorts(loopbackSet)
	standardTCP := ForwardedTCPPorts(standardSet)

	for index, loopbackPort := range loopbackTCP {
		routes = append(routes, Route{
			Network:       NetworkTCP,
			ListenAddress: net.JoinHostPort(LoopbackHost, strconv.Itoa(loopbackPort)),
			TargetAddress: net.JoinHostPort(remoteAddress.String(), strconv.Itoa(standardTCP[index])),
		})
	}

	for index, loopbackPort := range loopbackSet.UDP {
		routes = append(routes, Route{
			Network:       NetworkUDP,
			ListenAddress: net.JoinHostPort(LoopbackHost, strconv.Itoa(loopbackPort)),
			TargetAddress: net.JoinHostPort(remoteAddress.String(), strconv.Itoa(standardSet.UDP[index])),
		})
	}

	return routes
}

// Open 为远端设备开启回环转发，优先沿用 previousBase；设备已有转发时先关闭再重开，并优先沿用它当前的端口。
// previousBase 为 0 表示没有上次记录；找不到空闲端口组时返回 ErrNoFreePortSet。
func (manager *LoopbackManager) Open(deviceID string, remoteAddress netip.Addr, previousBase int) (LoopbackForward, error) {
	if deviceID == "" || !remoteAddress.IsValid() {
		return LoopbackForward{}, fmt.Errorf("开启回环转发失败: %w", ErrInvalidForwardConfig)
	}

	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	existing := manager.forwards[deviceID]

	if existing != nil {
		if existing.RemoteAddress == remoteAddress {
			return *existing, nil
		}

		previousBase = existing.PortSet.Base
		_ = existing.forwarder.Close()
		delete(manager.forwards, deviceID)
	}

	forward, err := manager.startForward(deviceID, remoteAddress, previousBase)

	if err != nil {
		return LoopbackForward{}, err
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

// startForward 选出空闲端口组并启动转发；探测后绑定失败时排除该组重新选择。
func (manager *LoopbackManager) startForward(deviceID string, remoteAddress netip.Addr, previousBase int) (*LoopbackForward, error) {
	failedBases := make(map[int]bool)

	isFree := func(portSet PortSet) bool {
		return !failedBases[portSet.Base] && manager.config.IsFree(portSet)
	}

	for range CandidateCount + 1 {
		loopbackSet, err := SelectPortSetFrom(previousBase, LoopbackCandidateBases(), isFree)

		if err != nil {
			return nil, err
		}

		routes := BuildLoopbackRoutes(loopbackSet, remoteAddress, manager.config.StandardSet)
		forwarder, err := StartForwarder(LocalTransport{}, manager.config.Tailnet, routes, manager.config.Options)

		if err != nil {
			failedBases[loopbackSet.Base] = true

			continue
		}

		return &LoopbackForward{
			DeviceID:      deviceID,
			RemoteAddress: remoteAddress,
			PortSet:       loopbackSet,
			IsReused:      previousBase != 0 && loopbackSet.Base == previousBase,
			forwarder:     forwarder,
		}, nil
	}

	return nil, ErrNoFreePortSet
}
