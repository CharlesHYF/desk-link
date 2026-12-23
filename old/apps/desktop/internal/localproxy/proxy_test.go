// 本机服务请求转发处理器的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package localproxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
)

const testToken = "test-token"

// startBackend 启动一个带 localapi 校验中间件的假本机服务，并写入发现文件。
func startBackend(t *testing.T, handler http.Handler) string {
	t.Helper()

	server := httptest.NewServer(localapi.NewGuard(testToken, handler))
	t.Cleanup(server.Close)

	path := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)
	require.NoError(t, localapi.WriteDiscovery(path, localapi.Discovery{
		Address: strings.TrimPrefix(server.URL, "http://"),
		Token:   testToken,
	}))

	return path
}

func newFallback() http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("static"))
	})
}

func TestForwardsLocalServiceRequestWithTokenAndWithoutOrigin(t *testing.T) {
	var gotPath string
	var gotBody string

	discoveryPath := startBackend(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		gotPath = request.URL.Path
		gotBody = string(body)
		_, _ = writer.Write([]byte(`{"temporaryCode":"123456"}`))
	}))
	handler := NewHandler(discoveryPath, newFallback())

	request := httptest.NewRequest(http.MethodPost, "/api/local/desklink.v1.LocalService/GetConnectCodeInfo", strings.NewReader("{}"))
	request.Header.Set("Origin", "wails://wails")
	request.Header.Set("Referer", "wails://wails/")
	request.Header.Set("Authorization", "Bearer forged")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"temporaryCode":"123456"}`, recorder.Body.String())
	assert.Equal(t, "/desklink.v1.LocalService/GetConnectCodeInfo", gotPath)
	assert.Equal(t, "{}", gotBody)
}

func TestOtherPathsGoToFallback(t *testing.T) {
	handler := NewHandler(filepath.Join(t.TempDir(), "missing.json"), newFallback())
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/index.html", nil))

	assert.Equal(t, "static", recorder.Body.String())
}

func TestRejectsServicesOtherThanLocalService(t *testing.T) {
	discoveryPath := startBackend(t, http.NotFoundHandler())
	handler := NewHandler(discoveryPath, newFallback())
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/local/desklink.v1.ConnectionService/ConnectDevice", strings.NewReader("{}")))

	assert.Equal(t, http.StatusForbidden, recorder.Code)
}

func TestWebViewCannotForwardRuntimeStop(t *testing.T) {
	var backendRequests atomic.Int32
	discoveryPath := startBackend(t, http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		backendRequests.Add(1)
		writer.WriteHeader(http.StatusAccepted)
	}))
	handler := NewHandler(discoveryPath, newFallback())
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/local/desklink.v1.RuntimeLifecycleService/StopRuntime", strings.NewReader("{}"))
	request.Header.Set("Origin", "wails://wails")

	handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Zero(t, backendRequests.Load())
}

func TestRejectsPathTraversalOutOfLocalService(t *testing.T) {
	discoveryPath := startBackend(t, http.NotFoundHandler())
	handler := NewHandler(discoveryPath, newFallback())
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/local/other/x", strings.NewReader("{}")))

	assert.Equal(t, http.StatusForbidden, recorder.Code)
}

func TestReturnsUnavailableWhenServiceNotRunning(t *testing.T) {
	handler := NewHandler(filepath.Join(t.TempDir(), "missing.json"), newFallback())
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/local/desklink.v1.LocalService/GetConnectCodeInfo", strings.NewReader("{}")))

	assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)
}

func TestReturnsBadGatewayWhenBackendIsDown(t *testing.T) {
	path := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)
	require.NoError(t, localapi.WriteDiscovery(path, localapi.Discovery{Address: "127.0.0.1:1", Token: testToken}))
	handler := NewHandler(path, newFallback())
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/local/desklink.v1.LocalService/GetConnectCodeInfo", strings.NewReader("{}")))

	assert.Equal(t, http.StatusBadGateway, recorder.Code)
}

func TestResolveDiscoveryPathUsesDataDirOverride(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(DataDirEnv, dataDir)

	path, err := ResolveDiscoveryPath()

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dataDir, localapi.DiscoveryFileName), path)
}

func TestRejectsDotDotSegmentsInPath(t *testing.T) {
	discoveryPath := startBackend(t, http.NotFoundHandler())
	handler := NewHandler(discoveryPath, newFallback())
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/local/desklink.v1.LocalService/../desklink.v1.ConnectionService/ConnectDevice", strings.NewReader("{}")))

	assert.Equal(t, http.StatusForbidden, recorder.Code)
}
