// 在 Tailscale 网络里询问同一账号的其他电脑，互相告知设备公钥和名称
// 创建日期：2026-12-24
// 修改日期：2026-12-24

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"sync"
	"time"
)

// identityPort 是询问和回答使用的 Tailscale 端口。
const identityPort = 47821

// identityTick 是检查有没有设备需要询问的间隔。
const identityTick = 500 * time.Millisecond

const (
	// unknownAskInterval 是还没认出的设备的询问间隔。
	unknownAskInterval = 5 * time.Second
	// knownAskInterval 是已经认出的设备的复查间隔。
	knownAskInterval = time.Minute
)

// deviceIDSize 是设备公钥的长度，传输时使用十六进制。
const deviceIDSize = 32

// maxDeviceNameSize 限制设备名称的字节数，保证一次询问不超过一个数据包。
const maxDeviceNameSize = 200

const (
	identityAsk    = "ask"
	identityAnswer = "answer"
)

// deviceIdentity 是一台电脑的设备公钥和名称。
type deviceIdentity struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
}

// identityMessage 是询问或回答的内容，两者都带发送方的身份。
type identityMessage struct {
	Kind string `json:"kind"`
	deviceIdentity
}

// ownDevice 是同一账号的另一台电脑。
type ownDevice struct {
	isOnline bool
	// identity 在收到回答后才有内容。
	identity deviceIdentity
	nextAsk  time.Time
}

// identityFinder 询问同一账号的电脑，并回答它们的询问。
type identityFinder struct {
	// send 把数据报交给虚拟网卡。
	send func(source netip.AddrPort, target netip.AddrPort, payload []byte)
	// changed 在认出一台新设备后收到通知。
	changed chan struct{}

	mutex       sync.Mutex
	self        deviceIdentity
	selfAddress netip.Addr
	blocked     map[string]bool
	devices     map[netip.Addr]*ownDevice
}

func newIdentityFinder(send func(netip.AddrPort, netip.AddrPort, []byte)) *identityFinder {
	return &identityFinder{
		send:    send,
		changed: make(chan struct{}, 1),
		devices: make(map[netip.Addr]*ownDevice),
	}
}

// setSelf 更新本机身份和不再自动添加的设备。
func (finder *identityFinder) setSelf(self deviceIdentity, blocked []string) {
	finder.mutex.Lock()
	defer finder.mutex.Unlock()

	finder.self = self
	finder.blocked = make(map[string]bool, len(blocked))

	for _, deviceID := range blocked {
		finder.blocked[deviceID] = true
	}

	for _, device := range finder.devices {
		if finder.blocked[device.identity.DeviceID] {
			device.identity = deviceIdentity{}
		}
	}
}

// forget 清除一台设备的身份，稍后重新询问。
func (finder *identityFinder) forget(deviceID string) {
	finder.mutex.Lock()
	defer finder.mutex.Unlock()

	for _, device := range finder.devices {
		if device.identity.DeviceID == deviceID {
			device.identity = deviceIdentity{}
			device.nextAsk = time.Now().Add(unknownAskInterval)
		}
	}
}

// scan 让所有还没认出的设备立即被询问。
func (finder *identityFinder) scan() {
	finder.mutex.Lock()
	defer finder.mutex.Unlock()

	for _, device := range finder.devices {
		if device.identity.DeviceID == "" {
			device.nextAsk = time.Time{}
		}
	}
}

// updateDevices 更新同一账号的电脑，值表示是否在线。
func (finder *identityFinder) updateDevices(selfAddress netip.Addr, online map[netip.Addr]bool) {
	finder.mutex.Lock()
	defer finder.mutex.Unlock()

	finder.selfAddress = selfAddress

	for address := range finder.devices {
		if _, isListed := online[address]; !isListed {
			delete(finder.devices, address)
		}
	}

	for address, isOnline := range online {
		device, isKnown := finder.devices[address]

		if !isKnown {
			device = &ownDevice{}
			finder.devices[address] = device
		}

		if isOnline && !device.isOnline {
			device.nextAsk = time.Time{}
		}

		device.isOnline = isOnline
	}
}

// identityOf 返回一个地址对应的身份，没有认出时为空。
func (finder *identityFinder) identityOf(address netip.Addr) deviceIdentity {
	finder.mutex.Lock()
	defer finder.mutex.Unlock()

	device, isKnown := finder.devices[address]

	if !isKnown {
		return deviceIdentity{}
	}

	return device.identity
}

// run 定时询问，直到 ctx 取消。
func (finder *identityFinder) run(ctx context.Context) {
	ticker := time.NewTicker(identityTick)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			finder.askDue(now)
		}
	}
}

// askDue 询问到了时间的在线设备。
func (finder *identityFinder) askDue(now time.Time) {
	finder.mutex.Lock()
	targets := []netip.Addr{}

	for address, device := range finder.devices {
		if !device.isOnline || now.Before(device.nextAsk) {
			continue
		}

		device.nextAsk = now.Add(unknownAskInterval)
		targets = append(targets, address)
	}

	finder.mutex.Unlock()

	for _, address := range targets {
		finder.sendMessage(address, identityAsk)
	}
}

// receive 处理收到的询问或回答，来源不是同一账号的电脑时忽略。
func (finder *identityFinder) receive(source netip.AddrPort, payload []byte) {
	message := identityMessage{}

	if source.Port() != identityPort || json.Unmarshal(payload, &message) != nil || !isValidIdentity(message.deviceIdentity) {
		return
	}

	finder.mutex.Lock()
	device, isKnown := finder.devices[source.Addr()]

	if !isKnown || finder.blocked[message.DeviceID] || message.DeviceID == finder.self.DeviceID {
		finder.mutex.Unlock()

		return
	}

	isNew := false

	switch message.Kind {
	case identityAsk:
		// 对方刚启动时状态里可能还是离线，收到询问说明它已经在线
		if device.identity.DeviceID == "" {
			device.isOnline = true
			device.nextAsk = time.Time{}
		}
	case identityAnswer:
		isNew = device.identity != message.deviceIdentity
		device.identity = message.deviceIdentity
		device.nextAsk = time.Now().Add(knownAskInterval)
	}

	finder.mutex.Unlock()

	if message.Kind == identityAsk {
		finder.sendMessage(source.Addr(), identityAnswer)
	}

	if isNew {
		select {
		case finder.changed <- struct{}{}:
		default:
		}
	}
}

// sendMessage 发出带本机身份的询问或回答，还不知道本机身份时不发。
func (finder *identityFinder) sendMessage(target netip.Addr, kind string) {
	finder.mutex.Lock()
	self, selfAddress := finder.self, finder.selfAddress
	finder.mutex.Unlock()

	if self.DeviceID == "" || !selfAddress.Is4() {
		return
	}

	payload, err := json.Marshal(identityMessage{
		Kind:           kind,
		deviceIdentity: self,
	})

	if err != nil {
		return
	}

	finder.send(netip.AddrPortFrom(selfAddress, identityPort), netip.AddrPortFrom(target, identityPort), payload)
}

// isValidIdentity 检查设备公钥的格式和名称长度。
func isValidIdentity(identity deviceIdentity) bool {
	content, err := hex.DecodeString(identity.DeviceID)

	return err == nil && len(content) == deviceIDSize && len(identity.DeviceName) <= maxDeviceNameSize
}
