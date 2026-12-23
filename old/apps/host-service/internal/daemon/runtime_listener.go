// 在后台认证、启动与停止期间保持本机生命周期接口可用
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/net/netutil"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
)

type runtimeControlServer struct {
	server     *http.Server
	repository localapi.RuntimeRepository
	discovery  localapi.Discovery
	done       chan struct{}
	serveErr   error
	stopOnce   sync.Once
	stopErr    error
}

func startRuntimeControlServer(controller *runtimeController) (*runtimeControlServer, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	token, err := localapi.GenerateToken()
	if err != nil {
		_ = listener.Close()

		return nil, err
	}

	mux := http.NewServeMux()
	controller.mount(mux)

	control := &runtimeControlServer{
		server: &http.Server{
			Handler:           limitRuntimeConnections(localapi.NewGuard(token, mux)),
			ReadHeaderTimeout: time.Second,
			ReadTimeout:       runtimeHTTPTimeout,
			WriteTimeout:      runtimeHTTPTimeout,
			IdleTimeout:       runtimeHTTPTimeout,
		},
		repository: controller.repository,
		discovery:  localapi.Discovery{Address: listener.Addr().String(), Token: token},
		done:       make(chan struct{}),
	}
	control.server.SetKeepAlivesEnabled(false)

	discoveryPath := filepath.Join(control.repository.Directory, localapi.DiscoveryFileName)
	if err := localapi.WriteDiscoveryWithAccess(discoveryPath, control.discovery, control.repository.ResultAccess); err != nil {
		_ = listener.Close()

		return nil, err
	}

	go func() {
		err := control.server.Serve(netutil.LimitListener(listener, 8))
		if !errors.Is(err, http.ErrServerClosed) {
			control.serveErr = err
		}

		close(control.done)
	}()

	return control, nil
}

func (control *runtimeControlServer) waitForAuthentication(ctx context.Context, controller *runtimeController) error {
	waitCtx, cancel := context.WithTimeout(ctx, runtimeActivationAuthTimeout)
	defer cancel()

	select {
	case <-controller.started:
	case <-controller.stopRequested:
	case <-waitCtx.Done():
	case <-control.done:
		return control.serveErr
	}

	return nil
}

func (control *runtimeControlServer) stop(ctx context.Context) error {
	control.stopOnce.Do(func() {
		stopCtx, cancel := context.WithTimeout(ctx, runtimeHTTPTimeout)
		defer cancel()

		shutdownErr := control.server.Shutdown(stopCtx)
		if shutdownErr != nil {
			shutdownErr = errors.Join(shutdownErr, control.server.Close())
		}

		<-control.done
		control.stopErr = errors.Join(shutdownErr, control.serveErr, control.removeDiscovery())
	})

	return control.stopErr
}

func (control *runtimeControlServer) removeDiscovery() error {
	current, err := control.repository.ReadRuntimeDiscovery()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	if current != control.discovery {
		return nil
	}

	return localapi.RemoveDiscovery(filepath.Join(control.repository.Directory, localapi.DiscoveryFileName))
}

func limitRuntimeConnections(next http.Handler) http.Handler {
	active := make(chan struct{}, 8)

	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		select {
		case active <- struct{}{}:
			defer func() { <-active }()
			next.ServeHTTP(writer, request)
		default:
			http.Error(writer, "本机后台控制请求过多", http.StatusServiceUnavailable)
		}
	})
}
