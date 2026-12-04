// 在回环地址上探测需要转发的端口是否空闲
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package ports

import (
	"net"
	"strconv"
	"time"
)

// probeDialTimeout 是连接已有监听者的探测超时。
const probeDialTimeout = 200 * time.Millisecond

// IsForwardPortSetFree 判断端口组中需要转发的端口在回环地址上是否全部空闲，管理网页端口不检查。
func IsForwardPortSetFree(portSet PortSet) bool {
	for _, port := range ForwardedTCPPorts(portSet) {
		if !isLoopbackTCPPortFree(port) {
			return false
		}
	}

	for _, port := range portSet.UDP {
		if !isLoopbackUDPPortFree(port) {
			return false
		}
	}

	return true
}

// isLoopbackTCPPortFree 先尝试连接再尝试监听，任何一步成功占用都视为不空闲。
func isLoopbackTCPPortFree(port int) bool {
	address := net.JoinHostPort(LoopbackHost, strconv.Itoa(port))

	connection, err := net.DialTimeout(NetworkTCP, address, probeDialTimeout)

	if err == nil {
		_ = connection.Close()

		return false
	}

	listener, err := net.Listen(NetworkTCP, address)

	if err != nil {
		return false
	}

	_ = listener.Close()

	return true
}

// isLoopbackUDPPortFree 尝试在回环地址上绑定 UDP 端口。
func isLoopbackUDPPortFree(port int) bool {
	address := net.JoinHostPort(LoopbackHost, strconv.Itoa(port))

	packetConn, err := net.ListenPacket(NetworkUDP, address)

	if err != nil {
		return false
	}

	_ = packetConn.Close()

	return true
}
