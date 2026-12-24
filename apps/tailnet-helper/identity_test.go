// 检查同一账号的电脑互相询问身份，以及不回答的几种情况
// 创建日期：2026-12-24
// 修改日期：2026-12-24

package main

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/views"
)

var (
	testFirst  = deviceIdentity{DeviceID: strings.Repeat("a1", deviceIDSize), DeviceName: "书房"}
	testSecond = deviceIdentity{DeviceID: strings.Repeat("b2", deviceIDSize), DeviceName: "客厅"}

	firstAddress  = netip.MustParseAddr("100.64.0.1")
	secondAddress = netip.MustParseAddr("100.64.0.2")
	otherAddress  = netip.MustParseAddr("100.64.0.9")
)

// connectFinders 创建两台互相可见的电脑，发出的数据报直接交给对方。
func connectFinders() (*identityFinder, *identityFinder) {
	var first, second *identityFinder

	first = newIdentityFinder(func(source netip.AddrPort, _ netip.AddrPort, payload []byte) {
		second.receive(source, payload)
	})
	second = newIdentityFinder(func(source netip.AddrPort, _ netip.AddrPort, payload []byte) {
		first.receive(source, payload)
	})
	first.setSelf(testFirst, nil)
	second.setSelf(testSecond, nil)
	first.updateDevices(firstAddress, map[netip.Addr]bool{secondAddress: true})
	second.updateDevices(secondAddress, map[netip.Addr]bool{firstAddress: true})

	return first, second
}

func TestOwnDevicesFindEachOther(t *testing.T) {
	first, second := connectFinders()

	first.askDue(time.Now())
	require.Equal(t, testSecond, first.identityOf(secondAddress))
	require.Empty(t, second.identityOf(firstAddress).DeviceID, "只有收到回答才算认出")

	second.askDue(time.Now())
	require.Equal(t, testFirst, second.identityOf(firstAddress))
}

func TestBlockedDeviceGetsNoAnswer(t *testing.T) {
	first, second := connectFinders()
	first.askDue(time.Now())
	second.askDue(time.Now())

	first.setSelf(testFirst, []string{testSecond.DeviceID})
	second.forget(testFirst.DeviceID)
	require.Empty(t, first.identityOf(secondAddress).DeviceID)

	later := time.Now().Add(2 * knownAskInterval)
	first.askDue(later)
	second.askDue(later)
	require.Empty(t, first.identityOf(secondAddress).DeviceID)
	require.Empty(t, second.identityOf(firstAddress).DeviceID)

	first.setSelf(testFirst, nil)
	second.askDue(later.Add(knownAskInterval))
	require.Equal(t, testFirst, second.identityOf(firstAddress))
}

func TestStrangersAreIgnored(t *testing.T) {
	sentCount := 0
	finder := newIdentityFinder(func(netip.AddrPort, netip.AddrPort, []byte) {
		sentCount++
	})
	finder.setSelf(testFirst, nil)
	finder.updateDevices(firstAddress, map[netip.Addr]bool{secondAddress: true})
	ask, err := json.Marshal(identityMessage{Kind: identityAsk, deviceIdentity: testSecond})
	require.NoError(t, err)

	finder.receive(netip.AddrPortFrom(otherAddress, identityPort), ask)
	finder.receive(netip.AddrPortFrom(secondAddress, 50000), ask)
	finder.receive(netip.AddrPortFrom(secondAddress, identityPort), []byte(`{"kind":"ask","device_id":"zz"}`))
	require.Zero(t, sentCount)

	finder.receive(netip.AddrPortFrom(secondAddress, identityPort), ask)
	require.Equal(t, 1, sentCount)
}

func TestAskingSlowsDownAfterAnAnswer(t *testing.T) {
	first, second := connectFinders()
	answerCount := 0
	answer := second.send
	second.send = func(source netip.AddrPort, target netip.AddrPort, payload []byte) {
		answerCount++
		answer(source, target, payload)
	}
	now := time.Now()

	first.askDue(now)
	first.askDue(now.Add(unknownAskInterval))
	require.Equal(t, 1, answerCount)

	first.askDue(now.Add(knownAskInterval + time.Second))
	require.Equal(t, 2, answerCount)

	first.updateDevices(firstAddress, map[netip.Addr]bool{secondAddress: false})
	first.askDue(now.Add(3 * knownAskInterval))
	require.Equal(t, 2, answerCount, "离线的设备不询问")
}

func TestOnlyDesklinkComputersOfThisAccountCount(t *testing.T) {
	tags := views.SliceOf([]string{"tag:server"})
	self := &ipnstate.PeerStatus{UserID: 1}

	require.True(t, isOwnDevice(self, &ipnstate.PeerStatus{UserID: 1, HostName: "desklink-客厅"}))
	require.False(t, isOwnDevice(self, &ipnstate.PeerStatus{UserID: 1, HostName: "phone"}))
	require.False(t, isOwnDevice(self, &ipnstate.PeerStatus{UserID: 2, HostName: "desklink-a"}))
	require.False(t, isOwnDevice(self, &ipnstate.PeerStatus{UserID: 1, HostName: "desklink-a", ShareeNode: true}))
	require.False(t, isOwnDevice(self, &ipnstate.PeerStatus{UserID: 1, HostName: "desklink-a", Tags: &tags}))
}
