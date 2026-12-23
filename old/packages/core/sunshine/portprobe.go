// 在回环地址上探测 Sunshine 整组端口是否全部空闲
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package sunshine

import (
	"net"
	"strconv"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// probeDialTimeout 是连接已有监听者的探测超时。
const probeDialTimeout = 200 * time.Millisecond

// IsPortSetFree 判断整组 TCP 与 UDP 端口在回环地址上是否全部空闲。
// TCP 额外尝试连接，覆盖其他程序监听通配地址时绑定仍成功的情况。
func IsPortSetFree(portSet ports.PortSet) bool {
	for _, port := range portSet.TCP {
		if !isTCPPortFree(port) {
			return false
		}
	}

	for _, port := range portSet.UDP {
		if !isUDPPortFree(port) {
			return false
		}
	}

	return true
}

// isTCPPortFree 先尝试连接再尝试监听，任何一步成功占用都视为不空闲。
func isTCPPortFree(port int) bool {
	address := net.JoinHostPort(LoopbackHost, strconv.Itoa(port))

	connection, err := net.DialTimeout("tcp", address, probeDialTimeout)

	if err == nil {
		_ = connection.Close()

		return false
	}

	listener, err := net.Listen("tcp", address)

	if err != nil {
		return false
	}

	_ = listener.Close()

	return true
}

// isUDPPortFree 尝试在回环地址上绑定 UDP 端口。
func isUDPPortFree(port int) bool {
	address := net.JoinHostPort(LoopbackHost, strconv.Itoa(port))

	connection, err := net.ListenPacket("udp", address)

	if err != nil {
		return false
	}

	_ = connection.Close()

	return true
}
