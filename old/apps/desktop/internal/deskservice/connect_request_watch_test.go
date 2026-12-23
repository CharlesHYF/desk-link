// 验证桌面确认请求经本机流及时送达、重连补推并能在退出时取消订阅
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package deskservice

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

type connectRequestTestHandler struct {
	desklinkv1connect.UnimplementedLocalServiceHandler
	watch func(context.Context, *connect.ServerStream[desklinkv1.WatchConnectRequestsResponse]) error
}

func (handler *connectRequestTestHandler) WatchNodeState(ctx context.Context, _ *connect.Request[desklinkv1.WatchNodeStateRequest], _ *connect.ServerStream[desklinkv1.WatchNodeStateResponse]) error {
	<-ctx.Done()

	return nil
}

func (handler *connectRequestTestHandler) WatchConnectRequests(ctx context.Context, _ *connect.Request[desklinkv1.WatchConnectRequestsRequest], stream *connect.ServerStream[desklinkv1.WatchConnectRequestsResponse]) error {
	return handler.watch(ctx, stream)
}

func newConnectRequestTestService(t *testing.T, handler *connectRequestTestHandler, sleep SleepFunc) (*DeskService, *fakeEmitter) {
	t.Helper()

	const testToken = "confirmation-test-token"

	_, localHandler := desklinkv1connect.NewLocalServiceHandler(handler)
	server := httptest.NewServer(localapi.NewGuard(testToken, localHandler))
	t.Cleanup(server.Close)

	emitter := &fakeEmitter{}
	service := NewDeskService(Options{
		Emitter: emitter,
		Sleep:   sleep,
		ReadDiscovery: func() (localapi.Discovery, error) {
			return localapi.Discovery{
				Address: strings.TrimPrefix(server.URL, "http://"),
				Token:   testToken,
			}, nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		require.NoError(t, service.ServiceShutdown())
	})
	require.NoError(t, service.ServiceStartup(ctx, applicationServiceOptions()))

	return service, emitter
}

func buildPendingConnectMessage(requestID string) *desklinkv1.WatchConnectRequestsResponse {
	return &desklinkv1.WatchConnectRequestsResponse{
		RequestId:       requestID,
		SourceHost:      "192.0.2.1",
		ExpiresAtUnixMs: time.Now().Add(time.Minute).UnixMilli(),
	}
}

func TestWatchConnectRequestsDeliversBeforeStreamEnds(t *testing.T) {
	streamDone := make(chan struct{})
	message := buildPendingConnectMessage("request-a")
	handler := &connectRequestTestHandler{watch: func(ctx context.Context, stream *connect.ServerStream[desklinkv1.WatchConnectRequestsResponse]) error {
		defer close(streamDone)

		if err := stream.Send(message); err != nil {
			return err
		}

		<-ctx.Done()

		return nil
	}}
	service, emitter := newConnectRequestTestService(t, handler, nil)

	emitter.waitForCount(t, EventConnectRequests, 1)
	select {
	case <-streamDone:
		t.Fatal("推送确认请求前已结束订阅")
	default:
	}

	state := service.GetConnectRequests()
	require.Equal(t, ConnectRequestsResponse{
		Revision: 1,
		Pending: &ConnectRequestResponse{
			RequestID:   "request-a",
			SourceHost:  "192.0.2.1",
			ExpiresAtMS: message.GetExpiresAtUnixMs(),
		},
	}, state)
	require.Equal(t, []any{state}, emitter.getNamed(EventConnectRequests))

	shutdownDone := make(chan error, 1)

	go func() {
		shutdownDone <- service.ServiceShutdown()
	}()

	select {
	case err := <-shutdownDone:
		require.NoError(t, err)
	case <-time.After(testWait):
		t.Fatal("确认流等待消息时退出超时")
	}

	select {
	case <-streamDone:
	case <-time.After(testWait):
		t.Fatal("退出后本机确认流仍在运行")
	}

	require.Nil(t, service.GetConnectRequests().Pending)
	require.Len(t, emitter.getNamed(EventConnectRequests), 1)
}

func TestPrepareQuitCancelsConfirmationStreamAndClearsPending(t *testing.T) {
	streamDone := make(chan struct{})
	var connections atomic.Int32
	handler := &connectRequestTestHandler{watch: func(ctx context.Context, stream *connect.ServerStream[desklinkv1.WatchConnectRequestsResponse]) error {
		if connections.Add(1) != 1 {
			t.Error("明确退出后重新订阅了确认流")

			return nil
		}

		defer close(streamDone)

		if err := stream.Send(buildPendingConnectMessage("request-a")); err != nil {
			return err
		}

		<-ctx.Done()

		return nil
	}}
	service, emitter := newConnectRequestTestService(t, handler, nil)
	emitter.waitForCount(t, EventConnectRequests, 1)
	initial := service.GetConnectRequests()
	require.NotNil(t, initial.Pending)
	notifications := make(chan ConnectRequestsResponse, 1)
	service.AddConnectRequestListener(func() { notifications <- service.GetConnectRequests() })

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	require.NoError(t, PrepareQuit(ctx, service, false))

	select {
	case <-streamDone:
	case <-ctx.Done():
		t.Fatal("明确退出后本机确认流仍在运行")
	}

	require.EqualValues(t, 1, connections.Load())
	cleared := service.GetConnectRequests()
	require.Nil(t, cleared.Pending)
	require.Greater(t, cleared.Revision, initial.Revision)
	require.Equal(t, []any{initial, cleared}, emitter.getNamed(EventConnectRequests))

	select {
	case notification := <-notifications:
		require.Equal(t, cleared, notification)
	default:
		t.Fatal("明确退出未清除窗口的待确认提示")
	}
}

func TestPrepareQuitPublishesOneTerminalConfirmationStateAfterResolution(t *testing.T) {
	emitter := &fakeEmitter{}
	service := NewDeskService(Options{Emitter: emitter})
	service.publishConnectRequests(buildPendingConnectMessage("request-a"))
	service.publishConnectRequests(&desklinkv1.WatchConnectRequestsResponse{RequestId: "request-a", IsResolved: true})
	resolved := service.GetConnectRequests()
	require.Nil(t, resolved.Pending)

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	require.NoError(t, PrepareQuit(ctx, service, false))
	require.NoError(t, PrepareQuit(ctx, service, false))

	terminal := service.GetConnectRequests()
	require.Equal(t, ConnectRequestsResponse{Revision: resolved.Revision + 1}, terminal)
	events := emitter.getNamed(EventConnectRequests)
	require.Len(t, events, 3)
	require.Equal(t, terminal, events[2])
}

func TestWatchConnectRequestsReconnectsAndRestoresPending(t *testing.T) {
	closeFirstStream := make(chan struct{})
	retry := make(chan struct{})
	backoffs := make(chan time.Duration, 1)
	var connections atomic.Int32

	handler := &connectRequestTestHandler{watch: func(ctx context.Context, stream *connect.ServerStream[desklinkv1.WatchConnectRequestsResponse]) error {
		if connections.Add(1) == 1 {
			if err := stream.Send(buildPendingConnectMessage("request-old")); err != nil {
				return err
			}

			select {
			case <-closeFirstStream:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		if err := stream.Send(buildPendingConnectMessage("request-during-reconnect")); err != nil {
			return err
		}

		<-ctx.Done()

		return nil
	}}
	service, emitter := newConnectRequestTestService(t, handler, func(ctx context.Context, delay time.Duration) bool {
		select {
		case backoffs <- delay:
		case <-ctx.Done():
			return false
		}

		select {
		case <-retry:
			return true
		case <-ctx.Done():
			return false
		}
	})

	emitter.waitForCount(t, EventConnectRequests, 1)
	require.Equal(t, "request-old", service.GetConnectRequests().Pending.RequestID)
	close(closeFirstStream)
	emitter.waitForCount(t, EventConnectRequests, 2)
	require.Nil(t, service.GetConnectRequests().Pending)

	select {
	case backoff := <-backoffs:
		require.Equal(t, time.Second, backoff)
	case <-time.After(testWait):
		t.Fatal("确认流结束后未安排重连")
	}

	close(retry)
	emitter.waitForCount(t, EventConnectRequests, 3)
	pending := service.GetConnectRequests().Pending
	require.NotNil(t, pending)
	require.Equal(t, "request-during-reconnect", pending.RequestID)
	require.Equal(t, int32(2), connections.Load())
}

func TestWatchConnectRequestsBackoffIsBoundedAndResetsAfterDelivery(t *testing.T) {
	backoffs := make(chan time.Duration, 1)
	retry := make(chan struct{})
	var connections atomic.Int32

	handler := &connectRequestTestHandler{watch: func(_ context.Context, stream *connect.ServerStream[desklinkv1.WatchConnectRequestsResponse]) error {
		if connections.Add(1) == 7 {
			if err := stream.Send(buildPendingConnectMessage("request-after-outage")); err != nil {
				return err
			}
		}

		return connect.NewError(connect.CodeUnavailable, nil)
	}}
	_, emitter := newConnectRequestTestService(t, handler, func(ctx context.Context, delay time.Duration) bool {
		select {
		case backoffs <- delay:
		case <-ctx.Done():
			return false
		}

		select {
		case <-retry:
			return true
		case <-ctx.Done():
			return false
		}
	})

	expectedBackoffs := []time.Duration{
		time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		10 * time.Second,
		10 * time.Second,
		time.Second,
	}

	for index, expected := range expectedBackoffs {
		select {
		case delay := <-backoffs:
			require.Equal(t, expected, delay, "第 %d 次重连", index+1)
		case <-time.After(testWait):
			t.Fatal("确认流未按预期安排重连")
		}

		if index < len(expectedBackoffs)-1 {
			retry <- struct{}{}
		}
	}

	require.Equal(t, int32(7), connections.Load())
	require.Len(t, emitter.getNamed(EventConnectRequests), 8)
}

func TestConnectRequestsDeduplicateAndIgnoreUnrelatedResolution(t *testing.T) {
	emitter := &fakeEmitter{}
	service := NewDeskService(Options{Emitter: emitter})
	request := buildPendingConnectMessage("current-request")
	listenerCalls := 0
	service.AddConnectRequestListener(func() { listenerCalls++ })
	service.publishConnectRequests(request)
	service.publishConnectRequests(request)
	service.publishConnectRequests(&desklinkv1.WatchConnectRequestsResponse{
		RequestId:  "unrelated-request",
		IsResolved: true,
	})

	require.Equal(t, 1, listenerCalls)
	require.Equal(t, "current-request", service.GetConnectRequests().Pending.RequestID)

	service.publishConnectRequests(&desklinkv1.WatchConnectRequestsResponse{
		RequestId:  "current-request",
		IsResolved: true,
	})

	require.Nil(t, service.GetConnectRequests().Pending)
	require.Equal(t, 2, listenerCalls)
	require.Len(t, emitter.getNamed(EventConnectRequests), 3)
}
