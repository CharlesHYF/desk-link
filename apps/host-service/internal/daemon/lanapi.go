// 被控端局域网接口的监听生命周期，按被控开关与登录状态开启或关闭监听
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package daemon

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"sync"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// lanAccountVerifier 对局域网来源一律判定为非同账号，因为 WhoIs 只按来源 IP 查找，局域网上的来源 IP 可被伪造。
type lanAccountVerifier struct{}

// VerifySameAccount 对任何来源返回非同账号。
func (lanAccountVerifier) VerifySameAccount(_ context.Context, _ string) (tailnet.PeerIdentity, error) {
	return tailnet.PeerIdentity{}, tailnet.ErrNotSameAccount
}

// lanAPIServer 管理局域网接口的监听，可重复开启与关闭，来源一律按非同账号处理。
type lanAPIServer struct {
	logger  *slog.Logger
	handler http.Handler
	address string

	mutex  sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// newLANAPIServer 创建局域网接口，地址为空或创建处理器失败时返回 nil，失败只记录告警。
func newLANAPIServer(logger *slog.Logger, dependencies remoteapi.Dependencies, address string) *lanAPIServer {
	if address == "" {
		return nil
	}

	dependencies.Verifier = lanAccountVerifier{}
	handler, err := remoteapi.NewHandler(dependencies)

	if err != nil {
		logger.Warn("创建局域网接口失败，连接码直连不可用", "error", err)

		return nil
	}

	return &lanAPIServer{
		logger:  logger,
		handler: handler,
		address: address,
	}
}

// Start 在局域网地址上开始监听，已在监听或 ctx 已取消时跳过，监听失败只记录告警。
func (server *lanAPIServer) Start(parentCtx context.Context) {
	server.mutex.Lock()
	defer server.mutex.Unlock()

	if server.cancel != nil || parentCtx.Err() != nil {
		return
	}

	listener, err := net.Listen("tcp", server.address)

	if err != nil {
		server.logger.Warn("监听局域网接口失败，连接码直连不可用", "address", server.address, "error", err)

		return
	}

	ctx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})
	server.cancel = cancel
	server.done = done

	server.logger.Info("局域网接口已开始监听", "address", listener.Addr().String())

	go func() {
		defer close(done)

		if err := remoteapi.Serve(ctx, listener, server.handler); err != nil {
			server.logger.Error("局域网接口异常退出", "error", err)
		}
	}()
}

// Stop 停止监听并等待服务退出，没有在监听时不做任何事。
func (server *lanAPIServer) Stop() {
	server.mutex.Lock()
	cancel := server.cancel
	done := server.done
	server.cancel = nil
	server.done = nil
	server.mutex.Unlock()

	if cancel == nil {
		return
	}

	cancel()
	<-done

	server.logger.Info("局域网接口已停止监听")
}
