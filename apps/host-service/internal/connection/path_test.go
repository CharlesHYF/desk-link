// 连接路径判定、日志与历史保留的单元测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connection

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// pathLogMessage 是连接路径日志的消息文本。
const pathLogMessage = "记录连接路径"

// netstackLogMessage 是会话 tsnet UDP 统计日志的消息文本。
const netstackLogMessage = "记录会话 tsnet UDP 统计"

// testPathWatchInterval 是测试中读取链路快照的间隔。
const testPathWatchInterval = 10 * time.Millisecond

// lockedLogBuffer 是可被多个协程同时写入的日志缓冲。
type lockedLogBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (logBuffer *lockedLogBuffer) Write(content []byte) (int, error) {
	logBuffer.mutex.Lock()
	defer logBuffer.mutex.Unlock()

	return logBuffer.buffer.Write(content)
}

// getText 返回已写入的全部日志文本。
func (logBuffer *lockedLogBuffer) getText() string {
	logBuffer.mutex.Lock()
	defer logBuffer.mutex.Unlock()

	return logBuffer.buffer.String()
}

// findPathLogs 解析 JSON 日志并返回连接路径日志，按写入顺序排列。
func (logBuffer *lockedLogBuffer) findPathLogs(t *testing.T) []map[string]any {
	t.Helper()

	return logBuffer.findLogs(t, pathLogMessage)
}

// findLogs 解析 JSON 日志并返回消息等于 message 的日志，按写入顺序排列。
func (logBuffer *lockedLogBuffer) findLogs(t *testing.T, message string) []map[string]any {
	t.Helper()

	pathLogs := []map[string]any{}

	for _, line := range strings.Split(strings.TrimSpace(logBuffer.getText()), "\n") {
		if line == "" {
			continue
		}

		entry := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(line), &entry))

		if entry["msg"] != message {
			continue
		}

		pathLogs = append(pathLogs, entry)
	}

	return pathLogs
}

// captureServiceLogs 把连接服务的日志改写到 JSON 缓冲。
func captureServiceLogs(testHarness *harness) *lockedLogBuffer {
	logBuffer := &lockedLogBuffer{}
	testHarness.service.logger = slog.New(slog.NewJSONHandler(logBuffer, nil))

	return logBuffer
}

func TestClassifyEndpoint(t *testing.T) {
	testCases := []struct {
		endpoint   string
		wantFamily string
		wantScope  string
	}{
		{"192.168.1.41", AddressFamilyIPv4, AddressScopePrivate},
		{"10.0.0.5:41641", AddressFamilyIPv4, AddressScopePrivate},
		{"172.16.3.4:41641", AddressFamilyIPv4, AddressScopePrivate},
		{"203.0.113.7:41641", AddressFamilyIPv4, AddressScopePublic},
		{"100.70.1.2:41641", AddressFamilyIPv4, AddressScopeShared},
		{"127.0.0.1", AddressFamilyIPv4, AddressScopeLoopback},
		{"169.254.10.1:41641", AddressFamilyIPv4, AddressScopeLinkLocal},
		{"::ffff:192.168.1.5", AddressFamilyIPv4, AddressScopePrivate},
		{"[2001:db8::1]:41641", AddressFamilyIPv6, AddressScopePublic},
		{"[fd12:3456::1]:41641", AddressFamilyIPv6, AddressScopePrivate},
		{"[fe80::1]:41641", AddressFamilyIPv6, AddressScopeLinkLocal},
		{"::1", AddressFamilyIPv6, AddressScopeLoopback},
		{"not-an-address", "", AddressScopeUnknown},
		{"", "", AddressScopeUnknown},
	}

	for _, testCase := range testCases {
		t.Run(testCase.endpoint, func(t *testing.T) {
			family, scope := classifyEndpoint(testCase.endpoint)

			assert.Equal(t, testCase.wantFamily, family)
			assert.Equal(t, testCase.wantScope, scope)
		})
	}
}

func TestConnectByCodeRecordsLANPathOnConnectAndRelease(t *testing.T) {
	const credential = "654321"

	testHarness := newHarness(t)
	testHarness.useDirectLoopback()
	logBuffer := captureServiceLogs(testHarness)

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, credential)
	require.NoError(t, err)

	connected := testHarness.service.ListConnectionPaths()

	require.Len(t, connected, 1)
	assert.Equal(t, PathStageConnected, connected[0].Stage)
	assert.Equal(t, PathChannelLAN, connected[0].Channel)
	assert.Equal(t, testLanAddress, connected[0].PeerName)
	assert.Equal(t, testLanAddress, connected[0].PeerAddress)
	assert.Equal(t, testLanAddress, connected[0].Endpoint)
	assert.Equal(t, AddressFamilyIPv4, connected[0].EndpointFamily)
	assert.Equal(t, AddressScopePrivate, connected[0].EndpointScope)
	assert.Empty(t, connected[0].TailnetLink, "局域网通道不经 tailnet")

	require.NoError(t, testHarness.endConnection(testLanAddress))

	paths := testHarness.service.ListConnectionPaths()

	require.Len(t, paths, 2)
	assert.Equal(t, PathStageReleased, paths[0].Stage, "最新的在前")
	assert.Equal(t, PathChannelLAN, paths[0].Channel)
	assert.Equal(t, testLanAddress, paths[0].PeerName)

	pathLogs := logBuffer.findPathLogs(t)

	require.Len(t, pathLogs, 2)
	assert.Equal(t, "INFO", pathLogs[0]["level"])
	assert.Equal(t, PathChannelLAN, pathLogs[0]["channel"])
	assert.Equal(t, testLanAddress, pathLogs[0]["endpoint"])
	assert.Equal(t, AddressScopePrivate, pathLogs[0]["endpoint_scope"])
	assert.NotContains(t, logBuffer.getText(), credential, "日志不含连接码")
}

func TestConnectDeviceRecordsTailnetDirectPath(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.links.links = []tailnet.PeerLink{
		{
			Address:  testPeerAddress,
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "[2001:db8::7]:41641"},
		},
	}
	logBuffer := captureServiceLogs(testHarness)

	testHarness.mustConnect(t)

	paths := testHarness.service.ListConnectionPaths()

	require.Len(t, paths, 1)
	assert.Equal(t, PathStageConnected, paths[0].Stage)
	assert.Equal(t, PathChannelTailnet, paths[0].Channel)
	assert.Equal(t, testPeerName, paths[0].PeerName)
	assert.Equal(t, testPeerAddress.String(), paths[0].PeerAddress)
	assert.Equal(t, string(tailnet.LinkKindDirect), paths[0].TailnetLink)
	assert.Equal(t, "[2001:db8::7]:41641", paths[0].Endpoint)
	assert.Equal(t, AddressFamilyIPv6, paths[0].EndpointFamily)
	assert.Equal(t, AddressScopePublic, paths[0].EndpointScope)
	assert.Empty(t, paths[0].RelayRegion)

	pathLogs := logBuffer.findPathLogs(t)

	require.Len(t, pathLogs, 1)
	assert.Equal(t, string(tailnet.LinkKindDirect), pathLogs[0]["tailnet_link"])
	assert.Equal(t, AddressFamilyIPv6, pathLogs[0]["endpoint_family"])
}

func TestConnectDeviceRecordsTailnetRelayPath(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.links.links = []tailnet.PeerLink{
		{
			Address:  testPeerAddress,
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionCode: "tok", RegionName: "东京"},
		},
	}

	testHarness.mustConnect(t)

	paths := testHarness.service.ListConnectionPaths()

	require.Len(t, paths, 1)
	assert.Equal(t, PathChannelTailnet, paths[0].Channel)
	assert.Equal(t, string(tailnet.LinkKindRelay), paths[0].TailnetLink)
	assert.Equal(t, "东京", paths[0].RelayRegion)
	assert.Empty(t, paths[0].Endpoint, "中继时没有直连端点")
	assert.Empty(t, paths[0].EndpointScope)
}

func TestConnectDeviceRecordsUnknownLinkWithoutSnapshot(t *testing.T) {
	testHarness := newHarness(t)

	testHarness.mustConnect(t)

	paths := testHarness.service.ListConnectionPaths()

	require.Len(t, paths, 1)
	assert.Equal(t, PathChannelTailnet, paths[0].Channel)
	assert.Equal(t, string(tailnet.LinkKindUnknown), paths[0].TailnetLink)
}

func TestConnectDeviceFailureRecordsFailedPathAtWarn(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.peers.findError = errors.New("not found")
	logBuffer := captureServiceLogs(testHarness)

	_, err := testHarness.connectDevice(testDeviceID)
	require.Error(t, err)

	paths := testHarness.service.ListConnectionPaths()

	require.Len(t, paths, 1)
	assert.Equal(t, PathStageFailed, paths[0].Stage)
	assert.Equal(t, PathChannelTailnet, paths[0].Channel)
	assert.Empty(t, paths[0].PeerAddress, "查找对端失败时没有地址")

	pathLogs := logBuffer.findPathLogs(t)

	require.Len(t, pathLogs, 1)
	assert.Equal(t, "WARN", pathLogs[0]["level"])
	assert.NotEmpty(t, pathLogs[0]["error"])
}

func TestConnectDeviceInvalidArgumentRecordsNoPath(t *testing.T) {
	testHarness := newHarness(t)

	_, err := testHarness.connectDevice("")
	require.Error(t, err)

	assert.Empty(t, testHarness.service.ListConnectionPaths(), "参数校验失败不算有效发起")
}

func TestConnectByCodeWithTailnetAddressUsesTailnetPath(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.links.links = []tailnet.PeerLink{
		{
			Address:  testPeerAddress,
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "192.168.1.41:41641"},
		},
	}

	_, err := testHarness.connectByCode(testPeerAddress.String(), desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456")
	require.NoError(t, err)

	paths := testHarness.service.ListConnectionPaths()

	require.Len(t, paths, 1)
	assert.Equal(t, PathChannelTailnet, paths[0].Channel, "tailnet 地址即使用连接码也经 tailnet")
	assert.Equal(t, string(tailnet.LinkKindDirect), paths[0].TailnetLink)
	assert.Equal(t, AddressScopePrivate, paths[0].EndpointScope)
}

func TestPathHistoryKeepsLatestEntries(t *testing.T) {
	history := pathHistory{}

	for index := range MaxPathCount + 5 {
		history.append(ConnectionPath{PeerName: netip.AddrFrom4([4]byte{192, 168, 1, byte(index)}).String()})
	}

	paths := history.list()

	require.Len(t, paths, MaxPathCount)
	assert.Equal(t, "192.168.1.24", paths[0].PeerName, "最新的在前")
	assert.Equal(t, "192.168.1.5", paths[MaxPathCount-1].PeerName, "最早的 5 条被丢弃")
}

// statsPeers 在假对端目录上提供可替换的 netstack 计数。
type statsPeers struct {
	*fakePeers
	mutex sync.Mutex
	stats tailnet.NetstackUDPStats
}

func (peers *statsPeers) GetNetstackUDPStats() (tailnet.NetstackUDPStats, error) {
	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	return peers.stats, nil
}

// setStats 替换 netstack 计数。
func (peers *statsPeers) setStats(stats tailnet.NetstackUDPStats) {
	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	peers.stats = stats
}

// countStages 返回路径列表中 stage 等于 stage 的条数。
func countStages(paths []ConnectionPath, stage string) int {
	total := 0

	for _, path := range paths {
		if path.Stage == stage {
			total++
		}
	}

	return total
}

func TestIsLinkChanged(t *testing.T) {
	direct := tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "203.0.113.7:41641"}

	testCases := []struct {
		name    string
		current tailnet.LinkInfo
		want    bool
	}{
		{"同一端点", direct, false},
		{"同一范围换端口", tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "203.0.113.9:50000"}, false},
		{"公网换成局域网", tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "192.168.1.41:41641"}, true},
		{"IPv4 换成 IPv6", tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "[2001:db8::7]:41641"}, true},
		{"直连换成 DERP", tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionCode: "tok"}, true},
		{"直连换成对端中继", tailnet.LinkInfo{Kind: tailnet.LinkKindPeerRelay}, true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, isLinkChanged(direct, testCase.current))
		})
	}

	assert.True(t, isLinkChanged(tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionCode: "tok"}, tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionCode: "hkg"}), "中继区域变化")
}

func TestConnectDeviceRecordsLinkChangesDuringSession(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.service.pathWatchInterval = testPathWatchInterval
	testHarness.links.setLinks([]tailnet.PeerLink{
		{
			Address:  testPeerAddress,
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionCode: "tok", RegionName: "东京"},
		},
	})
	logBuffer := captureServiceLogs(testHarness)

	testHarness.mustConnect(t)

	testHarness.links.setLinks([]tailnet.PeerLink{
		{
			Address:  testPeerAddress,
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "203.0.113.7:41641"},
		},
	})
	require.Eventually(t, func() bool {
		return countStages(testHarness.service.ListConnectionPaths(), PathStageChanged) == 1
	}, 2*time.Second, testPathWatchInterval, "DERP 切到直连记录一条")

	testHarness.links.setLinks([]tailnet.PeerLink{
		{
			Address:  testPeerAddress,
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "203.0.113.7:50123"},
		},
	})
	time.Sleep(10 * testPathWatchInterval)
	testHarness.links.setLinks(nil)
	time.Sleep(10 * testPathWatchInterval)

	assert.Equal(t, 1, countStages(testHarness.service.ListConnectionPaths(), PathStageChanged), "端口变化与快照缺失都不记录")

	require.NoError(t, testHarness.endConnection(testDeviceID))

	paths := testHarness.service.ListConnectionPaths()

	require.Len(t, paths, 3)
	assert.Equal(t, PathStageReleased, paths[0].Stage, "释放记录在最后")
	assert.Equal(t, PathStageChanged, paths[1].Stage)
	assert.Equal(t, string(tailnet.LinkKindDirect), paths[1].TailnetLink)
	assert.Equal(t, "203.0.113.7:41641", paths[1].Endpoint)
	assert.Equal(t, AddressScopePublic, paths[1].EndpointScope)
	assert.Equal(t, PathStageConnected, paths[2].Stage)
	assert.Equal(t, string(tailnet.LinkKindRelay), paths[2].TailnetLink)
	assert.Equal(t, "东京", paths[2].RelayRegion)
	assert.Len(t, logBuffer.findPathLogs(t), 3)
}

func TestConnectByCodeOnLANDoesNotWatchLinkChanges(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()
	testHarness.service.pathWatchInterval = testPathWatchInterval

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456")
	require.NoError(t, err)

	testHarness.links.setLinks([]tailnet.PeerLink{
		{
			Address:  netip.MustParseAddr(testLanAddress),
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionCode: "tok"},
		},
	})
	time.Sleep(10 * testPathWatchInterval)

	assert.Zero(t, countStages(testHarness.service.ListConnectionPaths(), PathStageChanged), "局域网通道不经 tailnet")
}

func TestReleaseLogsNetstackUDPDeltaOfSession(t *testing.T) {
	testHarness := newHarness(t)
	peers := &statsPeers{fakePeers: testHarness.peers, stats: tailnet.NetstackUDPStats{PacketsReceived: 1000, ReceiveBufferErrors: 5}}
	testHarness.service.peers = peers
	logBuffer := captureServiceLogs(testHarness)

	testHarness.mustConnect(t)
	peers.setStats(tailnet.NetstackUDPStats{PacketsReceived: 61000, ReceiveBufferErrors: 845, PacketsSent: 3000, DroppedPackets: 2})
	require.NoError(t, testHarness.endConnection(testDeviceID))

	netstackLogs := logBuffer.findLogs(t, netstackLogMessage)

	require.Len(t, netstackLogs, 1)
	assert.Equal(t, "WARN", netstackLogs[0]["level"], "接收缓冲溢出记 WARN")
	assert.Equal(t, testPeerName, netstackLogs[0]["peer_name"])
	assert.EqualValues(t, 60000, netstackLogs[0]["udp_packets_received"])
	assert.EqualValues(t, 840, netstackLogs[0]["udp_receive_buffer_errors"])
	assert.EqualValues(t, 3000, netstackLogs[0]["udp_packets_sent"])
	assert.EqualValues(t, 2, netstackLogs[0]["dropped_packets"])
}

func TestReleaseSkipsNetstackStatsWithoutSource(t *testing.T) {
	testHarness := newHarness(t)
	logBuffer := captureServiceLogs(testHarness)

	testHarness.mustConnect(t)
	require.NoError(t, testHarness.endConnection(testDeviceID))

	assert.Empty(t, logBuffer.findLogs(t, netstackLogMessage), "对端目录不支持时不记录")
}
