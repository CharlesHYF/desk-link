// Sunshine 接口客户端的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-11

package sunshine

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordedRequest 是测试服务端收到的一次请求。
type recordedRequest struct {
	Method   string
	Path     string
	Body     string
	Username string
	Password string
	Type     string
}

// adminFixture 是带证书文件的 HTTPS 测试服务端与对应客户端。
type adminFixture struct {
	server   *httptest.Server
	client   *Client
	mutex    sync.Mutex
	requests []recordedRequest
}

// newAdminFixture 创建 HTTPS 服务端，响应由 respond 决定；证书文件写入服务端自己的证书。
func newAdminFixture(t *testing.T, respond http.HandlerFunc) *adminFixture {
	t.Helper()

	fixture := &adminFixture{}

	fixture.server = httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		username, password, _ := request.BasicAuth()

		fixture.mutex.Lock()
		fixture.requests = append(fixture.requests, recordedRequest{
			Method:   request.Method,
			Path:     request.URL.Path,
			Body:     string(body),
			Username: username,
			Password: password,
			Type:     request.Header.Get("Content-Type"),
		})
		fixture.mutex.Unlock()

		respond(writer, request)
	}))
	fixture.server.Config.ErrorLog = log.New(io.Discard, "", 0)
	fixture.server.StartTLS()

	t.Cleanup(fixture.server.Close)

	certFile := filepath.Join(t.TempDir(), "cacert.pem")
	writeCertificateFile(t, certFile, fixture.server.Certificate().Raw)

	fixture.client = NewClient(ClientOptions{
		WebUIURL: fixture.server.URL,
		Username: "desklink",
		Password: "secret-pass",
		CertFile: certFile,
		Timeout:  3 * time.Second,
	})

	return fixture
}

// writeCertificateFile 把 DER 证书以 PEM 格式写入文件。
func writeCertificateFile(t *testing.T, path string, der []byte) {
	t.Helper()

	content := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	require.NoError(t, os.WriteFile(path, content, 0o600))
}

// lastRequest 返回最后一次收到的请求。
func (fixture *adminFixture) lastRequest(t *testing.T) recordedRequest {
	t.Helper()

	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	require.NotEmpty(t, fixture.requests)

	return fixture.requests[len(fixture.requests)-1]
}

// requestCount 返回收到的请求数量。
func (fixture *adminFixture) requestCount() int {
	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	return len(fixture.requests)
}

// respondJSON 返回固定状态码与 JSON 内容的处理函数。
func respondJSON(status int, content string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, content)
	}
}

func TestGetServerInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		assert.Equal(t, "/serverinfo", request.URL.Path)
		assert.Equal(t, http.MethodGet, request.Method)
		_, _ = io.WriteString(writer, `<?xml version="1.0" encoding="utf-8"?><root status_code="200"><hostname>DeskLink</hostname><appversion>7.1.431.-1</appversion><uniqueid>ABC</uniqueid><HttpsPort>48984</HttpsPort><ServerCodecModeSupport>259</ServerCodecModeSupport><MaxLumaPixelsHEVC>1869449984</MaxLumaPixelsHEVC><PairStatus>1</PairStatus><currentgame>0</currentgame><state>SUNSHINE_SERVER_FREE</state></root>`)
	}))
	defer server.Close()

	client := NewClient(ClientOptions{ServerInfoURL: server.URL})

	info, err := client.GetServerInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, ServerInfo{
		Hostname:               "DeskLink",
		AppVersion:             "7.1.431.-1",
		UniqueID:               "ABC",
		HTTPSPort:              48984,
		ServerCodecModeSupport: 259,
		MaxLumaPixelsHEVC:      1869449984,
		PairStatus:             1,
		CurrentGame:            0,
		State:                  "SUNSHINE_SERVER_FREE",
	}, info)
}

func TestGetServerInfoFailures(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{name: "HTTP 500", status: 500, body: "boom", wantErr: ErrAPIRejected},
		{name: "XML 状态码非 200", status: 200, body: `<root status_code="404" status_message="not found"></root>`, wantErr: ErrAPIRejected},
		{name: "不是 XML", status: 200, body: "plain text"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(respondJSON(testCase.status, testCase.body))
			defer server.Close()

			_, err := NewClient(ClientOptions{ServerInfoURL: server.URL}).GetServerInfo(context.Background())

			require.Error(t, err)

			if testCase.wantErr != nil {
				require.ErrorIs(t, err, testCase.wantErr)
			}
		})
	}
}

func TestGetServerInfoConnectionRefused(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := server.URL
	server.Close()

	_, err := NewClient(ClientOptions{ServerInfoURL: address}).GetServerInfo(context.Background())

	require.Error(t, err)
}

func TestGetServerInfoHonorsContextCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := NewClient(ClientOptions{ServerInfoURL: server.URL}).GetServerInfo(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestSubmitPinSendsExpectedRequest(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	err := fixture.client.SubmitPin(context.Background(), SubmitPinRequest{
		PairingID: "pair-1",
		PIN:       "0427",
		Name:      "我的 MacBook",
	})
	require.NoError(t, err)

	request := fixture.lastRequest(t)
	assert.Equal(t, http.MethodPost, request.Method)
	assert.Equal(t, "/api/pin", request.Path)
	assert.Equal(t, "application/json", request.Type)
	assert.Equal(t, "desklink", request.Username)
	assert.Equal(t, "secret-pass", request.Password)

	var body map[string]string

	require.NoError(t, json.Unmarshal([]byte(request.Body), &body))
	assert.Equal(t, map[string]string{
		"pairing_id": "pair-1",
		"pin":        "0427",
		"name":       "我的 MacBook",
	}, body)
}

func TestSubmitPinWaitsForPairingCompletionBeyondClientTimeout(t *testing.T) {
	fixture := newAdminFixture(t, func(writer http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		respondJSON(200, `{"status":true}`)(writer, nil)
	})
	client := newShortTimeoutClient(t, fixture, 100*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := client.SubmitPin(ctx, SubmitPinRequest{PairingID: "p", PIN: "1234", Name: "n"})

	require.NoError(t, err, "Sunshine 在配对全部完成后才响应 /api/pin，不能按通用请求超时判失败")
}

func TestSubmitPinStillHonorsCallerDeadline(t *testing.T) {
	fixture := newAdminFixture(t, func(writer http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Second)
		respondJSON(200, `{"status":true}`)(writer, nil)
	})
	client := newShortTimeoutClient(t, fixture, 5*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := client.SubmitPin(ctx, SubmitPinRequest{PairingID: "p", PIN: "1234", Name: "n"})

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// newShortTimeoutClient 创建连接同一测试服务端、通用请求超时为 timeout 的客户端。
func newShortTimeoutClient(t *testing.T, fixture *adminFixture, timeout time.Duration) *Client {
	t.Helper()

	certFile := filepath.Join(t.TempDir(), "cacert.pem")
	writeCertificateFile(t, certFile, fixture.server.Certificate().Raw)

	return NewClient(ClientOptions{
		WebUIURL: fixture.server.URL,
		Username: "desklink",
		Password: "secret-pass",
		CertFile: certFile,
		Timeout:  timeout,
	})
}

func TestSubmitPinRejectsInvalidArgumentsWithoutRequest(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	cases := []struct {
		name    string
		request SubmitPinRequest
		wantErr error
	}{
		{name: "PIN 3 位", request: SubmitPinRequest{PairingID: "p", PIN: "123", Name: "n"}, wantErr: ErrInvalidPin},
		{name: "PIN 5 位", request: SubmitPinRequest{PairingID: "p", PIN: "12345", Name: "n"}, wantErr: ErrInvalidPin},
		{name: "PIN 含字母", request: SubmitPinRequest{PairingID: "p", PIN: "12a4", Name: "n"}, wantErr: ErrInvalidPin},
		{name: "PIN 为空", request: SubmitPinRequest{PairingID: "p", PIN: "", Name: "n"}, wantErr: ErrInvalidPin},
		{name: "PIN 带换行", request: SubmitPinRequest{PairingID: "p", PIN: "1234\n", Name: "n"}, wantErr: ErrInvalidPin},
		{name: "PairingID 为空", request: SubmitPinRequest{PIN: "1234", Name: "n"}, wantErr: ErrInvalidArgument},
		{name: "客户端名为空", request: SubmitPinRequest{PairingID: "p", PIN: "1234"}, wantErr: ErrInvalidArgument},
		{name: "客户端名超过 128 字节", request: SubmitPinRequest{PairingID: "p", PIN: "1234", Name: strings.Repeat("a", 129)}, wantErr: ErrInvalidArgument},
		{name: "客户端名按字节计数", request: SubmitPinRequest{PairingID: "p", PIN: "1234", Name: strings.Repeat("中", 43)}, wantErr: ErrInvalidArgument},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := fixture.client.SubmitPin(context.Background(), testCase.request)

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}

	assert.Equal(t, 0, fixture.requestCount())
}

func TestSubmitPinAcceptsBoundaryNames(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	for _, name := range []string{"n", strings.Repeat("a", 128), strings.Repeat("中", 42)} {
		err := fixture.client.SubmitPin(context.Background(), SubmitPinRequest{PairingID: "p", PIN: "0000", Name: name})

		require.NoError(t, err, len(name))
	}
}

func TestSubmitPinReportsRejection(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		wantMessage string
	}{
		{name: "状态码 400", status: 400, body: `{"status":false}`, wantMessage: "400"},
		{name: "状态码 401", status: 401, body: "", wantMessage: "401"},
		{name: "布尔 false", status: 200, body: `{"status":false,"error":"no such pairing"}`, wantMessage: "no such pairing"},
		{name: "字符串 false", status: 200, body: `{"status":"false"}`},
		{name: "大写字符串 False", status: 200, body: `{"status":"False"}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newAdminFixture(t, respondJSON(testCase.status, testCase.body))

			err := fixture.client.SubmitPin(context.Background(), SubmitPinRequest{PairingID: "p", PIN: "1234", Name: "n"})

			require.ErrorIs(t, err, ErrAPIRejected)
			assert.Contains(t, err.Error(), testCase.wantMessage)
			assert.NotContains(t, err.Error(), "secret-pass")
		})
	}
}

func TestAdminCallsAcceptStatusVariants(t *testing.T) {
	for _, body := range []string{`{"status":true}`, `{"status":"true"}`, `{}`, ``, `not json`} {
		fixture := newAdminFixture(t, respondJSON(200, body))

		require.NoError(t, fixture.client.UnpairAllClients(context.Background()), body)
	}
}

// realPendingID 与 realOlderPendingID 取自 Sunshine 真实响应的 32 位十六进制编号格式。
const (
	realPendingID      = "6c4f0123fd49cff8c4567d9a33b6e257"
	realOlderPendingID = "d7fa1cadbbed01237d279b00c94df24a"
)

func TestListPendingPairings(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []PendingPairing
	}{
		{
			name: "真实响应单个待配对请求",
			body: `{"pairings":[{"address":"127.0.0.1","id":"` + realPendingID + `","name":"roth"}]}`,
			want: []PendingPairing{{PairingID: realPendingID, Name: "roth", Address: "127.0.0.1"}},
		},
		{
			name: "真实响应旧请求在前新请求在后",
			body: `{"pairings":[{"address":"127.0.0.1","id":"` + realOlderPendingID + `","name":"roth"},{"address":"127.0.0.1","id":"` + realPendingID + `","name":"roth"}]}`,
			want: []PendingPairing{{PairingID: realOlderPendingID, Name: "roth", Address: "127.0.0.1"}, {PairingID: realPendingID, Name: "roth", Address: "127.0.0.1"}},
		},
		{
			name: "分支响应带客户端 unique_id",
			body: `{"pairings":[{"address":"100.64.0.2","id":"` + realPendingID + `","name":"roth","unique_id":"c10cd87664bb3d6c"}]}`,
			want: []PendingPairing{{PairingID: realPendingID, Name: "roth", Address: "100.64.0.2", UniqueID: "c10cd87664bb3d6c"}},
		},
		{name: "没有待配对请求", body: `{"pairings":[]}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newAdminFixture(t, respondJSON(200, testCase.body))

			got, err := fixture.client.ListPendingPairings(context.Background())
			require.NoError(t, err)
			assert.Equal(t, testCase.want, got)

			request := fixture.lastRequest(t)
			assert.Equal(t, http.MethodGet, request.Method)
			assert.Equal(t, "/api/pin", request.Path)
			assert.Empty(t, request.Body)
		})
	}
}

func TestListPendingPairingsRejectsUnexpectedResponses(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "空响应体", body: ``},
		{name: "非法 JSON", body: `{"pairings":`},
		{name: "不是 JSON", body: `not json`},
		{name: "缺少 pairings 字段", body: `{"status":true}`},
		{name: "旧字段名 pairing_id 不被识别", body: `{"pairings":[{"pairing_id":"` + realPendingID + `","name":"roth"}]}`},
		{name: "元素缺少 id", body: `{"pairings":[{"address":"127.0.0.1","name":"roth"}]}`},
		{name: "pairings 为 null", body: `{"pairings":null}`},
		{name: "pairings 不是数组", body: `{"pairings":"oops"}`},
		{name: "顶层数组", body: `[{"id":"` + realPendingID + `","name":"roth"}]`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newAdminFixture(t, respondJSON(200, testCase.body))

			got, err := fixture.client.ListPendingPairings(context.Background())

			require.ErrorIs(t, err, ErrUnexpectedResponse)
			assert.NotErrorIs(t, err, ErrAPIRejected)
			assert.Empty(t, got)
		})
	}
}

func TestListPendingPairingsReportsAPIRejection(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "业务 status 为 false", status: 200, body: `{"status":false,"error":"busy","pairings":[]}`},
		{name: "业务 status 为字符串 false", status: 200, body: `{"status":"false"}`},
		{name: "状态码 401", status: 401, body: ``},
		{name: "状态码 500", status: 500, body: `{"pairings":[]}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newAdminFixture(t, respondJSON(testCase.status, testCase.body))

			got, err := fixture.client.ListPendingPairings(context.Background())

			require.ErrorIs(t, err, ErrAPIRejected)
			assert.Empty(t, got)
		})
	}
}

func TestListClients(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":"true","named_certs":[{"name":"Laptop","uuid":"u-1"},{"name":"Phone","uuid":"u-2"}]}`))

	clients, err := fixture.client.ListClients(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []PairedClient{{Name: "Laptop", UUID: "u-1"}, {Name: "Phone", UUID: "u-2"}}, clients)
	assert.Equal(t, "/api/clients/list", fixture.lastRequest(t).Path)
	assert.Equal(t, http.MethodGet, fixture.lastRequest(t).Method)
}

func TestListClientsEmpty(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":"true","named_certs":[]}`))

	clients, err := fixture.client.ListClients(context.Background())
	require.NoError(t, err)

	assert.Empty(t, clients)
}

func TestUnpairClient(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	require.NoError(t, fixture.client.UnpairClient(context.Background(), "u-1"))

	request := fixture.lastRequest(t)
	assert.Equal(t, http.MethodPost, request.Method)
	assert.Equal(t, "/api/clients/unpair", request.Path)
	assert.JSONEq(t, `{"uuid":"u-1"}`, request.Body)
}

func TestUnpairClientRejectsEmptyUUID(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	require.ErrorIs(t, fixture.client.UnpairClient(context.Background(), ""), ErrInvalidArgument)
	assert.Equal(t, 0, fixture.requestCount())
}

func TestUnpairAllClients(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	require.NoError(t, fixture.client.UnpairAllClients(context.Background()))

	request := fixture.lastRequest(t)
	assert.Equal(t, http.MethodPost, request.Method)
	assert.Equal(t, "/api/clients/unpair-all", request.Path)
}

func TestCloseAppSendsPostWithoutBody(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	require.NoError(t, fixture.client.CloseApp(context.Background()))

	request := fixture.lastRequest(t)
	assert.Equal(t, http.MethodPost, request.Method)
	assert.Equal(t, "/api/apps/close", request.Path)
	assert.Empty(t, request.Body)
	assert.Equal(t, "desklink", request.Username)
	assert.Equal(t, "secret-pass", request.Password)
}

func TestCloseAppReachesFakeSunshine(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	client, err := manager.NewClient()
	require.NoError(t, err)
	require.NoError(t, client.CloseApp(context.Background()))

	closeLog, err := os.ReadFile(filepath.Join(manager.Layout().ConfigDir(), "fake-closes.log"))
	require.NoError(t, err)
	assert.Equal(t, "close\n", string(closeLog), "假 Sunshine 应收到一次 POST /api/apps/close")
}

func TestCloseAppReportsRejection(t *testing.T) {
	statusFalse := newAdminFixture(t, respondJSON(200, `{"status":false,"error":"no session"}`))

	require.ErrorIs(t, statusFalse.client.CloseApp(context.Background()), ErrAPIRejected)

	serverError := newAdminFixture(t, respondJSON(500, `oops`))

	require.ErrorIs(t, serverError.client.CloseApp(context.Background()), ErrAPIRejected)
}

func TestAdminCallsRejectCertificateMismatch(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	otherDir := t.TempDir()
	otherCertPath := filepath.Join(otherDir, "cert.pem")
	_, err := loadOrCreateFakeCertificate(otherCertPath, filepath.Join(otherDir, "key.pem"))
	require.NoError(t, err)

	otherCert, err := os.ReadFile(otherCertPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(fixture.client.options.CertFile, otherCert, 0o600))

	err = fixture.client.UnpairAllClients(context.Background())

	require.ErrorIs(t, err, ErrCertificateMismatch)
	assert.Equal(t, 0, fixture.requestCount(), "证书不一致时不得发送凭据")
}

func TestAdminCallsRejectMissingCertificateFile(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	require.NoError(t, os.Remove(fixture.client.options.CertFile))

	err := fixture.client.UnpairAllClients(context.Background())

	require.ErrorIs(t, err, ErrCertificateMismatch)
	assert.Equal(t, 0, fixture.requestCount())
}

func TestAdminCallsRejectCertificateFileWithoutCertificate(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(200, `{"status":true}`))

	require.NoError(t, os.WriteFile(fixture.client.options.CertFile, []byte("not pem"), 0o600))

	err := fixture.client.UnpairAllClients(context.Background())

	require.ErrorIs(t, err, ErrCertificateMismatch)
}

func TestAdminCallsRejectWrongCredentials(t *testing.T) {
	fixture := newAdminFixture(t, func(writer http.ResponseWriter, request *http.Request) {
		username, password, _ := request.BasicAuth()

		if username != "desklink" || password != "right" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)

			return
		}

		_, _ = io.WriteString(writer, `{"status":true}`)
	})

	err := fixture.client.UnpairAllClients(context.Background())

	require.ErrorIs(t, err, ErrAPIRejected)
	assert.Contains(t, err.Error(), "401")
}

func TestNewClientForPortsUsesLoopbackAddresses(t *testing.T) {
	layout := newTestLayout(t)
	base := pickFreeBase(t)

	portSet, err := derivePortSetForTest(base)
	require.NoError(t, err)

	client := NewClientForPorts(layout, Instance{Username: "desklink", Password: "p"}, portSet)

	assert.Equal(t, "http://127.0.0.1:"+itoa(base), client.options.ServerInfoURL)
	assert.Equal(t, "https://127.0.0.1:"+itoa(base+1), client.options.WebUIURL)
	assert.Equal(t, layout.CertFile(), client.options.CertFile)
}
