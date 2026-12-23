// 在内嵌节点的 tailnet 地址上监听端口
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"errors"
	"fmt"
	"net"
)

// ErrListenUnsupported 表示后端不支持在 tailnet 地址上监听。
var ErrListenUnsupported = errors.New("后端不支持在 tailnet 上监听")

// listenBackend 是支持监听的后端可选实现，真实 tsnet 后端实现它，假后端按需实现。
type listenBackend interface {
	Listen(network, address string) (net.Listener, error)
}

// Listen 在节点的 tailnet 地址上监听，address 形如 ":47980"，节点未登录时监听仍可创建。
func (node *Node) Listen(network, address string) (net.Listener, error) {
	if err := node.validateStarted(); err != nil {
		return nil, err
	}

	backend, isSupported := node.backend.(listenBackend)

	if !isSupported {
		return nil, ErrListenUnsupported
	}

	listener, err := backend.Listen(network, address)

	if err != nil {
		return nil, fmt.Errorf("在 tailnet 上监听 %s 失败: %w", address, err)
	}

	return listener, nil
}

func (backend *tsnetBackend) Listen(network, address string) (net.Listener, error) {
	return backend.server.Listen(network, address)
}
