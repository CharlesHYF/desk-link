// remoteapi 包测试共用的假依赖与测试服务器
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package remoteapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/require"
)

// testFingerprint 是假证书源返回的 SHA-256 指纹。
const testFingerprint = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// fakeVerifier 按开关返回同账号核验结果。
type fakeVerifier struct {
	mu            sync.Mutex
	isSameAccount bool
}

func (verifier *fakeVerifier) VerifySameAccount(_ context.Context, _ string) (tailnet.PeerIdentity, error) {
	verifier.mu.Lock()
	defer verifier.mu.Unlock()

	if verifier.isSameAccount {
		return tailnet.PeerIdentity{LoginName: "owner@example.com", NodeName: "work-mac"}, nil
	}

	return tailnet.PeerIdentity{}, tailnet.ErrNotSameAccount
}

func (verifier *fakeVerifier) setSameAccount(isSameAccount bool) {
	verifier.mu.Lock()
	defer verifier.mu.Unlock()

	verifier.isSameAccount = isSameAccount
}

// fakeCredentials 返回预设的凭据校验结果并记录最近一次调用。
type fakeCredentials struct {
	result       error
	challengeErr error
	lastRequest  CredentialRequest
}

func (credentials *fakeCredentials) GetDeviceCode() string {
	return "541995352"
}

func (credentials *fakeCredentials) CreateChallenge(_ string, _ string) (AuthChallenge, error) {
	if credentials.challengeErr != nil {
		return AuthChallenge{}, credentials.challengeErr
	}

	return AuthChallenge{
		ChallengeID:    "challenge-1",
		Nonce:          []byte("nonce"),
		Salt:           []byte("salt"),
		HostDeviceCode: "541995352",
		Mode:           desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE,
		ExpiresIn:      time.Minute,
	}, nil
}

// VerifyCredential 记录请求，带验证码校验值时按临时验证码匹配，否则按固定密码匹配。
func (credentials *fakeCredentials) VerifyCredential(_ context.Context, request CredentialRequest, checkConnectable func() error) (desklinkv1.AuthMethod, error) {
	credentials.lastRequest = request

	if credentials.result != nil {
		return desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED, credentials.result
	}

	if err := checkConnectable(); err != nil {
		return desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED, err
	}

	if len(request.CodeProof) > 0 {
		return desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, nil
	}

	return desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, nil
}

// fakePairing 记录基线记录与提交的 PIN。
type fakePairing struct {
	result            error
	recordedSessionID string
	recordCount       int
	lastSessionID     string
	lastPin           string
	lastClient        string
	lastUniqueID      string
}

func (pairing *fakePairing) RecordExistingPairings(_ context.Context, sessionID string) {
	pairing.recordedSessionID = sessionID
	pairing.recordCount++
}

func (pairing *fakePairing) SubmitPairingPin(_ context.Context, sessionID string, pin string, clientName string, clientUniqueID string) error {
	pairing.lastSessionID = sessionID
	pairing.lastUniqueID = clientUniqueID
	pairing.lastPin = pin
	pairing.lastClient = clientName

	return pairing.result
}

// fakeCertificate 返回预设的证书指纹。
type fakeCertificate struct {
	fingerprint string
	err         error
}

func (certificate *fakeCertificate) GetCertificateFingerprint() (string, error) {
	return certificate.fingerprint, certificate.err
}

// fakeSunshinePorts 返回预设的 Sunshine 实际基准端口。
type fakeSunshinePorts struct {
	base      int
	isRunning bool
}

func (source *fakeSunshinePorts) GetSunshineActualBase() (int, bool) {
	return source.base, source.isRunning
}

// fakeOperator 记录会话内操作。
type fakeOperator struct {
	result        error
	lastDisplayID string
	lastIsPrivacy bool
}

func (operator *fakeOperator) SwitchDisplay(_ context.Context, displayID string) error {
	operator.lastDisplayID = displayID

	return operator.result
}

func (operator *fakeOperator) SetPrivacyMode(_ context.Context, isEnabled bool) error {
	operator.lastIsPrivacy = isEnabled

	return operator.result
}

// fakeFileReceiver 返回预设结果并记录预检参数与收到的文件内容。
type fakeFileReceiver struct {
	mu              sync.Mutex
	transferID      string
	savedPath       string
	prepareErr      error
	receiveErr      error
	lastSessionID   string
	lastFileCount   uint32
	lastTotalBytes  uint64
	receivedInfo    *desklinkv1.FileInfo
	receivedContent []byte
	receiveSession  string
}

func (receiver *fakeFileReceiver) PrepareUpload(_ context.Context, sessionID string, fileCount uint32, totalBytes uint64) (string, error) {
	receiver.mu.Lock()
	defer receiver.mu.Unlock()

	receiver.lastSessionID = sessionID
	receiver.lastFileCount = fileCount
	receiver.lastTotalBytes = totalBytes

	return receiver.transferID, receiver.prepareErr
}

func (receiver *fakeFileReceiver) ReceiveFile(_ context.Context, sessionID string, info *desklinkv1.FileInfo, nextChunk func() ([]byte, error)) (string, error) {
	receiver.mu.Lock()
	receiver.receiveSession = sessionID
	receiver.receivedInfo = info
	receiveErr := receiver.receiveErr
	receiver.mu.Unlock()

	if receiveErr != nil {
		return "", receiveErr
	}

	for {
		chunk, err := nextChunk()

		receiver.mu.Lock()
		receiver.receivedContent = append(receiver.receivedContent, chunk...)
		receiver.mu.Unlock()

		if errors.Is(err, io.EOF) {
			return receiver.savedPath, nil
		}

		if err != nil {
			return "", err
		}
	}
}

func (receiver *fakeFileReceiver) getReceivedContent() string {
	receiver.mu.Lock()
	defer receiver.mu.Unlock()

	return string(receiver.receivedContent)
}

// fakeClipboardRelay 记录收到的剪贴板消息，启动时发送预设内容，ctx 取消或流结束时返回。
type fakeClipboardRelay struct {
	received   chan *desklinkv1.SyncRequest
	toSend     []*desklinkv1.SyncResponse
	serveError error
}

func newFakeClipboardRelay() *fakeClipboardRelay {
	return &fakeClipboardRelay{received: make(chan *desklinkv1.SyncRequest, 16)}
}

func (relay *fakeClipboardRelay) ServeRemote(ctx context.Context, receive func() (*desklinkv1.SyncRequest, error), send func(*desklinkv1.SyncResponse) error) error {
	for _, response := range relay.toSend {
		if err := send(response); err != nil {
			return err
		}
	}

	if relay.serveError != nil {
		return relay.serveError
	}

	for {
		request, err := receive()

		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return err
		}

		relay.received <- request
	}
}

// fakeClock 是可手动推进的测试时钟。
type fakeClock struct {
	mu      sync.Mutex
	current time.Time
}

func (clock *fakeClock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	return clock.current
}

func (clock *fakeClock) Advance(duration time.Duration) {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	clock.current = clock.current.Add(duration)
}

// fakeLinks 返回预设的对端链路快照。
type fakeLinks struct {
	links []tailnet.PeerLink
}

func (links *fakeLinks) GetLinks() []tailnet.PeerLink {
	return links.links
}

// testEnv 是一个运行中的测试接口服务与它的依赖。
type testEnv struct {
	server      *httptest.Server
	verifier    *fakeVerifier
	sessions    *session.Manager
	clock       *fakeClock
	provider    *hostinfo.Provider
	credentials *fakeCredentials
	deps        Dependencies
	pairing     *fakePairing
	certificate *fakeCertificate
	ports       *fakeSunshinePorts
	operator    *fakeOperator
	store       *records.Store
	links       *fakeLinks
	files       *fakeFileReceiver
	clipboard   *fakeClipboardRelay
}

// newTestEnv 创建测试服务，默认来源是同账号，withOptional 为 true 时接入凭据、配对、会话操作、文件接收与剪贴板转发假实现。
func newTestEnv(t *testing.T, withOptional bool) *testEnv {
	t.Helper()

	clock := &fakeClock{current: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	env := &testEnv{
		verifier:    &fakeVerifier{isSameAccount: true},
		clock:       clock,
		sessions:    session.NewManagerWithLease(session.DefaultLeaseDuration, clock.Now),
		provider:    hostinfo.NewProvider("work-mac"),
		credentials: &fakeCredentials{},
		pairing:     &fakePairing{},
		certificate: &fakeCertificate{fingerprint: testFingerprint},
		ports:       &fakeSunshinePorts{base: 41989, isRunning: true},
		operator:    &fakeOperator{},
		links:       &fakeLinks{},
		files:       &fakeFileReceiver{transferID: "transfer-1", savedPath: "/receive/a.txt"},
		clipboard:   newFakeClipboardRelay(),
	}
	store, err := records.New(records.Options{})
	require.NoError(t, err)

	env.store = store
	env.sessions.SetEndHandler(store.HandleSessionEnd)
	env.sessions.SetReplaceHandler(store.HandleSessionReplaced)

	deps := Dependencies{
		Verifier: env.verifier,
		Sessions: env.sessions,
		HostInfo: env.provider,
		Settings: env.provider,

		StreamCheckInterval: 10 * time.Millisecond,
	}

	if withOptional {
		deps.Credentials = env.credentials
		deps.Pairing = env.pairing
		deps.Certificate = env.certificate
		deps.SunshinePorts = env.ports
		deps.Operator = env.operator
		deps.Files = env.files
		deps.Clipboard = env.clipboard
	}

	env.deps = deps
	baseHandler, err := NewHandler(deps)
	require.NoError(t, err)

	handler := WithRecording(baseHandler, RecordingOptions{
		Recorder: store,
		Links:    env.links,
	})
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	env.server = httptest.NewUnstartedServer(handler)
	env.server.Config.Protocols = protocols
	env.server.Start()
	t.Cleanup(env.server.Close)

	return env
}

func (env *testEnv) fileClient() desklinkv1connect.FileServiceClient {
	return desklinkv1connect.NewFileServiceClient(httpClientForTest(), env.server.URL)
}

func (env *testEnv) clipboardClient() desklinkv1connect.ClipboardServiceClient {
	return desklinkv1connect.NewClipboardServiceClient(httpClientForTest(), env.server.URL)
}

// withToken 返回携带会话令牌的请求。
func withToken[T any](message *T, token string) *connect.Request[T] {
	request := connect.NewRequest(message)

	if token != "" {
		request.Header().Set(SessionTokenHeader, token)
	}

	return request
}

func (env *testEnv) sessionClient() desklinkv1connect.SessionServiceClient {
	return desklinkv1connect.NewSessionServiceClient(http.DefaultClient, env.server.URL)
}

func (env *testEnv) hostInfoClient() desklinkv1connect.HostInfoServiceClient {
	return desklinkv1connect.NewHostInfoServiceClient(http.DefaultClient, env.server.URL)
}

// requireCode 断言错误是指定的 Connect 错误码。
func requireCode(t *testing.T, err error, code connect.Code) {
	t.Helper()

	require.Error(t, err)

	var connectErr *connect.Error

	require.True(t, errors.As(err, &connectErr), "不是 Connect 错误: %v", err)
	require.Equal(t, code, connectErr.Code(), connectErr.Error())
}

// openSession 以同账号方式申请会话并返回编号与令牌。
func (env *testEnv) openSession(t *testing.T) (string, string) {
	t.Helper()

	response, err := env.sessionClient().RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "home-pc",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))
	require.NoError(t, err)

	return response.Msg.GetSessionId(), response.Msg.GetSessionToken()
}

// openSessionAsSameAccount 临时切换为同账号申请会话，结束后恢复原来的来源身份。
func openSessionAsSameAccount(t *testing.T, env *testEnv) (string, string) {
	t.Helper()

	env.verifier.setSameAccount(true)
	defer env.verifier.setSameAccount(false)

	return env.openSession(t)
}

// httpClientForTest 返回支持明文 HTTP/2 的客户端，双向流需要 HTTP/2。
func httpClientForTest() *http.Client {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)

	return &http.Client{Transport: &http.Transport{Protocols: protocols}}
}
