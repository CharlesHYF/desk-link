// FindPeer 与 ListPeers 方法的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package tailnet

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func TestFindPeerReturnsOnlinePeer(t *testing.T) {
	node := newStartedNode(t, newPeerBackend())

	peer, err := node.FindPeer(context.Background(), "nOffice1CNTRL")

	require.NoError(t, err)
	assert.Equal(t, PeerInfo{
		DeviceID: "nOffice1CNTRL",
		Name:     "office-pc",
		DNSName:  "office-pc.tail1234.ts.net",
		Address:  directAddress,
		IsOnline: true,
	}, peer)
}

func TestFindPeerMarksOfflinePeer(t *testing.T) {
	node := newStartedNode(t, newPeerBackend())

	peer, err := node.FindPeer(context.Background(), "nPhone1CNTRL")

	require.NoError(t, err)
	assert.False(t, peer.IsOnline)
	assert.Equal(t, "old-phone", peer.Name)
}

func TestFindPeerReturnsNotFoundForUnknownID(t *testing.T) {
	node := newStartedNode(t, newPeerBackend())

	_, err := node.FindPeer(context.Background(), "nMissingCNTRL")

	assert.ErrorIs(t, err, ErrPeerNotFound)
}

func TestFindPeerRejectsEmptyID(t *testing.T) {
	backend := newPeerBackend()
	node := newStartedNode(t, backend)

	for _, deviceID := range []string{"", "   "} {
		_, err := node.FindPeer(context.Background(), deviceID)

		assert.ErrorIs(t, err, ErrInvalidDeviceID)
	}
}

func TestFindPeerPicksFirstIPv4Address(t *testing.T) {
	backend := newFakeBackend()
	backend.status = &ipnstate.Status{
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): {
				ID:       "nDual1CNTRL",
				HostName: "dual-stack",
				DNSName:  "dual-stack.tail1234.ts.net.",
				TailscaleIPs: []netip.Addr{
					netip.MustParseAddr("fd7a:115c:a1e0::1"),
					netip.MustParseAddr("100.64.0.9"),
					netip.MustParseAddr("100.64.0.10"),
				},
				Online: true,
			},
			key.NewNode().Public(): {
				ID:           "nOnlyV6CNTRL",
				HostName:     "only-v6",
				TailscaleIPs: []netip.Addr{netip.MustParseAddr("fd7a:115c:a1e0::2")},
				Online:       true,
			},
		},
	}
	node := newStartedNode(t, backend)

	dual, err := node.FindPeer(context.Background(), "nDual1CNTRL")
	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("100.64.0.9"), dual.Address)

	onlyV6, err := node.FindPeer(context.Background(), "nOnlyV6CNTRL")
	require.NoError(t, err)
	assert.False(t, onlyV6.Address.IsValid())
}

func TestFindPeerDoesNotMatchSelf(t *testing.T) {
	backend := newPeerBackend()
	backend.status.Self = &ipnstate.PeerStatus{ID: "nSelf123CNTRL"}
	node := newStartedNode(t, backend)

	_, err := node.FindPeer(context.Background(), "nSelf123CNTRL")

	assert.ErrorIs(t, err, ErrPeerNotFound)
}

func TestFindPeerWrapsStatusError(t *testing.T) {
	backend := newPeerBackend()
	backend.statusErr = errors.New("LocalAPI 不可用")
	node := newStartedNode(t, backend)

	_, err := node.FindPeer(context.Background(), "nOffice1CNTRL")

	assert.ErrorIs(t, err, backend.statusErr)
}

func TestListPeersReturnsAllPeers(t *testing.T) {
	node := newStartedNode(t, newPeerBackend())

	peers, err := node.ListPeers(context.Background())

	require.NoError(t, err)

	names := make(map[string]bool)

	for _, peer := range peers {
		names[peer.DeviceID] = peer.IsOnline
	}

	assert.Equal(t, map[string]bool{"nOffice1CNTRL": true, "nLaptop1CNTRL": true, "nPhone1CNTRL": false}, names)
}
