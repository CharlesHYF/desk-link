// 验证配对只认可本次 Moonlight 启动后新保存的被控端证书
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package moonlight

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// startFlakyServerInfo 启动前 failCount 次请求返回 503、之后返回指定唯一标识的 serverinfo 接口。
func startFlakyServerInfo(t *testing.T, uniqueID string, failCount int32) string {
	t.Helper()

	var requestCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/serverinfo" {
			http.NotFound(writer, request)

			return
		}

		if requestCount.Add(1) <= failCount {
			writer.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		_, _ = writer.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><root status_code="200"><hostname>DeskLink</hostname><uniqueid>` + uniqueID + `</uniqueid><PairStatus>0</PairStatus></root>`))
	}))
	t.Cleanup(server.Close)

	return strings.TrimPrefix(server.URL, "http://")
}

// writeStaleSettings 在 macOS 布局下写入同一被控端的旧有效证书。
func writeStaleSettings(t *testing.T, launcher *Launcher) {
	t.Helper()

	content := pairedSettingsContent(t, testServerUUID)
	settingsPath := filepath.Join(launcher.options.ConfigDir, "moonlight-stream.com", "Moonlight.ini")
	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte(content), 0o600))
}

func TestPairIgnoresStaleCertificateWhenUUIDUnavailableBeforeLaunch(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startFlakyServerInfo(t, testServerUUID, 1)
	writeStaleSettings(t, launcher)
	t.Setenv(helperHangEnv, "1")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := launcher.Pair(ctx, address, "4821")

	require.ErrorIs(t, err, context.DeadlineExceeded, "启动前残留的旧证书不能被当作本次配对成功")
}

func TestPairReportsFailureOnExitWhenOnlyStaleCertificateRemains(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startFlakyServerInfo(t, testServerUUID, 1)
	writeStaleSettings(t, launcher)
	t.Setenv(helperExitEnv, "1")

	err := launcher.Pair(context.Background(), address, "4821")

	require.ErrorIs(t, err, ErrPairFailed, "Moonlight 退出时只有旧证书必须判定失败")
}

func TestPairSucceedsWhenUUIDReadableBeforeLaunch(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)
	setHelperSavesPairing(t, launcher, "200")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	require.NoError(t, launcher.Pair(ctx, address, "4821"))
}

func TestPairSucceedsWhenStaleCertificateReplacedByNewOne(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startFlakyServerInfo(t, testServerUUID, 1)
	writeStaleSettings(t, launcher)
	setHelperSavesPairing(t, launcher, "300")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	require.NoError(t, launcher.Pair(ctx, address, "4821"), "Moonlight 用新证书替换旧证书后应判定配对成功")
}
