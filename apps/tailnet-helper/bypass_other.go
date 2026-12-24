// 其他系统上 Tailscale 选择的网卡不受代理软件影响，不需要绑定
// 创建日期：2026-12-24
// 修改日期：2026-12-24

//go:build !windows

package main

import "net"

// needsBypass 表示这个系统上代理软件会接管 Tailscale 选择的默认网卡。
const needsBypass = false

// bindToInterface 在这些系统上不会用到。
func bindToInterface(net.PacketConn, string, uint32) error {
	return nil
}
