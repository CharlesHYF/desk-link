// 给 tsnet 使用的虚拟网卡，只收发 IPv4 上的 UDP 数据报，不经过 gVisor 网络栈
// 创建日期：2026-12-23
// 修改日期：2026-12-23

package main

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"

	"github.com/tailscale/wireguard-go/tun"
	"tailscale.com/net/packet"
	"tailscale.com/types/ipproto"
)

// deviceMTU 与 Tailscale 默认值一致，保证经过任何网络都不需要分片。
const deviceMTU = 1280

// deviceBatchSize 是一次读写最多处理的数据包数。
const deviceBatchSize = 128

// outboundQueueSize 是等待加密发送的数据包上限，可容纳一个约 5 MB 的关键帧。
const outboundQueueSize = 4096

const (
	ipv4HeaderSize = 20
	udpHeaderSize  = 8
	// maxPayloadSize 是一个 Tailscale 数据包能放下的 UDP 内容长度。
	maxPayloadSize = deviceMTU - ipv4HeaderSize - udpHeaderSize
	// fragmentMask 覆盖 IPv4 头里的后续分片标志和分片偏移。
	fragmentMask = 0x3fff
)

// datagramReceiver 处理从 Tailscale 网络收到的一个 UDP 数据报，payload 只在调用期间有效。
type datagramReceiver func(source netip.AddrPort, localPort uint16, payload []byte)

// udpDevice 实现 tun.Device，写入方向是收到的数据包，读取方向是要发出的数据包。
type udpDevice struct {
	receive     datagramReceiver
	outbound    chan *outboundPacket
	events      chan tun.Event
	closeSignal chan struct{}
	closeOnce   sync.Once
	packetPool  sync.Pool
	// droppedCount 是因队列已满丢弃的数据包数。
	droppedCount atomic.Uint64
}

// outboundPacket 是一个等待发送的完整 IP 数据包。
type outboundPacket struct {
	content [deviceMTU]byte
	size    int
}

// newUDPDevice 创建虚拟网卡，收到的数据报交给 receive。
func newUDPDevice(receive datagramReceiver) *udpDevice {
	device := &udpDevice{
		receive:     receive,
		outbound:    make(chan *outboundPacket, outboundQueueSize),
		events:      make(chan tun.Event, 1),
		closeSignal: make(chan struct{}),
	}
	device.packetPool.New = func() any {
		return new(outboundPacket)
	}
	device.events <- tun.EventUp

	return device
}

// sendDatagram 组装 IP 数据包并放入发送队列，超过 Tailscale 单包上限或队列已满时丢弃。
func (device *udpDevice) sendDatagram(source netip.AddrPort, target netip.AddrPort, payload []byte) {
	if len(payload) > maxPayloadSize {
		return
	}

	header := packet.UDP4Header{
		IP4Header: packet.IP4Header{
			IPProto: ipproto.UDP,
			Src:     source.Addr(),
			Dst:     target.Addr(),
		},
		SrcPort: source.Port(),
		DstPort: target.Port(),
	}
	queued := device.packetPool.Get().(*outboundPacket)
	queued.size = header.Len() + len(payload)
	copy(queued.content[header.Len():], payload)

	if err := header.Marshal(queued.content[:queued.size]); err != nil {
		device.packetPool.Put(queued)

		return
	}

	select {
	case device.outbound <- queued:
	default:
		device.droppedCount.Add(1)
		device.packetPool.Put(queued)
	}
}

// Read 等待至少一个要发出的数据包，并一次取走已经排队的多个。
func (device *udpDevice) Read(buffers [][]byte, sizes []int, offset int) (int, error) {
	var queued *outboundPacket

	select {
	case <-device.closeSignal:
		return 0, os.ErrClosed
	case queued = <-device.outbound:
	}

	count := 0

	for {
		sizes[count] = copy(buffers[count][offset:], queued.content[:queued.size])
		device.packetPool.Put(queued)
		count++

		if count == len(buffers) {
			return count, nil
		}

		select {
		case queued = <-device.outbound:
		default:
			return count, nil
		}
	}
}

// Write 处理从 Tailscale 网络收到的数据包，不是 UDP 的一律忽略。
func (device *udpDevice) Write(buffers [][]byte, offset int) (int, error) {
	for _, buffer := range buffers {
		source, localPort, payload, err := parseUDP4(buffer[offset:])

		if err != nil {
			continue
		}

		device.receive(source, localPort, payload)
	}

	return len(buffers), nil
}

// errNotUDP4 表示数据包不是完整的 IPv4 UDP 数据报。
var errNotUDP4 = errors.New("不是完整的 IPv4 UDP 数据报")

// parseUDP4 取出来源地址、目标端口和内容，分片的数据包不处理。
func parseUDP4(content []byte) (netip.AddrPort, uint16, []byte, error) {
	if len(content) < ipv4HeaderSize+udpHeaderSize || content[0]>>4 != 4 || content[9] != byte(ipproto.UDP) {
		return netip.AddrPort{}, 0, nil, errNotUDP4
	}

	headerSize := int(content[0]&0x0f) * 4
	totalSize := int(binary.BigEndian.Uint16(content[2:4]))
	isFragment := binary.BigEndian.Uint16(content[6:8])&fragmentMask != 0

	if isFragment || headerSize < ipv4HeaderSize || totalSize > len(content) || totalSize < headerSize+udpHeaderSize {
		return netip.AddrPort{}, 0, nil, errNotUDP4
	}

	datagram := content[headerSize:totalSize]
	datagramSize := int(binary.BigEndian.Uint16(datagram[4:6]))

	if datagramSize < udpHeaderSize || datagramSize > len(datagram) {
		return netip.AddrPort{}, 0, nil, errNotUDP4
	}

	source := netip.AddrPortFrom(
		netip.AddrFrom4([4]byte(content[12:16])),
		binary.BigEndian.Uint16(datagram[0:2]),
	)

	return source, binary.BigEndian.Uint16(datagram[2:4]), datagram[udpHeaderSize:datagramSize], nil
}

// File 返回 nil，虚拟网卡没有对应的系统文件。
func (device *udpDevice) File() *os.File {
	return nil
}

// MTU 返回数据包上限。
func (device *udpDevice) MTU() (int, error) {
	return deviceMTU, nil
}

// Name 返回只用于日志的网卡名称。
func (device *udpDevice) Name() (string, error) {
	return "desklink", nil
}

// Events 返回网卡状态通知。
func (device *udpDevice) Events() <-chan tun.Event {
	return device.events
}

// BatchSize 返回一次读写的数据包数上限。
func (device *udpDevice) BatchSize() int {
	return deviceBatchSize
}

// Close 停止读取，重复调用无副作用。
func (device *udpDevice) Close() error {
	device.closeOnce.Do(func() {
		close(device.closeSignal)
		close(device.events)
	})

	return nil
}
