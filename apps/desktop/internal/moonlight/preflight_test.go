// 验证串流前预检在被控端离线、未配对、缺少应用与运行其他应用时阻止启动 Moonlight
// 创建日期：2026-12-12
// 修改日期：2026-12-13

package moonlight

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requireStreamUnavailable 断言预检返回 ErrStreamUnavailable 类别的失败并返回界面文案。
func requireStreamUnavailable(t *testing.T, err error) string {
	t.Helper()

	require.ErrorIs(t, err, ErrStreamUnavailable)

	var failure *StreamFailure

	require.True(t, errors.As(err, &failure))

	return failure.Message
}

// newPairedLauncher 启动假被控端并写入被控端承认的 Moonlight 配对配置。
func newPairedLauncher(t *testing.T, currentGame string, appListXML string) (*Launcher, *fakeSunshine) {
	t.Helper()

	client := buildTestKeyPair(t, "NVIDIA GameStream Client")
	sunshine := startFakeSunshineWithApps(t, currentGame, appListXML, client.certificateDER)
	host, port := splitAddress(t, sunshine.address)
	launcher, _ := writeHostsFile(t, buildPairedSettings(client, sunshine.serverKeyPair.certificatePEM, host, port))
	launcher.options.BinaryPath = os.Args[0]

	return launcher, sunshine
}

func TestCheckStreamReadyPassesWhenHostIdle(t *testing.T) {
	launcher, sunshine := newPairedLauncher(t, "0", testDesktopAppList)

	require.NoError(t, launcher.CheckStreamReady(context.Background(), sunshine.address, DefaultAppName))
}

func TestCheckStreamReadyPassesWhenTargetAppAlreadyRunning(t *testing.T) {
	launcher, sunshine := newPairedLauncher(t, "881448767", testDesktopAppList)

	require.NoError(t, launcher.CheckStreamReady(context.Background(), sunshine.address, "desktop"), "Moonlight 对同一应用直接恢复串流，不弹退出确认")
}

func TestCheckStreamReadyFailsWhenHostUnreachable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	launcher := NewLauncher(Options{BinaryPath: os.Args[0], ConfigDir: t.TempDir()})
	message := requireStreamUnavailable(t, launcher.CheckStreamReady(context.Background(), address, DefaultAppName))

	assert.Equal(t, messageHostUnreachable, message)
}

func TestCheckStreamReadyFailsWhenMoonlightHasNoCertificate(t *testing.T) {
	address := startServerInfo(t, testServerUUID)
	launcher, _ := writeHostsFile(t, emptyCertificateSettings)
	launcher.options.BinaryPath = os.Args[0]

	message := requireStreamUnavailable(t, launcher.CheckStreamReady(context.Background(), address, DefaultAppName))

	assert.Equal(t, messageNotPaired, message)
}

func TestCheckStreamReadyFailsWhenHostRejectsPairing(t *testing.T) {
	client := buildTestKeyPair(t, "NVIDIA GameStream Client")
	sunshine := startFakeSunshine(t)
	host, port := splitAddress(t, sunshine.address)
	launcher, _ := writeHostsFile(t, buildPairedSettings(client, sunshine.serverKeyPair.certificatePEM, host, port))
	launcher.options.BinaryPath = os.Args[0]

	message := requireStreamUnavailable(t, launcher.CheckStreamReady(context.Background(), sunshine.address, DefaultAppName))

	assert.Equal(t, messageNotPaired, message)
}

func TestCheckStreamReadyFailsWhenTargetAppMissing(t *testing.T) {
	launcher, sunshine := newPairedLauncher(t, "0", `<root status_code="200"><App><AppTitle>Steam Big Picture</AppTitle><ID>12</ID></App></root>`)

	message := requireStreamUnavailable(t, launcher.CheckStreamReady(context.Background(), sunshine.address, DefaultAppName))

	assert.Equal(t, "对方电脑没有可串流的应用 Desktop，请重新安装对方电脑上的 DeskLink", message)
}

func TestCheckStreamReadyFailsWhenOtherAppRunning(t *testing.T) {
	appList := `<root status_code="200"><App><AppTitle>Desktop</AppTitle><ID>881448767</ID></App><App><AppTitle>Steam Big Picture</AppTitle><ID>12</ID></App></root>`
	launcher, sunshine := newPairedLauncher(t, "12", appList)

	message := requireStreamUnavailable(t, launcher.CheckStreamReady(context.Background(), sunshine.address, DefaultAppName))

	assert.Equal(t, "对方电脑正在串流应用 Steam Big Picture，请在对方电脑上结束后重试", message)
}

func TestCheckStreamReadyFailsWhenUnknownAppRunning(t *testing.T) {
	launcher, sunshine := newPairedLauncher(t, "99", testDesktopAppList)

	message := requireStreamUnavailable(t, launcher.CheckStreamReady(context.Background(), sunshine.address, DefaultAppName))

	assert.Equal(t, "对方电脑正在串流其他应用，请在对方电脑上结束后重试", message)
}

func TestCheckStreamReadyReportsLaunchFailureWhenMoonlightMissing(t *testing.T) {
	launcher, sunshine := newPairedLauncher(t, "0", testDesktopAppList)
	launcher.options.BinaryPath = filepath.Join(t.TempDir(), "missing")

	err := launcher.CheckStreamReady(context.Background(), sunshine.address, DefaultAppName)

	require.ErrorIs(t, err, ErrStreamLaunchFailed)
	assert.NotErrorIs(t, err, ErrStreamUnavailable)
}
