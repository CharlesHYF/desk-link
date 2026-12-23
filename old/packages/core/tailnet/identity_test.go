// WhoIs 同账号核验的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/views"
)

const testRemoteAddr = "100.64.0.2:51820"

func newIdentityBackend(selfUserID tailcfg.UserID) *fakeBackend {
	backend := newFakeBackend()
	backend.status = &ipnstate.Status{
		BackendState: "Running",
		Self:         &ipnstate.PeerStatus{UserID: selfUserID},
	}

	return backend
}

func newWhoIsResponse(userID tailcfg.UserID) *apitype.WhoIsResponse {
	return &apitype.WhoIsResponse{
		Node: &tailcfg.Node{
			User:         userID,
			ComputedName: "office-pc",
		},
		UserProfile: &tailcfg.UserProfile{
			ID:          userID,
			LoginName:   "alice@example.com",
			DisplayName: "Alice",
		},
	}
}

func TestVerifySameAccountAcceptsSameUser(t *testing.T) {
	backend := newIdentityBackend(7)
	backend.whoIsResponse = newWhoIsResponse(7)
	node := newStartedNode(t, backend)

	identity, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

	require.NoError(t, err)
	assert.Equal(t, PeerIdentity{
		UserID:      7,
		LoginName:   "alice@example.com",
		DisplayName: "Alice",
		NodeName:    "office-pc",
	}, identity)
	assert.Equal(t, []string{testRemoteAddr}, backend.whoIsAddrs)
}

func TestVerifySameAccountRejectsDifferentUser(t *testing.T) {
	backend := newIdentityBackend(7)
	backend.whoIsResponse = newWhoIsResponse(8)
	node := newStartedNode(t, backend)

	_, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

	assert.ErrorIs(t, err, ErrNotSameAccount)
}

func TestVerifySameAccountRejectsTaggedPeer(t *testing.T) {
	backend := newIdentityBackend(7)
	backend.whoIsResponse = newWhoIsResponse(7)
	backend.whoIsResponse.Node.Tags = []string{"tag:server"}
	node := newStartedNode(t, backend)

	_, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

	assert.ErrorIs(t, err, ErrNotSameAccount)
}

func TestVerifySameAccountRejectsSharedInPeer(t *testing.T) {
	backend := newIdentityBackend(7)
	backend.whoIsResponse = newWhoIsResponse(7)
	backend.whoIsResponse.Node.Sharer = 9
	node := newStartedNode(t, backend)

	_, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

	assert.ErrorIs(t, err, ErrNotSameAccount)
}

func TestVerifySameAccountRejectsIncompleteResponse(t *testing.T) {
	cases := map[string]*apitype.WhoIsResponse{
		"响应为空":   nil,
		"缺少节点":   {UserProfile: &tailcfg.UserProfile{ID: 7}},
		"缺少用户资料": {Node: &tailcfg.Node{User: 7}},
	}

	for name, response := range cases {
		t.Run(name, func(t *testing.T) {
			backend := newIdentityBackend(7)
			backend.whoIsResponse = response
			node := newStartedNode(t, backend)

			_, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

			assert.ErrorIs(t, err, ErrNotSameAccount)
		})
	}
}

func TestVerifySameAccountRejectsTaggedLocalNode(t *testing.T) {
	backend := newIdentityBackend(7)
	tags := views.SliceOf([]string{"tag:server"})
	backend.status.Self.Tags = &tags
	backend.whoIsResponse = newWhoIsResponse(7)
	node := newStartedNode(t, backend)

	_, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

	assert.ErrorIs(t, err, ErrNotSameAccount)
	assert.Empty(t, backend.whoIsAddrs)
}

func TestVerifySameAccountRequiresLogin(t *testing.T) {
	cases := map[string]*ipnstate.Status{
		"没有 Self":  {BackendState: "NeedsLogin"},
		"用户 ID 为零": {BackendState: "Running", Self: &ipnstate.PeerStatus{}},
	}

	for name, status := range cases {
		t.Run(name, func(t *testing.T) {
			backend := newFakeBackend()
			backend.status = status
			node := newStartedNode(t, backend)

			_, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

			assert.ErrorIs(t, err, ErrNotLoggedIn)
			assert.Empty(t, backend.whoIsAddrs)
		})
	}
}

func TestVerifySameAccountPropagatesPeerNotFound(t *testing.T) {
	backend := newIdentityBackend(7)
	backend.whoIsErr = ErrPeerNotFound
	node := newStartedNode(t, backend)

	_, err := node.VerifySameAccount(context.Background(), "203.0.113.5:443")

	require.ErrorIs(t, err, ErrPeerNotFound)
	assert.NotErrorIs(t, err, ErrNotSameAccount)
}

func TestVerifySameAccountReturnsStatusError(t *testing.T) {
	backend := newIdentityBackend(7)
	backend.statusErr = errors.New("LocalAPI 不可用")
	node := newStartedNode(t, backend)

	_, err := node.VerifySameAccount(context.Background(), testRemoteAddr)

	assert.ErrorIs(t, err, backend.statusErr)
}
