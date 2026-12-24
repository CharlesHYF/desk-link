// 检查 UDP 端口改用真实网卡的命令和重新打开端口
// 创建日期：2026-12-24
// 修改日期：2026-12-24

package main

import (
	"encoding/json"
	"errors"
	"net"
	"slices"
	"testing"

	"tailscale.com/types/nettype"
	"tailscale.com/wgengine/magicsock"
)

// boundPort 是一次绑定网卡的记录。
type boundPort struct {
	network string
	index   uint32
}

// openPort 用 listener 打开一个端口，测试结束时关闭。
func openPort(t *testing.T, listener *realListener, network, address string) {
	t.Helper()
	connection, err := listener.ListenPacket(t.Context(), network, address)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = connection.Close()
	})
}

func TestPortsUseTheGivenInterfaces(t *testing.T) {
	var bound []boundPort
	listener := &realListener{
		next: nettype.Std{},
		bind: func(_ net.PacketConn, network string, index uint32) error {
			bound = append(bound, boundPort{network: network, index: index})

			return errors.New("失败也要能继续使用端口")
		},
	}
	openPort(t, listener, "udp4", "127.0.0.1:0")

	if len(bound) != 0 {
		t.Fatalf("没有指定网卡时不应该绑定: %v", bound)
	}

	if !listener.set(realInterfaces{IPv4: 8}) || listener.set(realInterfaces{IPv4: 8}) {
		t.Fatal("只有内容变化时才需要重新打开端口")
	}

	openPort(t, listener, "udp4", "127.0.0.1:0")
	openPort(t, listener, "udp6", "[::1]:0")

	if expected := []boundPort{{network: "udp4", index: 8}}; !slices.Equal(bound, expected) {
		t.Fatalf("绑定的网卡不对: %v", bound)
	}
}

func TestThisTailscaleVersionAcceptsTheListener(t *testing.T) {
	if err := replaceListener(&magicsock.Conn{}, &realListener{}); err != nil {
		t.Fatal(err)
	}
}

func TestInterfaceCommandIsParsed(t *testing.T) {
	received := command{}
	err := json.Unmarshal([]byte(`{"command":"interfaces","ipv4":8,"ipv6":9}`), &received)

	if err != nil || received.Name != "interfaces" || received.realInterfaces != (realInterfaces{IPv4: 8, IPv6: 9}) {
		t.Fatalf("解析结果不对: %+v, %v", received, err)
	}
}
