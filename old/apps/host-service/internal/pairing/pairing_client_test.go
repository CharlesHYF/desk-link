// 真实 Sunshine 响应格式下从 sunshine.Client 到 Submitter 的配对提交链测试
// 创建日期：2026-12-09
// 修改日期：2026-12-11

package pairing

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
)

// chainOlderPairingID 与 chainNewPairingID 取自 Sunshine 真实响应的 32 位十六进制编号格式。
const (
	chainOlderPairingID = "d7fa1cadbbed01237d279b00c94df24a"
	chainNewPairingID   = "6c4f0123fd49cff8c4567d9a33b6e257"
)

// chainClientName 与 chainPIN 是测试提交的客户端名和占位 PIN。
const (
	chainClientName = "Control Mac"
	chainPIN        = "0427"
)

// chainTimeout 是配对超时，只需大于几次轮询间隔。
const chainTimeout = 400 * time.Millisecond

// chainSunshine 是按真实 Sunshine 管理接口契约响应的 HTTPS 测试服务端。
type chainSunshine struct {
	mutex        sync.Mutex
	getBody      string
	getStatus    int
	postBody     string
	postStatus   int
	postedBodies []map[string]string
	client       *sunshine.Client
}

// newChainSunshine 启动测试服务端并创建核对其证书的真实 sunshine.Client。
func newChainSunshine(t *testing.T) *chainSunshine {
	t.Helper()

	fake := &chainSunshine{
		getBody:    `{"pairings":[]}`,
		getStatus:  http.StatusOK,
		postBody:   `{"status":true}`,
		postStatus: http.StatusOK,
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(fake.serve))
	server.StartTLS()
	t.Cleanup(server.Close)

	certFile := filepath.Join(t.TempDir(), "cacert.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	require.NoError(t, os.WriteFile(certFile, certPEM, 0o600))

	fake.client = sunshine.NewClient(sunshine.ClientOptions{
		WebUIURL: server.URL,
		Username: "desklink",
		Password: "chain-test-password",
		CertFile: certFile,
		Timeout:  2 * time.Second,
	})

	return fake
}

// serve 按 GET 与 POST 返回预设响应，并记录 POST 的请求体。
func (fake *chainSunshine) serve(writer http.ResponseWriter, request *http.Request) {
	content, _ := io.ReadAll(request.Body)

	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if request.URL.Path != "/api/pin" {
		http.NotFound(writer, request)

		return
	}

	if request.Method == http.MethodGet {
		writer.WriteHeader(fake.getStatus)
		_, _ = writer.Write([]byte(fake.getBody))

		return
	}

	var posted map[string]string

	_ = json.Unmarshal(content, &posted)
	fake.postedBodies = append(fake.postedBodies, posted)

	writer.WriteHeader(fake.postStatus)
	_, _ = writer.Write([]byte(fake.postBody))
}

// setPendingList 设置 GET /api/pin 返回的响应体。
func (fake *chainSunshine) setPendingList(body string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.getBody = body
}

// getPosted 返回已收到的 POST 请求体副本。
func (fake *chainSunshine) getPosted() []map[string]string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]map[string]string(nil), fake.postedBodies...)
}

// newChainSubmitter 创建使用真实 sunshine.Client 的提交器。
func newChainSubmitter(fake *chainSunshine) *Submitter {
	return NewSubmitter(func() (SunshineClient, error) {
		return fake.client, nil
	}, Options{Timeout: chainTimeout, PollInterval: 5 * time.Millisecond})
}

// buildPendingBody 按真实响应格式组装包含指定编号的待配对列表。
func buildPendingBody(pairingIDs ...string) string {
	type pendingEntry struct {
		Address string `json:"address"`
		ID      string `json:"id"`
		Name    string `json:"name"`
	}

	entries := make([]pendingEntry, 0, len(pairingIDs))

	for _, pairingID := range pairingIDs {
		entries = append(entries, pendingEntry{Address: "127.0.0.1", ID: pairingID, Name: "roth"})
	}

	content, _ := json.Marshal(map[string][]pendingEntry{"pairings": entries})

	return string(content)
}

func TestChainSubmitsNewPendingWithRealSunshineResponse(t *testing.T) {
	fake := newChainSunshine(t)
	submitter := newChainSubmitter(fake)

	submitter.RecordExistingPairings(context.Background(), testSessionID)
	fake.setPendingList(buildPendingBody(chainNewPairingID))

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

	require.NoError(t, err)
	assert.Equal(t, []map[string]string{{
		"pairing_id": chainNewPairingID,
		"pin":        chainPIN,
		"name":       chainClientName,
	}}, fake.getPosted())
}

func TestChainSubmitsOnlyNewPendingAndKeepsOlderRequest(t *testing.T) {
	fake := newChainSunshine(t)
	fake.setPendingList(buildPendingBody(chainOlderPairingID))

	submitter := newChainSubmitter(fake)
	submitter.RecordExistingPairings(context.Background(), testSessionID)
	fake.setPendingList(buildPendingBody(chainOlderPairingID, chainNewPairingID))

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

	require.NoError(t, err)

	posted := fake.getPosted()
	require.Len(t, posted, 1)
	assert.Equal(t, chainNewPairingID, posted[0]["pairing_id"])
}

func TestChainDoesNotSubmitWhenOnlyOlderPendingExists(t *testing.T) {
	fake := newChainSunshine(t)
	fake.setPendingList(buildPendingBody(chainOlderPairingID))

	submitter := newChainSubmitter(fake)
	submitter.RecordExistingPairings(context.Background(), testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

	require.ErrorIs(t, err, ErrPairingTimeout)
	assert.Empty(t, fake.getPosted())
}

func TestChainWaitsForNewPendingAfterEmptyBaseline(t *testing.T) {
	fake := newChainSunshine(t)
	submitter := newChainSubmitter(fake)

	submitter.RecordExistingPairings(context.Background(), testSessionID)

	go func() {
		time.Sleep(50 * time.Millisecond)
		fake.setPendingList(buildPendingBody(chainNewPairingID))
	}()

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

	require.NoError(t, err)
	assert.Len(t, fake.getPosted(), 1)
}

func TestChainRejectsLegacyPairingIDListWithoutSubmitting(t *testing.T) {
	fake := newChainSunshine(t)
	submitter := newChainSubmitter(fake)

	submitter.RecordExistingPairings(context.Background(), testSessionID)
	fake.setPendingList(`{"pairings":[{"address":"127.0.0.1","pairing_id":"` + chainNewPairingID + `","name":"roth"}]}`)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

	require.ErrorIs(t, err, ErrPairingTimeout)
	require.ErrorIs(t, err, sunshine.ErrUnexpectedResponse)
	assert.Empty(t, fake.getPosted())
}

func TestChainReportsUnexpectedListResponses(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "空响应体", body: ``},
		{name: "非法 JSON", body: `{"pairings":`},
		{name: "缺少 pairings", body: `{"status":true}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fake := newChainSunshine(t)
			fake.setPendingList(testCase.body)

			submitter := newChainSubmitter(fake)

			err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

			require.ErrorIs(t, err, ErrPairingTimeout)
			require.ErrorIs(t, err, sunshine.ErrUnexpectedResponse)
			assert.Empty(t, fake.getPosted())
		})
	}
}

func TestChainReportsListAPIRejection(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "业务 status 为 false", status: http.StatusOK, body: `{"status":false,"error":"busy"}`},
		{name: "状态码 401", status: http.StatusUnauthorized, body: ``},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fake := newChainSunshine(t)
			fake.getStatus = testCase.status
			fake.setPendingList(testCase.body)

			submitter := newChainSubmitter(fake)

			err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

			require.ErrorIs(t, err, ErrPairingTimeout)
			require.ErrorIs(t, err, sunshine.ErrAPIRejected)
			assert.Empty(t, fake.getPosted())
		})
	}
}

func TestChainReportsSubmitRejection(t *testing.T) {
	cases := []struct {
		name       string
		postStatus int
		postBody   string
	}{
		{name: "业务 status 为 false", postStatus: http.StatusOK, postBody: `{"status":false,"error":"no such pairing"}`},
		{name: "状态码 400", postStatus: http.StatusBadRequest, postBody: `{"status":false}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fake := newChainSunshine(t)
			fake.postStatus = testCase.postStatus
			fake.postBody = testCase.postBody

			submitter := newChainSubmitter(fake)

			submitter.RecordExistingPairings(context.Background(), testSessionID)
			fake.setPendingList(buildPendingBody(chainNewPairingID))

			err := submitter.SubmitPairingPin(context.Background(), testSessionID, chainPIN, chainClientName, "")

			require.ErrorIs(t, err, sunshine.ErrAPIRejected)
			assert.NotErrorIs(t, err, ErrPairingTimeout)
			assert.Len(t, fake.getPosted(), 1)
		})
	}
}
