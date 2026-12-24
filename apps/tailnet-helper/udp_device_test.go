// 检查虚拟网卡组装、解析和排队数据包的行为
// 创建日期：2026-12-23
// 修改日期：2026-12-23

package main

import (
	"net/netip"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	testSource = netip.MustParseAddrPort("100.64.0.1:47820")
	testTarget = netip.MustParseAddrPort("100.64.0.2:50000")
)

// readPacket 从虚拟网卡取出一个数据包。
func readPacket(t *testing.T, device *udpDevice) []byte {
	t.Helper()

	buffers := [][]byte{make([]byte, deviceMTU)}
	sizes := []int{0}
	count, err := device.Read(buffers, sizes, 0)
	require.NoError(t, err)
	require.Equal(t, 1, count)

	return buffers[0][:sizes[0]]
}

func TestSentDatagramIsParsedBack(t *testing.T) {
	device := newUDPDevice(nil)
	payload := []byte("screen data")
	device.sendDatagram(testSource, testTarget, payload)

	source, port, received, err := parseUDP4(readPacket(t, device))

	require.NoError(t, err)
	require.Equal(t, testSource, source)
	require.Equal(t, testTarget.Port(), port)
	require.Equal(t, payload, received)
}

func TestOversizedDatagramIsDropped(t *testing.T) {
	device := newUDPDevice(nil)
	device.sendDatagram(testSource, testTarget, make([]byte, maxPayloadSize+1))
	require.Empty(t, device.outbound)

	device.sendDatagram(testSource, testTarget, make([]byte, maxPayloadSize))
	require.Len(t, device.outbound, 1)
	require.Len(t, readPacket(t, device), deviceMTU)
}

func TestFullQueueDropsNewDatagrams(t *testing.T) {
	device := newUDPDevice(nil)

	for range outboundQueueSize + 3 {
		device.sendDatagram(testSource, testTarget, []byte{1})
	}

	require.Len(t, device.outbound, outboundQueueSize)
	require.Equal(t, uint64(3), device.droppedCount.Load())
}

func TestReadReturnsAllQueuedPackets(t *testing.T) {
	device := newUDPDevice(nil)

	for index := range 3 {
		device.sendDatagram(testSource, testTarget, []byte{byte(index)})
	}

	buffers := [][]byte{make([]byte, deviceMTU), make([]byte, deviceMTU), make([]byte, deviceMTU), make([]byte, deviceMTU)}
	sizes := make([]int, len(buffers))
	count, err := device.Read(buffers, sizes, 0)

	require.NoError(t, err)
	require.Equal(t, 3, count)
	require.Equal(t, byte(2), buffers[2][sizes[2]-1])
}

func TestReadStopsAfterClose(t *testing.T) {
	device := newUDPDevice(nil)
	require.NoError(t, device.Close())
	require.NoError(t, device.Close())

	_, err := device.Read([][]byte{make([]byte, deviceMTU)}, []int{0}, 0)
	require.ErrorIs(t, err, os.ErrClosed)
}

func TestInvalidPacketsAreIgnored(t *testing.T) {
	device := newUDPDevice(nil)
	device.sendDatagram(testSource, testTarget, []byte("payload"))
	valid := readPacket(t, device)

	cases := map[string]func(content []byte) []byte{
		"空数据":  func([]byte) []byte { return nil },
		"长度不足": func(content []byte) []byte { return content[:20] },
		"IPv6": func(content []byte) []byte {
			content[0] = 0x65

			return content
		},
		"TCP": func(content []byte) []byte {
			content[9] = 6

			return content
		},
		"分片": func(content []byte) []byte {
			content[6] = 0x20

			return content
		},
		"声明的总长度超过实际": func(content []byte) []byte {
			content[2] = 0x40

			return content
		},
		"声明的 UDP 长度超过实际": func(content []byte) []byte {
			content[24] = 0x40

			return content
		},
		"头长度过小": func(content []byte) []byte {
			content[0] = 0x41

			return content
		},
	}

	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			content := change(append([]byte(nil), valid...))
			_, _, _, err := parseUDP4(content)
			require.ErrorIs(t, err, errNotUDP4)
		})
	}
}
