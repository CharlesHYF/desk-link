// 按设备 ID 在当前 tailnet 中查找对端，或列出全部对端
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package tailnet

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// ErrInvalidDeviceID 表示设备 ID 为空。
var ErrInvalidDeviceID = errors.New("设备 ID 无效")

// PeerInfo 是一台对端的身份与可达信息，DeviceID 是 Tailscale 的 StableNodeID。
type PeerInfo struct {
	DeviceID string
	Name     string
	DNSName  string
	// Address 是对端第一个 IPv4 tailnet 地址，对端没有 IPv4 地址时为零值。
	Address  netip.Addr
	IsOnline bool
}

// FindPeer 按设备 ID 查找对端，找不到返回 ErrPeerNotFound，deviceID 为空返回 ErrInvalidDeviceID。
func (node *Node) FindPeer(ctx context.Context, deviceID string) (PeerInfo, error) {
	if err := node.validateStarted(); err != nil {
		return PeerInfo{}, err
	}

	deviceID = strings.TrimSpace(deviceID)

	if deviceID == "" {
		return PeerInfo{}, ErrInvalidDeviceID
	}

	status, err := node.backend.GetStatus(ctx, true)

	if err != nil {
		return PeerInfo{}, fmt.Errorf("读取对端状态失败: %w", err)
	}

	for _, peer := range status.Peer {
		if string(peer.ID) != deviceID {
			continue
		}

		return PeerInfo{
			DeviceID: deviceID,
			Name:     pickPeerName(peer),
			DNSName:  strings.TrimSuffix(peer.DNSName, "."),
			Address:  pickPeerIPv4Address(peer.TailscaleIPs),
			IsOnline: peer.Online,
		}, nil
	}

	return PeerInfo{}, fmt.Errorf("设备 %s: %w", deviceID, ErrPeerNotFound)
}

// ListPeers 列出当前 tailnet 中的全部对端，供按 DeskLink 设备 ID 查找对端时逐个询问。
func (node *Node) ListPeers(ctx context.Context) ([]PeerInfo, error) {
	if err := node.validateStarted(); err != nil {
		return nil, err
	}

	status, err := node.backend.GetStatus(ctx, true)

	if err != nil {
		return nil, fmt.Errorf("读取对端状态失败: %w", err)
	}

	peers := make([]PeerInfo, 0, len(status.Peer))

	for _, peer := range status.Peer {
		peers = append(peers, PeerInfo{
			DeviceID: string(peer.ID),
			Name:     pickPeerName(peer),
			DNSName:  strings.TrimSuffix(peer.DNSName, "."),
			Address:  pickPeerIPv4Address(peer.TailscaleIPs),
			IsOnline: peer.Online,
		})
	}

	return peers, nil
}

// pickPeerIPv4Address 返回地址列表中第一个 IPv4 地址，没有时返回零值。
func pickPeerIPv4Address(addresses []netip.Addr) netip.Addr {
	for _, address := range addresses {
		if address.Is4() {
			return address
		}
	}

	return netip.Addr{}
}
