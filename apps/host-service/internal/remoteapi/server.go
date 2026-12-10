// 组装 tailnet 接口的路由并在监听器上提供服务
// 创建日期：2026-12-04
// 修改日期：2026-12-10

package remoteapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// readHeaderTimeout 限制读取请求头的时间，防止慢连接占满服务。
const readHeaderTimeout = 10 * time.Second

// shutdownTimeout 是停止服务时等待在途请求结束的时间。
const shutdownTimeout = 5 * time.Second

// ErrInvalidDependencies 表示创建接口时缺少必填依赖。
var ErrInvalidDependencies = errors.New("tailnet 接口依赖无效")

// Dependencies 是 tailnet 接口的依赖，Credentials、Pairing、Certificate、Operator、Files、Clipboard 为可选项，为 nil 时对应能力返回未实现或留空。
type Dependencies struct {
	Verifier         AccountVerifier
	Sessions         *session.Manager
	HostInfo         HostInfoSource
	Settings         RemoteControlSettings
	Credentials      CredentialVerifier
	Pairing          PairingSubmitter
	Certificate      CertificateSource
	SunshinePorts    SunshinePortSource
	Operator         SessionOperator
	Files            FileReceiver
	Clipboard        ClipboardRelay
	Logger           *slog.Logger
	CanAcceptSession func(context.Context) bool

	// StreamCheckInterval 是流式调用检查租约到期的间隔，为 0 时取默认值，测试用它缩短等待。
	StreamCheckInterval time.Duration
}

// NewHandler 创建挂载全部服务的 HTTP 处理器，所有接口都经过鉴权拦截器。
func NewHandler(deps Dependencies) (http.Handler, error) {
	if deps.Verifier == nil || deps.Sessions == nil || deps.HostInfo == nil || deps.Settings == nil {
		return nil, fmt.Errorf("Verifier、Sessions、HostInfo、Settings 不能为空: %w", ErrInvalidDependencies)
	}

	logger := deps.Logger

	if logger == nil {
		logger = slog.Default()
	}

	interceptor := newAuthInterceptor(deps.Verifier, deps.Sessions, logger)

	if deps.StreamCheckInterval > 0 {
		interceptor.streamCheckInterval = deps.StreamCheckInterval
	}

	option := connect.WithInterceptors(interceptor)
	mux := http.NewServeMux()

	mux.Handle(desklinkv1connect.NewHostInfoServiceHandler(&hostInfoService{source: deps.HostInfo}, option))
	mux.Handle(desklinkv1connect.NewSessionServiceHandler(&sessionService{
		sessions:         deps.Sessions,
		settings:         deps.Settings,
		credentials:      deps.Credentials,
		pairing:          deps.Pairing,
		certificate:      deps.Certificate,
		sunshinePorts:    deps.SunshinePorts,
		logger:           logger,
		operator:         deps.Operator,
		canAcceptSession: deps.CanAcceptSession,
	}, option))
	mux.Handle(newClipboardHandler(deps.Clipboard, logger, option))
	mux.Handle(newFileHandler(deps.Files, option))
	mux.Handle(desklinkv1connect.NewWakeServiceHandler(desklinkv1connect.UnimplementedWakeServiceHandler{}, option))

	return mux, nil
}

// newClipboardHandler 创建 ClipboardService 的处理器，relay 为 nil 时所有方法返回未实现。
func newClipboardHandler(relay ClipboardRelay, logger *slog.Logger, option connect.HandlerOption) (string, http.Handler) {
	readLimit := connect.WithReadMaxBytes(transferlimit.ClipboardReadMaxBytes)

	if relay == nil {
		return desklinkv1connect.NewClipboardServiceHandler(desklinkv1connect.UnimplementedClipboardServiceHandler{}, option, readLimit)
	}

	return desklinkv1connect.NewClipboardServiceHandler(&clipboardService{relay: relay, logger: logger}, option, readLimit)
}

// newFileHandler 创建 FileService 的处理器，receiver 为 nil 时所有方法返回未实现。
func newFileHandler(receiver FileReceiver, option connect.HandlerOption) (string, http.Handler) {
	readLimit := connect.WithReadMaxBytes(transferlimit.FileReadMaxBytes)

	if receiver == nil {
		return desklinkv1connect.NewFileServiceHandler(desklinkv1connect.UnimplementedFileServiceHandler{}, option, readLimit)
	}

	return desklinkv1connect.NewFileServiceHandler(&fileService{receiver: receiver}, option, readLimit)
}

// Serve 在监听器上提供服务直到 ctx 取消，取消在途请求后等待处理完成，并返回停止错误。
// 同时接受 HTTP/1.1 与 HTTP/2（明文与 TLS 监听器均可），双向流（剪贴板）需要 HTTP/2。
func Serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)
	protocols.SetUnencryptedHTTP2(true)

	server := &http.Server{
		Handler:           handler,
		Protocols:         protocols,
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	serveErrors := make(chan error, 1)

	go func() {
		serveErrors <- server.Serve(listener)
	}()

	select {
	case err := <-serveErrors:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		shutdownErr = errors.Join(shutdownErr, server.Close())
	}

	if err := <-serveErrors; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.Join(shutdownErr, err)
	}

	return shutdownErr
}
