// 代理软件接管默认网卡时，让 Tailscale 的 UDP 端口改用主程序指定的真实网卡
// 创建日期：2026-12-24
// 修改日期：2026-12-24

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"reflect"
	"sync"

	"tailscale.com/net/netns"
	"tailscale.com/types/nettype"
	"tailscale.com/wgengine/magicsock"
)

// listenerField 是 magicsock 里用来替换监听方式的字段。它没有公开的设置方法，升级 Tailscale 后由测试检查是否还在。
const listenerField = "testOnlyPacketListener"

// errListenerChanged 表示当前的 Tailscale 版本不能替换监听方式。
var errListenerChanged = errors.New("Tailscale 的监听字段已经改变")

// realInterfaces 是要改用的网卡编号，0 表示按 Tailscale 原来的方式选择。
type realInterfaces struct {
	IPv4 uint32 `json:"ipv4"`
	IPv6 uint32 `json:"ipv6"`
}

// bindFunc 把已经打开的端口绑定到指定网卡。
type bindFunc func(connection net.PacketConn, network string, index uint32) error

// realListener 先按 Tailscale 原来的方式打开端口，需要时再改用指定网卡。
type realListener struct {
	next nettype.PacketListener
	bind bindFunc

	mutex   sync.Mutex
	current realInterfaces
}

// set 更新要使用的网卡，返回是否有变化。
func (listener *realListener) set(interfaces realInterfaces) bool {
	listener.mutex.Lock()
	defer listener.mutex.Unlock()

	hasChanged := listener.current != interfaces
	listener.current = interfaces

	return hasChanged
}

// indexFor 返回一种网络要使用的网卡编号。
func (listener *realListener) indexFor(network string) uint32 {
	listener.mutex.Lock()
	defer listener.mutex.Unlock()

	switch network {
	case "udp4":
		return listener.current.IPv4
	case "udp6":
		return listener.current.IPv6
	default:
		return 0
	}
}

// ListenPacket 实现 nettype.PacketListener。绑定网卡失败时仍然使用原来的端口，不影响连接。
func (listener *realListener) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	connection, err := listener.next.ListenPacket(ctx, network, address)

	if err != nil {
		return nil, fmt.Errorf("打开 %s 端口失败: %w", network, err)
	}

	index := listener.indexFor(network)

	if index == 0 {
		return connection, nil
	}

	if err := listener.bind(connection, network, index); err != nil {
		log.Printf("[ERROR] %s 端口改用真实网卡失败: %v", network, err)
	}

	return connection, nil
}

// replaceListener 让 magicsock 以后用 listener 打开端口。
func replaceListener(connection *magicsock.Conn, listener nettype.PacketListener) error {
	field := reflect.ValueOf(connection).Elem().FieldByName(listenerField)

	if !field.IsValid() || field.Type() != reflect.TypeFor[nettype.PacketListener]() {
		return errListenerChanged
	}

	*(*nettype.PacketListener)(field.Addr().UnsafePointer()) = listener

	return nil
}

// prepareBypass 在节点刚启动时替换监听方式，之后只需要更新网卡编号。
func (node *tailnetNode) prepareBypass() error {
	monitor, hasMonitor := node.server.Sys().NetMon.GetOK()
	connection, hasConnection := node.server.Sys().MagicSock.GetOK()

	if !hasMonitor || !hasConnection {
		return errListenerChanged
	}

	listener := &realListener{
		next: netns.Listener(log.Printf, monitor),
		bind: bindToInterface,
	}

	if err := replaceListener(connection, listener); err != nil {
		return err
	}

	node.listener = listener

	return nil
}

// useInterfaces 更新要使用的网卡，有变化时重新打开端口。
func (node *tailnetNode) useInterfaces(interfaces realInterfaces) {
	if node.listener == nil || !node.listener.set(interfaces) {
		return
	}

	node.server.Sys().MagicSock.Get().Rebind()
}
