// 在内嵌节点的 tailnet 上拨号与监听 UDP 端口
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package tailnet

import (
	"context"
	"errors"
	"fmt"
	"net"
)

// ErrDialUnsupported 表示后端不支持在 tailnet 上拨号。
var ErrDialUnsupported = errors.New("后端不支持在 tailnet 上拨号")

// dialBackend 是支持拨号的后端可选实现，真实 tsnet 后端实现它，假后端按需实现。
type dialBackend interface {
	Dial(ctx context.Context, network, address string) (net.Conn, error)
}

// listenPacketBackend 是支持监听 UDP 的后端可选实现，真实 tsnet 后端实现它，假后端按需实现。
type listenPacketBackend interface {
	ListenPacket(network, address string) (net.PacketConn, error)
}

// Dial 经 tailnet 连接对端，address 形如 "100.64.0.2:47989"，节点未启动时返回 ErrNotStarted。
func (node *Node) Dial(ctx context.Context, network string, address string) (net.Conn, error) {
	if err := node.validateStarted(); err != nil {
		return nil, err
	}

	backend, isSupported := node.backend.(dialBackend)

	if !isSupported {
		return nil, ErrDialUnsupported
	}

	conn, err := backend.Dial(ctx, network, address)

	if err != nil {
		return nil, fmt.Errorf("经 tailnet 连接 %s 失败: %w", address, err)
	}

	return conn, nil
}

// ListenPacket 在节点的 tailnet 地址上监听 UDP，address 形如 ":47998"，节点未启动时返回 ErrNotStarted。
func (node *Node) ListenPacket(network string, address string) (net.PacketConn, error) {
	if err := node.validateStarted(); err != nil {
		return nil, err
	}

	backend, isSupported := node.backend.(listenPacketBackend)

	if !isSupported {
		return nil, ErrListenUnsupported
	}

	packetConn, err := backend.ListenPacket(network, address)

	if err != nil {
		return nil, fmt.Errorf("在 tailnet 上监听 UDP %s 失败: %w", address, err)
	}

	return packetConn, nil
}

func (backend *tsnetBackend) Dial(ctx context.Context, network, address string) (net.Conn, error) {
	return backend.server.Dial(ctx, network, address)
}

func (backend *tsnetBackend) ListenPacket(network, address string) (net.PacketConn, error) {
	return backend.server.ListenPacket(network, address)
}
