// 在 Windows 上把已经打开的 UDP 端口绑定到指定网卡
// 创建日期：2026-12-24
// 修改日期：2026-12-24

package main

import (
	"errors"
	"fmt"
	"math/bits"
	"net"
	"syscall"

	"golang.org/x/sys/windows"
)

// needsBypass 表示这个系统上代理软件会接管 Tailscale 选择的默认网卡。
const needsBypass = true

// unicastInterfaceOption 是 IP_UNICAST_IF 和 IPV6_UNICAST_IF 的编号，两者相同。
const unicastInterfaceOption = 31

// errNotSocket 表示端口不是系统套接字，无法绑定网卡。
var errNotSocket = errors.New("不是系统套接字")

// bindToInterface 指定端口发送数据时使用的网卡。
func bindToInterface(connection net.PacketConn, network string, index uint32) error {
	socket, isSocket := connection.(syscall.Conn)

	if !isSocket {
		return errNotSocket
	}

	raw, err := socket.SyscallConn()

	if err != nil {
		return fmt.Errorf("读取套接字失败: %w", err)
	}

	// IPv4 的网卡编号按网络字节序传入，IPv6 按本机字节序传入
	level, value := windows.IPPROTO_IP, bits.ReverseBytes32(index)

	if network == "udp6" {
		level, value = windows.IPPROTO_IPV6, index
	}

	var optionError error
	err = raw.Control(func(handle uintptr) {
		optionError = windows.SetsockoptInt(windows.Handle(handle), level, unicastInterfaceOption, int(int32(value)))
	})

	return errors.Join(err, optionError)
}
