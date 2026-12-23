// 链路类型判定、区域名与延迟中位数的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"tailscale.com/ipn/ipnstate"
)

var testLastWrite = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

func TestClassifyLinkFromPeerStatus(t *testing.T) {
	cases := []struct {
		name string
		peer ipnstate.PeerStatus
		want LinkInfo
	}{
		{
			name: "对端离线",
			peer: ipnstate.PeerStatus{Online: false, CurAddr: "1.2.3.4:41641", Relay: "hkg"},
			want: LinkInfo{Kind: LinkKindOffline},
		},
		{
			name: "CurAddr 非空判定为直连",
			peer: ipnstate.PeerStatus{Online: true, CurAddr: "1.2.3.4:41641", Relay: "hkg", LastWrite: testLastWrite},
			want: LinkInfo{Kind: LinkKindDirect, Endpoint: "1.2.3.4:41641"},
		},
		{
			name: "CurAddr 为空且有发包记录判定为中继",
			peer: ipnstate.PeerStatus{Online: true, Relay: "hkg", LastWrite: testLastWrite},
			want: LinkInfo{Kind: LinkKindRelay, RegionCode: "hkg", RegionName: "香港"},
		},
		{
			name: "没有发包记录时 Relay 只是归属区域，判定为未知",
			peer: ipnstate.PeerStatus{Online: true, Relay: "hkg"},
			want: LinkInfo{Kind: LinkKindUnknown},
		},
		{
			name: "对端中继",
			peer: ipnstate.PeerStatus{Online: true, PeerRelay: "10.0.0.1:3478:vni:7", Relay: "hkg", LastWrite: testLastWrite},
			want: LinkInfo{Kind: LinkKindPeerRelay},
		},
		{
			name: "没有任何路径信息",
			peer: ipnstate.PeerStatus{Online: true, LastWrite: testLastWrite},
			want: LinkInfo{Kind: LinkKindUnknown},
		},
		{
			name: "未收录的区域显示大写代码",
			peer: ipnstate.PeerStatus{Online: true, Relay: "xyz", LastWrite: testLastWrite},
			want: LinkInfo{Kind: LinkKindRelay, RegionCode: "xyz", RegionName: "XYZ"},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, ClassifyLink(testCase.peer, nil))
		})
	}
}

func TestClassifyLinkPrefersSuccessfulPing(t *testing.T) {
	relayedPeer := ipnstate.PeerStatus{Online: true, Relay: "hkg", LastWrite: testLastWrite}
	directPeer := ipnstate.PeerStatus{Online: true, CurAddr: "1.2.3.4:41641", Relay: "hkg", LastWrite: testLastWrite}

	cases := []struct {
		name string
		peer ipnstate.PeerStatus
		ping *ipnstate.PingResult
		want LinkInfo
	}{
		{
			name: "状态显示中继但 ping 走直连",
			peer: relayedPeer,
			ping: &ipnstate.PingResult{Endpoint: "5.6.7.8:41641"},
			want: LinkInfo{Kind: LinkKindDirect, Endpoint: "5.6.7.8:41641"},
		},
		{
			name: "状态显示直连但 ping 走中继",
			peer: directPeer,
			ping: &ipnstate.PingResult{DERPRegionCode: "tok"},
			want: LinkInfo{Kind: LinkKindRelay, RegionCode: "tok", RegionName: "东京"},
		},
		{
			name: "没有发包记录但 ping 证明走中继",
			peer: ipnstate.PeerStatus{Online: true, Relay: "hkg"},
			ping: &ipnstate.PingResult{DERPRegionCode: "hkg"},
			want: LinkInfo{Kind: LinkKindRelay, RegionCode: "hkg", RegionName: "香港"},
		},
		{
			name: "ping 走对端中继",
			peer: relayedPeer,
			ping: &ipnstate.PingResult{PeerRelay: "10.0.0.1:3478:vni:7"},
			want: LinkInfo{Kind: LinkKindPeerRelay},
		},
		{
			name: "ping 带错误时回到状态判定",
			peer: directPeer,
			ping: &ipnstate.PingResult{Err: "timeout", DERPRegionCode: "tok"},
			want: LinkInfo{Kind: LinkKindDirect, Endpoint: "1.2.3.4:41641"},
		},
		{
			name: "ping 没有路径信息时回到状态判定",
			peer: relayedPeer,
			ping: &ipnstate.PingResult{},
			want: LinkInfo{Kind: LinkKindRelay, RegionCode: "hkg", RegionName: "香港"},
		},
		{
			name: "对端离线时忽略 ping",
			peer: ipnstate.PeerStatus{Online: false},
			ping: &ipnstate.PingResult{Endpoint: "5.6.7.8:41641"},
			want: LinkInfo{Kind: LinkKindOffline},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, ClassifyLink(testCase.peer, testCase.ping))
		})
	}
}

func TestGetRegionName(t *testing.T) {
	assert.Equal(t, "香港", GetRegionName("hkg"))
	assert.Equal(t, "东京", GetRegionName("TOK"))
	assert.Equal(t, "ABC", GetRegionName("abc"))
	assert.Equal(t, "", GetRegionName(""))
}

func TestLatencyTrackerMedian(t *testing.T) {
	address := netip.MustParseAddr("100.64.0.2")
	milliseconds := func(count int) time.Duration {
		return time.Duration(count) * time.Millisecond
	}

	cases := []struct {
		name    string
		samples []int
		want    time.Duration
	}{
		{name: "没有记录", samples: nil, want: 0},
		{name: "一次记录", samples: []int{12}, want: milliseconds(12)},
		{name: "两次记录取平均", samples: []int{10, 20}, want: milliseconds(15)},
		{name: "三次记录取中位数", samples: []int{30, 10, 20}, want: milliseconds(20)},
		{name: "只保留最近三次", samples: []int{500, 10, 30, 20}, want: milliseconds(20)},
		{name: "离群值不影响中位数", samples: []int{12, 900, 14}, want: milliseconds(14)},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			tracker := NewLatencyTracker()

			for _, sample := range testCase.samples {
				tracker.Record(address, milliseconds(sample))
			}

			assert.Equal(t, testCase.want, tracker.GetMedian(address))
		})
	}
}

func TestLatencyTrackerKeepsPeersSeparateAndRetains(t *testing.T) {
	first := netip.MustParseAddr("100.64.0.2")
	second := netip.MustParseAddr("100.64.0.3")
	tracker := NewLatencyTracker()

	tracker.Record(first, 10*time.Millisecond)
	tracker.Record(second, 80*time.Millisecond)

	assert.Equal(t, 10*time.Millisecond, tracker.GetMedian(first))
	assert.Equal(t, 80*time.Millisecond, tracker.GetMedian(second))

	tracker.Retain([]netip.Addr{second})

	assert.Equal(t, time.Duration(0), tracker.GetMedian(first))
	assert.Equal(t, 80*time.Millisecond, tracker.GetMedian(second))
}
