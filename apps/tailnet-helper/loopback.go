// 在本机回环端口和 Tailscale 网络之间转发 UDP 数据报，供多个本机程序同时使用
// 创建日期：2026-12-23
// 修改日期：2026-12-24

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"sync"
	"time"
)

// addressSize 是每个回环数据报开头的对方地址长度，依次为 4 字节 IPv4 地址和 2 字节端口。
const addressSize = 6

// tokenSize 是本机程序登记时出示的令牌长度。
const tokenSize = 16

// clientIdleTimeout 是登记的本机程序多久没有续期就停止接收。
const clientIdleTimeout = 20 * time.Second

// sessionTokenLifetime 是会话令牌没有使用多久后可以删除，会话窗口关闭时不需要通知。
const sessionTokenLifetime = time.Minute

// loopbackBufferSize 是回环端口的收发缓冲，可容纳一个约 4 MB 的关键帧。
const loopbackBufferSize = 4 << 20

// 没有指定端口时在这个范围内选择。
const (
	firstDynamicPort = 49152
	dynamicPortCount = 16384
)

// maxListedPeers 限制登记应答里的地址数量，保证应答不超过一个普通数据包。
const maxListedPeers = 300

// errPortInUse 表示 Tailscale 端口已经分配给另一个令牌。
var errPortInUse = errors.New("端口已经被占用")

// token 是父进程发给一个本机程序的随机令牌。
type token [tokenSize]byte

// client 是一个可以使用 Tailscale 网络的本机程序。
type client struct {
	port uint16
	// isSession 表示端口是自动选择的，令牌只供一个会话窗口使用。
	isSession bool
	// address 是登记时的回环来源地址，尚未登记时无效。
	address  netip.AddrPort
	lastSeen time.Time
}

// localNetwork 是转发和查找设备需要的地址。
type localNetwork struct {
	selfAddress   netip.Addr
	peerAddresses []netip.Addr
	// ownDevices 是同一账号里装了 DeskLink 的电脑，值表示是否在线。
	ownDevices map[netip.Addr]bool
}

// loopback 持有回环端口和已登记的本机程序。
type loopback struct {
	conn *net.UDPConn
	// send 把数据报交给虚拟网卡。
	send func(source netip.AddrPort, target netip.AddrPort, payload []byte)

	mutex     sync.RWMutex
	clients   map[token]*client
	byPort    map[uint16]*client
	byAddress map[netip.AddrPort]*client
	network   localNetwork
}

// openLoopback 打开只接受本机数据的回环端口。
func openLoopback() (*loopback, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})

	if err != nil {
		return nil, fmt.Errorf("打开回环端口失败: %w", err)
	}

	// 系统上限较低时保留系统默认值，不影响使用
	_ = conn.SetReadBuffer(loopbackBufferSize)
	_ = conn.SetWriteBuffer(loopbackBufferSize)

	return &loopback{
		conn:      conn,
		clients:   make(map[token]*client),
		byPort:    make(map[uint16]*client),
		byAddress: make(map[netip.AddrPort]*client),
	}, nil
}

// localAddress 返回回环端口的地址。
func (relay *loopback) localAddress() string {
	return relay.conn.LocalAddr().String()
}

// allowClient 允许持有令牌的程序使用指定的 Tailscale 端口，port 为 0 时自动选择。
func (relay *loopback) allowClient(id token, port uint16) error {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()

	relay.removeLocked(id)
	relay.removeUnusedLocked()
	isSession := port == 0

	if isSession {
		port = relay.pickPortLocked()
	}

	if _, isUsed := relay.byPort[port]; isUsed {
		return fmt.Errorf("%d: %w", port, errPortInUse)
	}

	added := &client{
		port:      port,
		isSession: isSession,
		lastSeen:  time.Now(),
	}
	relay.clients[id] = added
	relay.byPort[port] = added

	return nil
}

// revokeClient 收回令牌，令牌不存在时无副作用。
func (relay *loopback) revokeClient(id token) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()

	relay.removeLocked(id)
}

func (relay *loopback) removeLocked(id token) {
	removed, isKnown := relay.clients[id]

	if !isKnown {
		return
	}

	delete(relay.clients, id)
	delete(relay.byPort, removed.port)
	delete(relay.byAddress, removed.address)
}

// removeUnusedLocked 删除已经关闭的会话窗口留下的令牌。
func (relay *loopback) removeUnusedLocked() {
	for id, known := range relay.clients {
		if known.isSession && time.Since(known.lastSeen) > sessionTokenLifetime {
			relay.removeLocked(id)
		}
	}
}

func (relay *loopback) pickPortLocked() uint16 {
	for {
		port := uint16(firstDynamicPort + rand.IntN(dynamicPortCount))

		if _, isUsed := relay.byPort[port]; !isUsed {
			return port
		}
	}
}

// updateNetwork 更新本机和对方设备的 Tailscale 地址。
func (relay *loopback) updateNetwork(network localNetwork) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()

	relay.network = network
}

// serve 循环处理本机程序发来的数据报，回环端口关闭后返回。
func (relay *loopback) serve() error {
	buffer := make([]byte, 64<<10)

	for {
		size, address, err := relay.conn.ReadFromUDPAddrPort(buffer)

		if errors.Is(err, net.ErrClosed) {
			return nil
		}

		if err != nil {
			// Windows 会把对方端口已关闭报告为读取错误，不影响后续数据
			continue
		}

		if size < addressSize {
			continue
		}

		target := readAddress(buffer)

		if target.Port() == 0 {
			relay.registerClient(address, buffer[addressSize:size])

			continue
		}

		relay.sendToTailnet(address, target, buffer[addressSize:size])
	}
}

// registerClient 核对令牌，记录来源地址并回复本机和对方设备的地址。
func (relay *loopback) registerClient(address netip.AddrPort, content []byte) {
	if len(content) != tokenSize {
		return
	}

	relay.mutex.Lock()
	registered, isKnown := relay.clients[token(content)]

	if !isKnown {
		relay.mutex.Unlock()

		return
	}

	if registered.address != address {
		delete(relay.byAddress, registered.address)
		registered.address = address
		relay.byAddress[address] = registered
	}

	registered.lastSeen = time.Now()
	answer := buildAnswer(relay.network, registered.port)
	relay.mutex.Unlock()

	_, _ = relay.conn.WriteToUDPAddrPort(answer, address)
}

// buildAnswer 组装登记应答，依次为 6 个 0、本机地址和端口、全部对方地址。
func buildAnswer(network localNetwork, port uint16) []byte {
	answer := make([]byte, addressSize, addressSize*2+len(network.peerAddresses)*4)

	if !network.selfAddress.Is4() {
		return answer
	}

	answer = append(answer, network.selfAddress.AsSlice()...)
	answer = binary.BigEndian.AppendUint16(answer, port)

	for index, address := range network.peerAddresses {
		if index == maxListedPeers {
			break
		}

		answer = append(answer, address.AsSlice()...)
	}

	return answer
}

// sendToTailnet 以本机 Tailscale 地址发出数据报，没有登记的来源一律忽略。
func (relay *loopback) sendToTailnet(address netip.AddrPort, target netip.AddrPort, payload []byte) {
	relay.mutex.RLock()
	sender, isKnown := relay.byAddress[address]
	selfAddress := relay.network.selfAddress
	relay.mutex.RUnlock()

	if !isKnown || !selfAddress.Is4() {
		return
	}

	relay.send(netip.AddrPortFrom(selfAddress, sender.port), target, payload)
}

// receiveFromTailnet 把收到的数据报交给使用该端口的本机程序。
func (relay *loopback) receiveFromTailnet(source netip.AddrPort, localPort uint16, payload []byte) {
	relay.mutex.RLock()
	receiver, isKnown := relay.byPort[localPort]
	var address netip.AddrPort

	if isKnown && time.Since(receiver.lastSeen) < clientIdleTimeout {
		address = receiver.address
	}

	relay.mutex.RUnlock()

	if !address.IsValid() || len(payload) > maxPayloadSize {
		return
	}

	var frame [addressSize + maxPayloadSize]byte
	sourceBytes := source.Addr().As4()
	copy(frame[:4], sourceBytes[:])
	binary.BigEndian.PutUint16(frame[4:addressSize], source.Port())
	size := addressSize + copy(frame[addressSize:], payload)
	_, _ = relay.conn.WriteToUDPAddrPort(frame[:size], address)
}

// close 关闭回环端口。
func (relay *loopback) close() {
	_ = relay.conn.Close()
}

// readAddress 读取数据报开头的对方地址。
func readAddress(content []byte) netip.AddrPort {
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte(content[:4])), binary.BigEndian.Uint16(content[4:addressSize]))
}
