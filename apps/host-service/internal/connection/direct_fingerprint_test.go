// 连接码直连按用户核对过的证书指纹放行的服务层测试，覆盖未核对、已核对、持久化与证书被替换
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package connection

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// newTLSDirectService 创建直连 TLS 服务端的连接服务，客户端走默认的指纹校验工厂，状态文件由调用方指定以模拟重启。
func newTLSDirectService(t *testing.T, statePath string, port int) *Service {
	t.Helper()

	peers := newFakePeers()
	peers.status = tailnet.NodeStatus{DeviceID: testLocalID, Hostname: "controller"}
	newClient, closeIdle := newDefaultSessionClient(peers, port)
	service, err := NewService(Options{
		Peers:            peers,
		Loopback:         &fakeLoopback{recorder: &eventRecorder{}},
		StatePath:        statePath,
		NewSessionClient: newClient,
	})

	require.NoError(t, err)

	t.Cleanup(func() {
		service.Close(context.Background())
		closeIdle()
	})

	return service
}

// connectDirect 以指定指纹向本机回环直连，fingerprint 为空表示用户尚未核对。
func connectDirect(service *Service, fingerprint string) error {
	_, err := service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:                   "127.0.0.1",
		PeerAddress:                "127.0.0.1",
		AuthMethod:                 desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD,
		Credential:                 tlsTestPassword,
		PeerCertificateFingerprint: fingerprint,
	}))

	return err
}

// readStateFile 读取状态文件原文。
func readStateFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)

	require.NoError(t, err)

	return string(content)
}

// getFailureDetail 取出 connect 错误里的 ConnectFailure 详情。
func getFailureDetail(t *testing.T, err error) *desklinkv1.ConnectFailure {
	t.Helper()

	failure := parseFailureDetail(err)

	require.NotNil(t, failure, "错误应携带 ConnectFailure 详情")

	return failure
}

// parseFailureDetail 解析 connect 错误详情，没有时返回 nil。
func parseFailureDetail(err error) *desklinkv1.ConnectFailure {
	var connectError *connect.Error

	if !errors.As(err, &connectError) {
		return nil
	}

	for _, detail := range connectError.Details() {
		value, valueErr := detail.Value()

		if valueErr != nil {
			continue
		}

		failure, isFailure := value.(*desklinkv1.ConnectFailure)

		if isFailure {
			return failure
		}
	}

	return nil
}

func TestConnectByCodeWithholdsCredentialUntilFingerprintVerified(t *testing.T) {
	handler := &recordingSessionHandler{}
	server, capture := startTLSSessionServer(t, "", handler)
	service := newTLSDirectService(t, filepath.Join(t.TempDir(), "connection.json"), parseServerPort(t, server))

	err := connectDirect(service, "")

	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))

	failure := getFailureDetail(t, err)

	assert.Equal(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED, failure.GetReason())
	assert.Equal(t, getServerFingerprint(server), failure.GetPeerCertificateFingerprint())

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	assert.Empty(t, handler.credentials, "用户核对指纹前不应发出凭据")
	assert.False(t, capture.contains(tlsTestPassword))
}

func TestConnectByCodeSendsCredentialAfterFingerprintVerified(t *testing.T) {
	handler := &recordingSessionHandler{}
	server, capture := startTLSSessionServer(t, "", handler)
	service := newTLSDirectService(t, filepath.Join(t.TempDir(), "connection.json"), parseServerPort(t, server))

	require.NoError(t, connectDirect(service, strings.ToLower(getServerFingerprint(server))))

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	assert.Equal(t, []string{tlsTestPassword}, handler.credentials)
	assert.False(t, capture.contains(tlsTestPassword), "凭据只经 TLS 传输")
}

func TestConnectByCodeRejectsWrongFingerprint(t *testing.T) {
	handler := &recordingSessionHandler{}
	server, _ := startTLSSessionServer(t, "", handler)
	service := newTLSDirectService(t, filepath.Join(t.TempDir(), "connection.json"), parseServerPort(t, server))

	err := connectDirect(service, strings.Repeat("AB", 32))

	require.Error(t, err)
	assert.Equal(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED, getFailureDetail(t, err).GetReason())
	assert.Equal(t, getServerFingerprint(server), getFailureDetail(t, err).GetPeerCertificateFingerprint())

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	assert.Empty(t, handler.credentials)
}

func TestConnectByCodeRejectsMalformedFingerprint(t *testing.T) {
	handler := &recordingSessionHandler{}
	server, _ := startTLSSessionServer(t, "", handler)
	service := newTLSDirectService(t, filepath.Join(t.TempDir(), "connection.json"), parseServerPort(t, server))

	err := connectDirect(service, "not-a-fingerprint")

	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	assert.Empty(t, handler.credentials)
}

func TestConnectByCodeReusesVerifiedFingerprintAfterRestart(t *testing.T) {
	handler := &recordingSessionHandler{}
	server, _ := startTLSSessionServer(t, "", handler)
	statePath := filepath.Join(t.TempDir(), "connection.json")
	port := parseServerPort(t, server)
	firstService := newTLSDirectService(t, statePath, port)

	require.NoError(t, connectDirect(firstService, getServerFingerprint(server)))

	restartedService := newTLSDirectService(t, statePath, port)

	require.NoError(t, connectDirect(restartedService, ""), "核对过的指纹已持久化，重启后同一对端无需再次核对")
	assert.Contains(t, readStateFile(t, statePath), getServerFingerprint(server))
}

func TestConnectByCodeRejectsReplacedCertificateAfterRestart(t *testing.T) {
	realServer, _ := startTLSSessionServer(t, "", &recordingSessionHandler{})
	statePath := filepath.Join(t.TempDir(), "connection.json")
	address := realServer.Listener.Addr().String()
	port := parseServerPort(t, realServer)
	firstService := newTLSDirectService(t, statePath, port)

	require.NoError(t, connectDirect(firstService, getServerFingerprint(realServer)))
	firstService.Close(context.Background())

	realServer.CloseClientConnections()
	realServer.Close()

	attackerHandler := &recordingSessionHandler{}
	attackerServer, attackerCapture := startTLSSessionServer(t, address, attackerHandler)
	restartedService := newTLSDirectService(t, statePath, port)

	err := connectDirect(restartedService, "")

	require.Error(t, err, "控制端重启后同一 IP 换了证书必须拒绝")
	assert.Equal(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED, getFailureDetail(t, err).GetReason())
	assert.Equal(t, getServerFingerprint(attackerServer), getFailureDetail(t, err).GetPeerCertificateFingerprint())

	attackerHandler.mutex.Lock()
	defer attackerHandler.mutex.Unlock()

	assert.Empty(t, attackerHandler.credentials, "中间人不应拿到凭据")
	assert.False(t, attackerCapture.contains(tlsTestPassword))
}
