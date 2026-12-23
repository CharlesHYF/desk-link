// 鉴权拦截器与访问策略的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package remoteapi

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryRemoteMethodHasAccessPolicy(t *testing.T) {
	files := []protoreflect.FileDescriptor{
		desklinkv1.File_desklink_v1_host_info_proto,
		desklinkv1.File_desklink_v1_session_proto,
		desklinkv1.File_desklink_v1_clipboard_proto,
		desklinkv1.File_desklink_v1_file_proto,
		desklinkv1.File_desklink_v1_wake_proto,
	}

	for _, file := range files {
		services := file.Services()

		for serviceIndex := range services.Len() {
			service := services.Get(serviceIndex)
			methods := service.Methods()

			for methodIndex := range methods.Len() {
				procedure := "/" + string(service.FullName()) + "/" + string(methods.Get(methodIndex).Name())

				assert.NotEqual(t, accessDenied, accessPolicies[procedure], "接口 %s 没有登记访问策略", procedure)
			}
		}
	}
}

func TestLocalServiceIsNotRegisteredInRemotePolicies(t *testing.T) {
	_, isRegistered := accessPolicies[desklinkv1connect.LocalServiceLoginProcedure]

	assert.False(t, isRegistered, "本地接口不能经 tailnet 暴露")
}

func TestUnregisteredProcedureIsDenied(t *testing.T) {
	err := checkAccess(accessPolicies["/desklink.v1.Unknown/Method"], caller{IsSameAccount: true})

	requireCode(t, err, connect.CodePermissionDenied)
}

func TestHostInfoRequiresSameAccountOrToken(t *testing.T) {
	env := newTestEnv(t, false)
	env.verifier.setSameAccount(false)
	_, token := openSessionAsSameAccount(t, env)

	_, err := env.hostInfoClient().GetHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetHostInfoRequest{}))
	requireCode(t, err, connect.CodeUnauthenticated)

	_, err = env.hostInfoClient().GetHostInfo(context.Background(), withToken(&desklinkv1.GetHostInfoRequest{}, "wrong-token"))
	requireCode(t, err, connect.CodeUnauthenticated)

	response, err := env.hostInfoClient().GetHostInfo(context.Background(), withToken(&desklinkv1.GetHostInfoRequest{}, token))
	require.NoError(t, err)
	assert.Equal(t, "work-mac", response.Msg.GetHostInfo().GetDeviceName())
}

func TestHostInfoAllowsSameAccountWithoutToken(t *testing.T) {
	env := newTestEnv(t, false)

	response, err := env.hostInfoClient().GetHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetHostInfoRequest{}))

	require.NoError(t, err)
	assert.True(t, response.Msg.GetHostInfo().GetIsRemoteControlAllowed())
}

func TestWatchHostInfoRejectsAnonymousCaller(t *testing.T) {
	env := newTestEnv(t, false)
	env.verifier.setSameAccount(false)

	stream, err := env.hostInfoClient().WatchHostInfo(context.Background(), connect.NewRequest(&desklinkv1.WatchHostInfoRequest{}))
	require.NoError(t, err)

	assert.False(t, stream.Receive())
	requireCode(t, stream.Err(), connect.CodeUnauthenticated)
}

func TestSessionOperationsRequireToken(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, _ := env.openSession(t)
	client := env.sessionClient()

	_, err := client.EndSession(context.Background(), connect.NewRequest(&desklinkv1.EndSessionRequest{SessionId: sessionID}))
	requireCode(t, err, connect.CodeUnauthenticated)

	_, err = client.Heartbeat(context.Background(), connect.NewRequest(&desklinkv1.HeartbeatRequest{SessionId: sessionID}))
	requireCode(t, err, connect.CodeUnauthenticated)

	_, err = client.SwitchDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchDisplayRequest{SessionId: sessionID, DisplayId: "1"}))
	requireCode(t, err, connect.CodeUnauthenticated)

	_, err = client.SetPrivacyMode(context.Background(), connect.NewRequest(&desklinkv1.SetPrivacyModeRequest{SessionId: sessionID}))
	requireCode(t, err, connect.CodeUnauthenticated)

	_, err = client.SubmitPairingPin(context.Background(), connect.NewRequest(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "1234", ClientName: "home-pc"}))
	requireCode(t, err, connect.CodeUnauthenticated)
}

func TestWakePeerRequiresSameAccount(t *testing.T) {
	env := newTestEnv(t, false)
	client := desklinkv1connect.NewWakeServiceClient(httpClientForTest(), env.server.URL)

	_, err := client.WakePeer(context.Background(), connect.NewRequest(&desklinkv1.WakePeerRequest{MacAddress: "aa:bb:cc:dd:ee:ff"}))
	requireCode(t, err, connect.CodeUnimplemented)

	env.verifier.setSameAccount(false)

	_, err = client.WakePeer(context.Background(), connect.NewRequest(&desklinkv1.WakePeerRequest{MacAddress: "aa:bb:cc:dd:ee:ff"}))
	requireCode(t, err, connect.CodePermissionDenied)
}

func TestClipboardAndFileRequireTokenThenReportUnimplemented(t *testing.T) {
	env := newTestEnv(t, false)
	_, token := env.openSession(t)
	clipboard := desklinkv1connect.NewClipboardServiceClient(httpClientForTest(), env.server.URL)
	files := desklinkv1connect.NewFileServiceClient(httpClientForTest(), env.server.URL)

	stream, err := files.Download(context.Background(), connect.NewRequest(&desklinkv1.DownloadRequest{RelativePath: "a.txt"}))
	require.NoError(t, err)
	assert.False(t, stream.Receive())
	requireCode(t, stream.Err(), connect.CodeUnauthenticated)

	authorized := connect.NewRequest(&desklinkv1.DownloadRequest{RelativePath: "a.txt"})
	authorized.Header().Set(SessionTokenHeader, token)
	stream, err = files.Download(context.Background(), authorized)
	require.NoError(t, err)
	assert.False(t, stream.Receive())
	requireCode(t, stream.Err(), connect.CodeUnimplemented)

	bidi := clipboard.Sync(context.Background())
	bidi.RequestHeader().Set(SessionTokenHeader, token)
	_ = bidi.Send(&desklinkv1.SyncRequest{ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, Content: []byte("hi")})
	_, err = bidi.Receive()
	requireCode(t, err, connect.CodeUnimplemented)
}

func TestNewHandlerRejectsMissingDependencies(t *testing.T) {
	_, err := NewHandler(Dependencies{})

	assert.ErrorIs(t, err, ErrInvalidDependencies)
}

func TestPrepareUploadRequiresSessionToken(t *testing.T) {
	assert.Equal(t, accessToken, accessPolicies[desklinkv1connect.FileServicePrepareUploadProcedure])
}

func TestLocalTransferServiceIsNotRegisteredInRemotePolicies(t *testing.T) {
	_, isRegistered := accessPolicies[desklinkv1connect.LocalTransferServiceSyncClipboardProcedure]

	assert.False(t, isRegistered, "本地传输接口不能经 tailnet 暴露")
}
