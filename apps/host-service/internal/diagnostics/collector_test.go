// 校验诊断包的内容结构、脱敏结果、日志截取与部分失败时的降级
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/redact"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

const (
	testEmail         = "alice@example.com"
	testTailnetIP     = "100.64.1.23"
	testTemporaryCode = "654321"
	testFixedPassword = "Passw0rdLong"
)

// fakeNode 是返回固定状态的假 tailnet 节点。
type fakeNode struct {
	status tailnet.NodeStatus
	err    error
}

func (node fakeNode) GetStatus(_ context.Context) (tailnet.NodeStatus, error) {
	return node.status, node.err
}

// fakeLinks 是返回固定对端链路的假来源。
type fakeLinks struct {
	links []tailnet.PeerLink
}

func (source fakeLinks) GetLinks() []tailnet.PeerLink {
	return source.links
}

// fakePorts 是返回固定端口信息的假来源。
type fakePorts struct {
	info PortsInfo
	err  error
}

func (source fakePorts) GetPortsInfo() (PortsInfo, error) {
	return source.info, source.err
}

// fakeRecords 忽略 limit 返回全部记录，用于验证 Collector 自己限制条数。
type fakeRecords struct {
	items []records.Record
}

func (source fakeRecords) List(_ records.Filter, _ int) []records.Record {
	return source.items
}

// fakePaths 返回固定连接路径的假来源。
type fakePaths struct {
	paths []connection.ConnectionPath
}

func (source fakePaths) ListConnectionPaths() []connection.ConnectionPath {
	return source.paths
}

// newTestOptions 创建带假数据与写入了敏感内容的日志目录的选项。
func newTestOptions(t *testing.T) Options {
	t.Helper()

	logDir := t.TempDir()
	sunshineDir := t.TempDir()
	now := time.Date(2026, 12, 8, 10, 20, 30, 0, time.Local)

	logContent := fmt.Sprintf("user %s from %s connect code=%s\nfixed password=%q\nlisten 127.0.0.1:47980 device work-mac\n", testEmail, testTailnetIP, testTemporaryCode, testFixedPassword)
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "desk-link-2026-12-08.log"), []byte(logContent), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(sunshineDir, "sunshine.log"), []byte("sunshine "+testEmail+" pin="+testTemporaryCode+"\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(sunshineDir, "sunshine.conf"), []byte("password="+testFixedPassword), 0o600))

	recordItems := []records.Record{}

	for index := range 60 {
		recordItems = append(recordItems, records.Record{
			RecordID: fmt.Sprintf("record-%d", index),
			PeerName: "peer-" + fmt.Sprint(index),
		})
	}

	return Options{
		LogDir:            logDir,
		SunshineConfigDir: sunshineDir,
		Node: fakeNode{status: tailnet.NodeStatus{
			State:            tailnet.LoginStateRunning,
			AccountLoginName: testEmail,
			TailnetName:      testEmail,
			TailscaleIPs:     []netip.Addr{netip.MustParseAddr(testTailnetIP), netip.MustParseAddr("fd7a:115c:a1e0::1234")},
		}},
		Links: fakeLinks{links: []tailnet.PeerLink{{
			Name:     "work-pc",
			DNSName:  "work-pc.tail1234.ts.net",
			Address:  netip.MustParseAddr("100.64.9.9"),
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindDirect, Endpoint: "203.0.113.5:41641"},
		}}},
		Ports:   fakePorts{info: PortsInfo{BasePort: 47989, ActualSet: ports.PortSet{Base: 47989}, IsReusedPrevious: true}},
		Records: fakeRecords{items: recordItems},
		Now:     func() time.Time { return now },
		SystemInfo: func(_ context.Context) (SystemInfo, error) {
			return SystemInfo{Name: "TestOS", Version: "1.2"}, nil
		},
		SunshineVersion: func(_ context.Context) (string, error) { return "2026.914.0", nil },
	}
}

func TestExportBuildsArchiveWithAllParts(t *testing.T) {
	collector := NewCollector(newTestOptions(t))

	archive, fileName, err := collector.Export(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "desklink-diagnostics-20261208-102030.zip", fileName)

	entries := readZipEntries(t, archive)

	for _, name := range []string{
		"manifest.json",
		"ports.json",
		"tailnet.json",
		"connection-records.json",
		"connection-paths.json",
		"logs/desk-link/desk-link-2026-12-08.log",
		"logs/sunshine/sunshine.log",
	} {
		assert.Contains(t, entries, name)
	}

	assert.NotContains(t, entries, "logs/sunshine/sunshine.conf")

	var manifest manifestFile
	require.NoError(t, json.Unmarshal([]byte(entries["manifest.json"]), &manifest))

	assert.Equal(t, "0.0.0-dev", manifest.DeskLinkVersion)
	assert.Equal(t, "2026.914.0", manifest.SunshineVersion)
	assert.Equal(t, "TestOS", manifest.SystemName)
	assert.Equal(t, "1.2", manifest.SystemVersion)
	assert.Empty(t, manifest.Errors)

	var recordItems []records.Record
	require.NoError(t, json.Unmarshal([]byte(entries["connection-records.json"]), &recordItems))
	assert.Len(t, recordItems, MaxRecordCount)

	var portsContent map[string]any
	require.NoError(t, json.Unmarshal([]byte(entries["ports.json"]), &portsContent))
	assert.EqualValues(t, 47989, portsContent["base_port"])
	assert.Equal(t, true, portsContent["is_reused_previous"])

	var tailnetContent tailnetFile
	require.NoError(t, json.Unmarshal([]byte(entries["tailnet.json"]), &tailnetContent))
	assert.Equal(t, "a***@example.com", tailnetContent.Account)
	assert.Equal(t, "a***@example.com", tailnetContent.TailnetName)
	assert.Equal(t, []string{"100.64.1.x", "fd7a:115c:a1e0::x"}, tailnetContent.TailnetIPs)
	assert.Equal(t, []tailnetPeerEntry{{Name: "work-pc", LinkKind: "direct"}}, tailnetContent.Peers)
}

func TestExportWritesConnectionPathsWithMaskedAddresses(t *testing.T) {
	options := newTestOptions(t)
	recordedAt := time.Date(2026, 12, 12, 9, 30, 0, 0, time.UTC)
	options.Paths = fakePaths{paths: []connection.ConnectionPath{
		{
			RecordedAt:     recordedAt,
			Stage:          connection.PathStageConnected,
			PeerName:       "work-pc",
			PeerAddress:    "100.64.9.9",
			Channel:        connection.PathChannelTailnet,
			TailnetLink:    string(tailnet.LinkKindDirect),
			Endpoint:       "203.0.113.5:41641",
			EndpointFamily: connection.AddressFamilyIPv4,
			EndpointScope:  connection.AddressScopePublic,
		},
		{
			RecordedAt:     recordedAt,
			Stage:          connection.PathStageConnected,
			PeerName:       "192.168.1.41",
			PeerAddress:    "192.168.1.41",
			Channel:        connection.PathChannelLAN,
			Endpoint:       "192.168.1.41",
			EndpointFamily: connection.AddressFamilyIPv4,
			EndpointScope:  connection.AddressScopePrivate,
		},
	}}

	archive, _, err := NewCollector(options).Export(context.Background())
	require.NoError(t, err)

	content := readZipEntries(t, archive)["connection-paths.json"]

	var paths []map[string]any
	require.NoError(t, json.Unmarshal([]byte(content), &paths))
	require.Len(t, paths, 2)

	assert.Equal(t, connection.PathChannelTailnet, paths[0]["channel"])
	assert.Equal(t, "direct", paths[0]["tailnet_link"])
	assert.Equal(t, "100.64.9.x", paths[0]["peer_address"])
	assert.Equal(t, "203.0.113.x:41641", paths[0]["endpoint"])
	assert.Equal(t, connection.AddressFamilyIPv4, paths[0]["endpoint_family"])
	assert.Equal(t, connection.AddressScopePublic, paths[0]["endpoint_scope"])
	assert.Equal(t, connection.PathChannelLAN, paths[1]["channel"])
	assert.Equal(t, "192.168.1.x", paths[1]["endpoint"])
	assert.Equal(t, connection.AddressScopePrivate, paths[1]["endpoint_scope"])
	assert.NotContains(t, content, "192.168.1.41")
}

func TestExportWritesEmptyConnectionPathsWithoutSource(t *testing.T) {
	archive, _, err := NewCollector(newTestOptions(t)).Export(context.Background())
	require.NoError(t, err)

	assert.JSONEq(t, "[]", readZipEntries(t, archive)["connection-paths.json"])
}

func TestExportArchiveContainsNoSecrets(t *testing.T) {
	collector := NewCollector(newTestOptions(t))

	archive, _, err := collector.Export(context.Background())
	require.NoError(t, err)

	for name, content := range readZipEntries(t, archive) {
		for _, secret := range []string{testEmail, testTailnetIP, testTemporaryCode, testFixedPassword, "100.64.9.9", "203.0.113.5"} {
			assert.NotContains(t, content, secret, "%s 含有 %s", name, secret)
		}
	}
}

func TestExportMasksPairingParametersInSunshineDebugLog(t *testing.T) {
	options := newTestOptions(t)
	salt := "3fb3e35f0a1b2c3d4e5f60718293a4b5"
	clientSecret := "c98dec7e8899aabbccddeeff00112233"
	remoteInputKey := "0f1e2d3c4b5a69788796a5b4c3d2e1f0"
	debugLog := "[2026-12-11 15:45:15.123]: Debug: DESTINATION :: /pair\n" +
		"[2026-12-11 15:45:15.123]: Debug: uniqueid -- a2bf2351c0ffee00\n" +
		"[2026-12-11 15:45:15.123]: Debug: salt -- " + salt + "\n" +
		"[2026-12-11 15:45:18.123]: Debug: clientpairingsecret -- " + clientSecret + "\n" +
		"[2026-12-11 15:45:19.123]: Debug: rikey -- " + remoteInputKey + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(options.SunshineConfigDir, "sunshine.log"), []byte(debugLog), 0o600))

	archive, _, err := NewCollector(options).Export(context.Background())
	require.NoError(t, err)

	sunshineLog := readZipEntries(t, archive)["logs/sunshine/sunshine.log"]

	assert.NotContains(t, sunshineLog, salt)
	assert.NotContains(t, sunshineLog, clientSecret)
	assert.NotContains(t, sunshineLog, remoteInputKey)
	assert.Contains(t, sunshineLog, "Debug: salt -- ***")
	assert.Contains(t, sunshineLog, "Debug: uniqueid -- a2bf2351c0ffee00", "保留定位字段")
	assert.Contains(t, sunshineLog, "DESTINATION :: /pair")
}

func TestExportKeepsDeviceNamesAndLoopbackInLogs(t *testing.T) {
	collector := NewCollector(newTestOptions(t))

	archive, _, err := collector.Export(context.Background())
	require.NoError(t, err)

	logContent := readZipEntries(t, archive)["logs/desk-link/desk-link-2026-12-08.log"]

	assert.Contains(t, logContent, "127.0.0.1:47980")
	assert.Contains(t, logContent, "work-mac")
}

func TestExportKeepsOnlyLastMaxLogBytes(t *testing.T) {
	options := newTestOptions(t)
	path := filepath.Join(options.LogDir, "desk-link-2026-12-07.log")
	tailLine := strings.Repeat("c", 1023) + "\n"
	tail := strings.Repeat(tailLine, MaxLogBytes/len(tailLine)-1)
	head := strings.Repeat("a", MaxLogBytes) + "\n"

	require.NoError(t, os.WriteFile(path, []byte(head+tail), 0o600))

	archive, _, err := NewCollector(options).Export(context.Background())
	require.NoError(t, err)

	content := readZipEntries(t, archive)["logs/desk-link/desk-link-2026-12-07.log"]

	assert.LessOrEqual(t, len(content), MaxLogBytes)
	assert.False(t, strings.Contains(content, "a"), "截断点所在的不完整行必须丢弃")
	assert.Equal(t, tail, content)
}

func TestExportSkipsLogsOlderThanRetention(t *testing.T) {
	options := newTestOptions(t)
	oldPath := filepath.Join(options.LogDir, "desk-link-2026-11-20.log")
	oldTime := time.Date(2026, 11, 20, 10, 0, 0, 0, time.Local)

	require.NoError(t, os.WriteFile(oldPath, []byte("old"), 0o600))
	require.NoError(t, os.Chtimes(oldPath, oldTime, oldTime))

	archive, _, err := NewCollector(options).Export(context.Background())
	require.NoError(t, err)

	assert.NotContains(t, readZipEntries(t, archive), "logs/desk-link/desk-link-2026-11-20.log")
}

func TestExportRecordsErrorsAndContinuesWhenPartsFail(t *testing.T) {
	options := newTestOptions(t)
	options.Node = fakeNode{err: errors.New("节点未启动")}
	options.Ports = fakePorts{err: errors.New("端口读取失败")}
	options.SunshineVersion = func(_ context.Context) (string, error) { return "", errors.New("版本读取失败") }
	options.SystemInfo = func(_ context.Context) (SystemInfo, error) {
		return SystemInfo{Name: "TestOS"}, errors.New("系统信息读取失败")
	}

	archive, _, err := NewCollector(options).Export(context.Background())
	require.NoError(t, err)

	entries := readZipEntries(t, archive)

	var manifest manifestFile
	require.NoError(t, json.Unmarshal([]byte(entries["manifest.json"]), &manifest))

	joined := strings.Join(manifest.Errors, "\n")

	assert.Contains(t, joined, "tailnet.json")
	assert.Contains(t, joined, "节点未启动")
	assert.Contains(t, joined, "ports.json")
	assert.Contains(t, joined, "端口读取失败")
	assert.Contains(t, joined, "版本读取失败")
	assert.Contains(t, joined, "系统信息读取失败")
	assert.Contains(t, entries, "connection-records.json")
	assert.Contains(t, entries, "logs/desk-link/desk-link-2026-12-08.log")
}

func TestExportRecordsErrorWhenLogDirectoryIsUnreadable(t *testing.T) {
	options := newTestOptions(t)
	filePath := filepath.Join(t.TempDir(), "not-a-directory")

	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))

	options.LogDir = filePath

	archive, _, err := NewCollector(options).Export(context.Background())
	require.NoError(t, err)

	var manifest manifestFile
	require.NoError(t, json.Unmarshal([]byte(readZipEntries(t, archive)["manifest.json"]), &manifest))

	assert.NotEmpty(t, manifest.Errors)
}

func TestExportWorksWithoutAnySources(t *testing.T) {
	collector := NewCollector(Options{})

	archive, fileName, err := collector.Export(context.Background())
	require.NoError(t, err)

	assert.Regexp(t, `^desklink-diagnostics-\d{8}-\d{6}\.zip$`, fileName)
	assert.Contains(t, readZipEntries(t, archive), "manifest.json")
}

func TestExportReturnsErrorWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := NewCollector(newTestOptions(t)).Export(ctx)

	assert.ErrorIs(t, err, context.Canceled)
}

func TestExportIncludesRotatedLogBackups(t *testing.T) {
	options := newTestOptions(t)

	require.NoError(t, os.WriteFile(filepath.Join(options.LogDir, "desk-link.log"), []byte("current "+testEmail+"\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(options.LogDir, "desk-link.log.1"), []byte("backup "+testEmail+"\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(options.LogDir, "core.log"), []byte("launchd core\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(options.LogDir, "notes.txt"), []byte("not a log\n"), 0o600))

	archive, _, err := NewCollector(options).Export(context.Background())
	require.NoError(t, err)

	entries := readZipEntries(t, archive)

	assert.Contains(t, entries, "logs/desk-link/desk-link.log")
	assert.Contains(t, entries, "logs/desk-link/desk-link.log.1")
	assert.Contains(t, entries, "logs/desk-link/core.log")
	assert.NotContains(t, entries, "logs/desk-link/notes.txt")
	assert.NotContains(t, entries["logs/desk-link/desk-link.log.1"], testEmail, "轮转备份同样需要脱敏")
}

func TestExportRereadsLogWhenSizeAndModificationTimeMatch(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "desk-link.log")
	first := "desk old contact=owner@example.com code=654321\n"
	second := "desk new contact=other@example.com code=555111\n"
	require.Len(t, second, len(first))
	require.NoError(t, os.WriteFile(logPath, []byte(first), 0o600))
	modifiedAt := time.Now().Truncate(time.Second)
	require.NoError(t, os.Chtimes(logPath, modifiedAt, modifiedAt))
	info, err := os.Stat(logPath)
	require.NoError(t, err)

	collector := NewCollector(Options{
		LogDir: logDir,
		SystemInfo: func(context.Context) (SystemInfo, error) {
			return SystemInfo{}, nil
		},
	})
	const entryName = "logs/desk-link/desk-link.log"

	archive, _, err := collector.Export(t.Context())
	require.NoError(t, err)
	require.Equal(t, redact.RedactText(first), readZipEntries(t, archive)[entryName])

	require.NoError(t, os.WriteFile(logPath, []byte(second), 0o600))
	require.NoError(t, os.Chtimes(logPath, info.ModTime(), info.ModTime()))
	changedInfo, err := os.Stat(logPath)
	require.NoError(t, err)
	require.Equal(t, info.Size(), changedInfo.Size())
	require.True(t, info.ModTime().Equal(changedInfo.ModTime()))

	archive, _, err = collector.Export(t.Context())
	require.NoError(t, err)
	require.Equal(t, redact.RedactText(second), readZipEntries(t, archive)[entryName])

	require.NoError(t, os.Remove(logPath))
	archive, _, err = collector.Export(t.Context())
	require.NoError(t, err)
	require.NotContains(t, readZipEntries(t, archive), entryName)
}

func TestExportRedactionMatchesWholeLogOnBothSources(t *testing.T) {
	logDir := t.TempDir()
	runtimePath := filepath.Join(t.TempDir(), "sunshine.log")
	content := "user owner@example.com from 100.64.1.23 code=654321\n" +
		"-----BEGIN PRIVATE KEY-----\nunprotected secret line\n-----END PRIVATE KEY-----\ncontinued"
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "desk-link.log"), []byte(content), 0o600))
	require.NoError(t, os.WriteFile(runtimePath, []byte(content), 0o600))

	var openError error
	collector := NewCollector(Options{
		LogDir: logDir,
		OpenSunshineRuntimeLog: func() (*os.File, error) {
			if openError != nil {
				return nil, openError
			}

			return os.Open(runtimePath)
		},
		SystemInfo: func(context.Context) (SystemInfo, error) {
			return SystemInfo{}, nil
		},
	})

	for range 2 {
		archive, _, err := collector.Export(t.Context())
		require.NoError(t, err)
		entries := readZipEntries(t, archive)
		expected := redact.RedactText(content)

		assert.Equal(t, expected, entries["logs/desk-link/desk-link.log"])
		assert.Equal(t, expected, entries["logs/sunshine/sunshine.log"])
		assert.Contains(t, expected, redact.PrivateKeyPlaceholder)
		assert.NotContains(t, expected, "unprotected secret line")
	}

	openError = os.ErrPermission
	archive, _, err := collector.Export(t.Context())
	require.NoError(t, err)
	entries := readZipEntries(t, archive)
	assert.NotContains(t, entries, "logs/sunshine/sunshine.log")
	assert.Contains(t, entries["manifest.json"], "logs/sunshine/sunshine.log")

}
