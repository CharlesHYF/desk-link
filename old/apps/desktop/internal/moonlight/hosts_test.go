// 验证串流前按被控端实际标识核对 Moonlight 已保存的主机
// 创建日期：2026-12-10
// 修改日期：2026-12-11

package moonlight

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testServerUUID 是测试中被控端 Sunshine 当前的唯一标识。
const testServerUUID = "1DBBFE82-A1BA-A72A-C09A-479E82504351"

// startServerInfo 启动返回指定唯一标识的 serverinfo 接口，返回 Moonlight 使用的地址。
func startServerInfo(t *testing.T, uniqueID string) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/serverinfo" {
			http.NotFound(writer, request)

			return
		}

		_, _ = writer.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><root status_code="200"><hostname>DeskLink</hostname><uniqueid>` + uniqueID + `</uniqueid><PairStatus>0</PairStatus></root>`))
	}))
	t.Cleanup(server.Close)

	return strings.TrimPrefix(server.URL, "http://")
}

// writeHostsFile 在 macOS 布局下写入 Moonlight 主机配置并返回启动器。
func writeHostsFile(t *testing.T, content string) (*Launcher, string) {
	t.Helper()

	configDir := t.TempDir()
	settingsPath := filepath.Join(configDir, "moonlight-stream.com", "Moonlight.ini")
	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte(content), 0o600))

	return NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir}), settingsPath
}

// splitAddress 解析测试地址的主机与端口。
func splitAddress(t *testing.T, address string) (string, string) {
	t.Helper()

	host, port, err := net.SplitHostPort(address)
	require.NoError(t, err)

	return host, port
}

func TestReconcileHostRemovesStaleEntryAtSameAddress(t *testing.T) {
	address := startServerInfo(t, testServerUUID)
	host, port := splitAddress(t, address)
	launcher, settingsPath := writeHostsFile(t, "[General]\nuniqueid=79d9c06cec74833d\n\n[hosts]\n"+
		"1\\hostname=DeskLink\n1\\manualaddress="+host+"\n1\\manualport="+port+"\n1\\srvcert=@ByteArray(old)\n1\\uuid=2D13ECCB-CBE3-760D-C81B-931BFCCC2733\n"+
		"2\\hostname=DESKTOP-4L4MS43\n2\\localaddress=192.168.8.155\n2\\localport=47989\n2\\uuid=4BED96EC-573F-8509-9510-A762E7782DD2\n"+
		"size=2\n")

	state, err := launcher.ReconcileHost(context.Background(), address)

	require.NoError(t, err)
	assert.False(t, state.IsPaired, "同一地址上换了被控端，旧主机的配对不能沿用")
	assert.Equal(t, 1, state.RemovedCount)

	content, err := os.ReadFile(settingsPath)
	require.NoError(t, err)
	assert.NotContains(t, string(content), "2D13ECCB", "Moonlight 按地址找到旧主机后会一直等待旧标识上线，必须删除旧条目")
	assert.Contains(t, string(content), "1\\uuid=4BED96EC-573F-8509-9510-A762E7782DD2")
	assert.Contains(t, string(content), "size=1")
	assert.Contains(t, string(content), "uniqueid=79d9c06cec74833d")
}

func TestReconcileHostKeepsPairedEntryAndPointsItToCurrentAddress(t *testing.T) {
	address := startServerInfo(t, testServerUUID)
	host, port := splitAddress(t, address)
	certificate := encodeQtByteArray(buildTestKeyPair(t, "Sunshine Gamestream Host").certificatePEM)
	launcher, settingsPath := writeHostsFile(t, "[hosts]\n"+
		"1\\hostname=DeskLink\n1\\manualaddress=::1\n1\\manualport=41989\n1\\srvcert="+certificate+"\n1\\uuid="+testServerUUID+"\n"+
		"size=1\n")

	state, err := launcher.ReconcileHost(context.Background(), address)

	require.NoError(t, err)
	assert.True(t, state.IsPaired)
	assert.Equal(t, 0, state.RemovedCount)

	content, err := os.ReadFile(settingsPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "1\\manualaddress="+host+"\n")
	assert.Contains(t, string(content), "1\\manualport="+port+"\n")
	assert.Contains(t, string(content), "1\\srvcert="+certificate)
}

func TestReconcileHostReportsUnpairedWhenEntryHasNoCertificate(t *testing.T) {
	address := startServerInfo(t, testServerUUID)
	launcher, _ := writeHostsFile(t, "[hosts]\n1\\hostname=DeskLink\n1\\uuid="+testServerUUID+"\nsize=1\n")

	state, err := launcher.ReconcileHost(context.Background(), address)

	require.NoError(t, err)
	assert.False(t, state.IsPaired)
}

func TestReconcileHostWithoutSettingsFileReportsUnpaired(t *testing.T) {
	address := startServerInfo(t, testServerUUID)
	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: t.TempDir()})

	state, err := launcher.ReconcileHost(context.Background(), address)

	require.NoError(t, err)
	assert.False(t, state.IsPaired)
}

func TestReconcileHostFailsWhenServerInfoUnavailable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := strings.TrimPrefix(server.URL, "http://")
	server.Close()
	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: t.TempDir()})

	_, err := launcher.ReconcileHost(context.Background(), address)

	require.Error(t, err)
}

func TestReconcileHostHandlesWindowsLayoutAndCRLF(t *testing.T) {
	address := startServerInfo(t, testServerUUID)
	host, port := splitAddress(t, address)
	configDir := t.TempDir()
	settingsPath := filepath.Join(configDir, "Moonlight Game Streaming Project", "Moonlight.ini")
	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte("[hosts]\r\n1\\manualaddress="+host+"\r\n1\\manualport="+port+"\r\n1\\uuid=OLD\r\nsize=1\r\n"), 0o600))
	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})

	state, err := launcher.ReconcileHost(context.Background(), address)

	require.NoError(t, err)
	assert.Equal(t, 1, state.RemovedCount)

	content, err := os.ReadFile(settingsPath)
	require.NoError(t, err)
	assert.Equal(t, "[hosts]\r\nsize=0\r\n", string(content))
}
