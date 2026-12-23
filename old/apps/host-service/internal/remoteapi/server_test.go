// tailnet 接口服务循环的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package remoteapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serveStopTimeout 是等待服务停止的上限。
const serveStopTimeout = 5 * time.Second

func TestServeAnswersRequestsAndStopsOnCancel(t *testing.T) {
	env := newTestEnv(t, false)
	handler, err := NewHandler(Dependencies{
		Verifier: env.verifier,
		Sessions: env.sessions,
		HostInfo: env.provider,
		Settings: env.provider,
	})
	require.NoError(t, err)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Serve(ctx, listener, handler)
	}()

	client := desklinkv1connect.NewHostInfoServiceClient(http.DefaultClient, "http://"+listener.Addr().String())
	response, err := client.GetHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetHostInfoRequest{}))
	require.NoError(t, err)
	assert.Equal(t, "work-mac", response.Msg.GetHostInfo().GetDeviceName())

	cancel()

	select {
	case serveErr := <-done:
		assert.NoError(t, serveErr)
	case <-time.After(serveStopTimeout):
		t.Fatal("取消后服务应停止")
	}
}

func TestServeCancelsActiveStreamWhenStopping(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	requestCtx, cancelRequest := context.WithTimeout(context.Background(), serveStopTimeout)
	defer cancelRequest()

	handlerDone := make(chan struct{})
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		if err := http.NewResponseController(writer).Flush(); err != nil {
			return
		}

		<-request.Context().Done()
		close(handlerDone)
	})
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener, handler)
	}()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, "http://"+listener.Addr().String(), nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()

	cancel()

	select {
	case serveErr := <-done:
		require.NoError(t, serveErr)
	case <-time.After(2 * time.Second):
		t.Fatal("停止服务后，仍未取消在途流请求")
	}

	select {
	case <-handlerDone:
	default:
		t.Fatal("服务返回前应确认请求处理已退出")
	}
}

func TestServeReturnsErrorWhenListenerFails(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())

	err = Serve(context.Background(), listener, http.NewServeMux())

	assert.Error(t, err)
}

func TestRuntimeLifecycleRouteIsNotMountedOnRemoteAPI(t *testing.T) {
	env := newTestEnv(t, false)
	handler, err := NewHandler(Dependencies{
		Verifier: env.verifier,
		Sessions: env.sessions,
		HostInfo: env.provider,
		Settings: env.provider,
	})
	require.NoError(t, err)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, desklinkv1connect.RuntimeLifecycleServiceStopRuntimeProcedure, nil)
	handler.ServeHTTP(response, request)

	require.Equal(t, http.StatusNotFound, response.Code)
}
