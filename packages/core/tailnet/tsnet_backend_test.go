// 真实后端的配置构造与日志上传关闭的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"bytes"
	"context"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/envknob"
	"tailscale.com/logtail"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
	"tailscale.com/types/logid"
)

// authURLRepeatWait 略长于 tsnet 重复打印登录链接的 5 秒间隔。
const authURLRepeatWait = 6 * time.Second

// lockedBuffer 是并发安全的日志缓冲区。
type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

// recordingBuffer 记录写入日志缓冲区的次数。
type recordingBuffer struct {
	writeCount atomic.Int32
}

// recordingTransport 记录日志服务器收到的请求次数。
type recordingTransport struct {
	requestCount atomic.Int32
}

func (buffer *recordingBuffer) TryReadLine() ([]byte, error) {
	return nil, nil
}

func (buffer *recordingBuffer) Write(line []byte) (int, error) {
	buffer.writeCount.Add(1)

	return len(line), nil
}

func (transport *recordingTransport) RoundTrip(_ *http.Request) (*http.Response, error) {
	transport.requestCount.Add(1)

	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func TestNewTSNetServerUsesConfig(t *testing.T) {
	server := newTSNetServer(Config{
		Hostname:   "work-mac",
		StateDir:   "/var/lib/desklink/tailnet",
		ControlURL: "https://control.example.com",
	})

	assert.Equal(t, "work-mac", server.Hostname)
	assert.Equal(t, "/var/lib/desklink/tailnet", server.Dir)
	assert.Equal(t, "https://control.example.com", server.ControlURL)
	assert.False(t, server.Ephemeral)
	assert.Empty(t, server.AuthKey)
	assert.Nil(t, server.Store)
}

func (buffer *lockedBuffer) Write(line []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.buffer.Write(line)
}

func (buffer *lockedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.buffer.String()
}

func TestNewTSNetServerSetsUserLogf(t *testing.T) {
	server := newTSNetServer(Config{Hostname: "work-mac", StateDir: t.TempDir()})

	assert.NotNil(t, server.UserLogf)
}

func TestNewUserLogfDropsLinesWithURL(t *testing.T) {
	output := &lockedBuffer{}
	logger := slog.New(slog.NewTextHandler(output, &slog.HandlerOptions{Level: slog.LevelDebug}))
	userLogf := newUserLogf(logger)

	userLogf("To start this tsnet server, go to: %s", "https://login.example.com/a/secret-token")
	userLogf("tsnet 状态 %s", "Running")

	assert.NotContains(t, output.String(), "secret-token")
	assert.Contains(t, output.String(), "tsnet 状态 Running")
}

func TestNewUserLogfAcceptsNilLogger(t *testing.T) {
	assert.NotPanics(t, func() {
		newUserLogf(nil)("普通日志 %d", 1)
	})
}

func TestTSNetBackendKeepsAuthURLOutOfLogs(t *testing.T) {
	netns.SetEnabled(false)
	t.Cleanup(func() {
		netns.SetEnabled(true)
	})

	derpMap := integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1")
	control := &testcontrol.Server{
		DERPMap:        derpMap,
		DNSConfig:      &tailcfg.DNSConfig{Proxied: true},
		MagicDNSDomain: "tail-scale.ts.net",
		RequireAuth:    true,
		Logf:           logger.Discard,
	}
	control.HTTPTestServer = httptest.NewUnstartedServer(control)
	control.HTTPTestServer.Start()
	t.Cleanup(control.HTTPTestServer.Close)

	standardLog := &lockedBuffer{}
	log.SetOutput(standardLog)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
	})

	structuredLog := &lockedBuffer{}
	node, err := NewTSNetNode(Config{
		Hostname:   "desklink-test",
		StateDir:   t.TempDir(),
		ControlURL: control.HTTPTestServer.URL,
		Logger:     slog.New(slog.NewTextHandler(structuredLog, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	require.NoError(t, err)

	startContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	require.NoError(t, node.Start(startContext))
	t.Cleanup(func() {
		assert.NoError(t, node.Stop())
	})

	authURL := waitForAuthURL(t, startContext, node)

	time.Sleep(authURLRepeatWait)

	assert.NotContains(t, standardLog.String(), authURL)
	assert.NotContains(t, structuredLog.String(), authURL)
	assert.False(t, strings.Contains(standardLog.String(), "/auth/"))
}

// waitForAuthURL 轮询节点状态，直到控制服务器返回登录链接。
func waitForAuthURL(t *testing.T, ctx context.Context, node *Node) string {
	t.Helper()

	for ctx.Err() == nil {
		status, err := node.GetStatus(ctx)

		if err == nil && status.AuthURL != "" {
			return status.AuthURL
		}

		time.Sleep(200 * time.Millisecond)
	}

	require.Fail(t, "等待登录链接超时")

	return ""
}

func TestNewTSNetNodeValidatesConfigWithoutNetwork(t *testing.T) {
	node, err := NewTSNetNode(Config{StateDir: t.TempDir()})

	assert.Nil(t, node)
	assert.ErrorIs(t, err, ErrInvalidConfig)

	node, err = NewTSNetNode(Config{Hostname: "work-mac", StateDir: t.TempDir()})

	require.NoError(t, err)
	assert.NotNil(t, node)
}

func TestDisableLogUploadSetsNoLogsEnvironment(t *testing.T) {
	t.Setenv("TS_NO_LOGS_NO_SUPPORT", "")

	DisableLogUpload()

	assert.True(t, envknob.NoLogsNoSupport())
	assert.Equal(t, "true", os.Getenv("TS_NO_LOGS_NO_SUPPORT"))
}

func TestDisableLogUploadStopsLogtailBuffering(t *testing.T) {
	DisableLogUpload()

	buffer := &recordingBuffer{}
	transport := &recordingTransport{}
	logger := logtail.NewLogger(logtail.Config{
		Collection: "desklink.test",
		PrivateID:  mustCreatePrivateID(t),
		Buffer:     buffer,
		Stderr:     io.Discard,
		HTTPC:      &http.Client{Transport: transport},
		FlushDelayFn: func() time.Duration {
			return 0
		},
	}, nil)

	logger.Logf("tsnet 后端日志 %d", 1)
	logger.Logf("tsnet 后端日志 %d", 2)

	shutdownContext, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, logger.Shutdown(shutdownContext))

	assert.Equal(t, int32(0), buffer.writeCount.Load())
	assert.Equal(t, int32(0), transport.requestCount.Load())
}

func mustCreatePrivateID(t *testing.T) logid.PrivateID {
	t.Helper()

	privateID, err := logid.NewPrivateID()
	require.NoError(t, err)

	return privateID
}
