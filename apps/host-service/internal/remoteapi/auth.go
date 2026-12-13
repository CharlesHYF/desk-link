// tailnet 接口的鉴权拦截器，按调用的接口决定需要同账号还是会话令牌
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package remoteapi

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// streamSessionCheckInterval 是流式调用检查会话租约是否到期的间隔，租约回收发生在下一次访问时。
const streamSessionCheckInterval = time.Second

// errSessionEnded 是流式调用因会话结束被取消时记录的原因。
var errSessionEnded = errors.New("会话已结束")

// SessionTokenHeader 是会话内调用携带会话令牌的请求头。
const SessionTokenHeader = "x-desklink-session-token"

// accessPolicy 是一个接口要求的调用方身份。
type accessPolicy int

// 接口访问策略取值，未登记的接口一律拒绝。
const (
	accessDenied accessPolicy = iota
	accessPublic
	accessSameAccountOrToken
	accessToken
	accessSameAccount
)

// accessPolicies 登记每个接口的访问策略，RequestSession 与 CreateAuthChallenge 自行校验凭据，GetDeviceIdentity 只返回公开信息，所以对传输层公开。
var accessPolicies = map[string]accessPolicy{
	desklinkv1connect.SessionServiceRequestSessionProcedure:      accessPublic,
	desklinkv1connect.SessionServiceGetDeviceIdentityProcedure:   accessPublic,
	desklinkv1connect.SessionServiceCreateAuthChallengeProcedure: accessPublic,
	desklinkv1connect.HostInfoServiceGetHostInfoProcedure:        accessSameAccountOrToken,
	desklinkv1connect.HostInfoServiceWatchHostInfoProcedure:      accessSameAccountOrToken,
	desklinkv1connect.SessionServiceSubmitPairingPinProcedure:    accessToken,
	desklinkv1connect.SessionServiceSwitchDisplayProcedure:       accessToken,
	desklinkv1connect.SessionServiceSetPrivacyModeProcedure:      accessToken,
	desklinkv1connect.SessionServiceEndSessionProcedure:          accessToken,
	desklinkv1connect.SessionServiceHeartbeatProcedure:           accessToken,
	desklinkv1connect.ClipboardServiceSyncProcedure:              accessToken,
	desklinkv1connect.FileServicePrepareUploadProcedure:          accessToken,
	desklinkv1connect.FileServiceUploadProcedure:                 accessToken,
	desklinkv1connect.FileServiceDownloadProcedure:               accessToken,
	desklinkv1connect.WakeServiceWakePeerProcedure:               accessSameAccount,
}

// callerKey 是调用方信息在 context 中的键。
type callerKey struct{}

// caller 是鉴权后附在请求 context 上的调用方信息。
type caller struct {
	IsSameAccount bool
	Identity      tailnet.PeerIdentity
	Session       *session.Session
	RemoteAddr    string
}

// authInterceptor 对每个请求核验来源并检查接口访问策略。
type authInterceptor struct {
	verifier AccountVerifier
	sessions *session.Manager
	logger   *slog.Logger

	streamCheckInterval time.Duration
}

// newAuthInterceptor 创建鉴权拦截器。
func newAuthInterceptor(verifier AccountVerifier, sessions *session.Manager, logger *slog.Logger) *authInterceptor {
	return &authInterceptor{
		verifier: verifier,
		sessions: sessions,
		logger:   logger,

		streamCheckInterval: streamSessionCheckInterval,
	}
}

// getCaller 读取鉴权拦截器附加的调用方信息，没有时返回空信息。
func getCaller(ctx context.Context) caller {
	info, isFound := ctx.Value(callerKey{}).(caller)

	if !isFound {
		return caller{}
	}

	return info
}

func (interceptor *authInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		authorizedCtx, err := interceptor.authorize(ctx, request.Spec().Procedure, request.Peer().Addr, request.Header().Get(SessionTokenHeader))

		if err != nil {
			return nil, err
		}

		return next(authorizedCtx, request)
	}
}

func (interceptor *authInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (interceptor *authInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		authorizedCtx, err := interceptor.authorize(ctx, conn.Spec().Procedure, conn.Peer().Addr, conn.RequestHeader().Get(SessionTokenHeader))

		if err != nil {
			return err
		}

		info := getCaller(authorizedCtx)

		// 同账号调用方放行不依赖令牌，会话结束不取消它们的流。
		isAuthorizedBySameAccount := accessPolicies[conn.Spec().Procedure] == accessSameAccountOrToken && info.IsSameAccount

		if info.Session == nil || isAuthorizedBySameAccount {
			return next(authorizedCtx, conn)
		}

		streamCtx, cancel := context.WithCancelCause(authorizedCtx)
		defer cancel(nil)

		go interceptor.cancelOnSessionEnd(streamCtx, cancel, info.Session.ID)

		handlerErr := next(streamCtx, conn)

		if errors.Is(context.Cause(streamCtx), errSessionEnded) {
			return connect.NewError(connect.CodeUnauthenticated, errSessionEnded)
		}

		return handlerErr
	}
}

// cancelOnSessionEnd 等到会话结束或租约到期时取消流的 context，流结束后退出。
func (interceptor *authInterceptor) cancelOnSessionEnd(ctx context.Context, cancel context.CancelCauseFunc, sessionID string) {
	ended := interceptor.sessions.WatchEnd(sessionID)
	ticker := time.NewTicker(interceptor.streamCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ended:
			cancel(errSessionEnded)

			return
		case <-ticker.C:
			interceptor.sessions.GetActive()
		case <-ctx.Done():
			return
		}
	}
}

// authorize 核验来源与令牌，按接口的访问策略放行或返回 Connect 错误，放行时返回带调用方信息的 context。
func (interceptor *authInterceptor) authorize(ctx context.Context, procedure string, remoteAddr string, token string) (context.Context, error) {
	info := caller{RemoteAddr: remoteAddr}

	identity, err := interceptor.verifier.VerifySameAccount(ctx, remoteAddr)

	if err == nil {
		info.IsSameAccount = true
		info.Identity = identity
	} else if !errors.Is(err, tailnet.ErrNotSameAccount) && !errors.Is(err, tailnet.ErrPeerNotFound) {
		interceptor.logger.Debug("核验来源账号失败，按非同账号处理", "error", err)
	}

	validated, isTokenValid := interceptor.sessions.ValidateToken(token)

	if isTokenValid {
		info.Session = &validated
	}

	if err := checkAccess(accessPolicies[procedure], info); err != nil {
		return nil, err
	}

	return context.WithValue(ctx, callerKey{}, info), nil
}

// checkAccess 按访问策略检查调用方身份，不满足时返回对应的 Connect 错误。
func checkAccess(policy accessPolicy, info caller) error {
	switch policy {
	case accessPublic:
		return nil
	case accessSameAccountOrToken:
		if info.IsSameAccount || info.Session != nil {
			return nil
		}

		return connect.NewError(connect.CodeUnauthenticated, errors.New("需要同一 Tailscale 账号或有效的会话令牌"))
	case accessToken:
		if info.Session != nil {
			return nil
		}

		return connect.NewError(connect.CodeUnauthenticated, errors.New("需要有效的会话令牌"))
	case accessSameAccount:
		if info.IsSameAccount {
			return nil
		}

		return connect.NewError(connect.CodePermissionDenied, errors.New("连接来源不是同一 Tailscale 账号"))
	default:
		return connect.NewError(connect.CodePermissionDenied, errors.New("接口未开放"))
	}
}
