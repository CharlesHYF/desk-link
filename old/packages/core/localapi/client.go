// 本地接口的 ConnectRPC 客户端，自动携带访问令牌
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package localapi

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// tokenInterceptor 给每个请求加上 Authorization 请求头。
type tokenInterceptor struct {
	token string
}

// NewClient 按发现信息创建 LocalService 客户端，httpClient 为 nil 时使用 http.DefaultClient。
func NewClient(httpClient *http.Client, discovery Discovery) desklinkv1connect.LocalServiceClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return desklinkv1connect.NewLocalServiceClient(
		httpClient,
		"http://"+discovery.Address,
		connect.WithInterceptors(&tokenInterceptor{token: discovery.Token}),
	)
}

// NewConnectionClient 按发现信息创建 ConnectionService 客户端，httpClient 为 nil 时使用 http.DefaultClient。
func NewConnectionClient(httpClient *http.Client, discovery Discovery) desklinkv1connect.ConnectionServiceClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return desklinkv1connect.NewConnectionServiceClient(
		httpClient,
		"http://"+discovery.Address,
		connect.WithInterceptors(&tokenInterceptor{token: discovery.Token}),
	)
}

// NewTransferClient 按发现信息创建 LocalTransferService 客户端，httpClient 为 nil 时使用 http.DefaultClient。
// 双向流 SyncClipboard 需要 HTTP/2，调用方应传入 NewH2CHTTPClient 的结果。
func NewTransferClient(httpClient *http.Client, discovery Discovery) desklinkv1connect.LocalTransferServiceClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return desklinkv1connect.NewLocalTransferServiceClient(
		httpClient,
		"http://"+discovery.Address,
		connect.WithInterceptors(&tokenInterceptor{token: discovery.Token}),
		connect.WithReadMaxBytes(transferlimit.ClipboardReadMaxBytes),
	)
}

// NewH2CHTTPClient 创建只使用明文 HTTP/2 的 HTTP 客户端，用于本地接口的双向流调用。
func NewH2CHTTPClient() *http.Client {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)

	return &http.Client{
		Transport: &http.Transport{
			Protocols: protocols,
		},
	}
}

func (interceptor *tokenInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		request.Header().Set("Authorization", bearerPrefix+interceptor.token)

		return next(ctx, request)
	}
}

func (interceptor *tokenInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		conn.RequestHeader().Set("Authorization", bearerPrefix+interceptor.token)

		return conn
	}
}

func (interceptor *tokenInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}
