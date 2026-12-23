// 桌面界面经 Wails 绑定调用的 DeskService，转交本机 desk-link 服务的账号、设备与权限操作
// 创建日期：2026-12-06
// 修改日期：2026-12-13

// Package deskservice 在桌面应用 Go 侧持有本地接口令牌，把服务数据与连接流程转交给界面。
package deskservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/transfer"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// errNoLoginURL 表示还没有收到过登录链接。
var errNoLoginURL = errors.New("还没有登录链接，请先点击登录 Tailscale")

// EventEmitter 向界面推送事件，真实实现为 Wails 的事件管理器。
type EventEmitter interface {
	Emit(name string, data ...any) bool
}

// BrowserOpener 用系统浏览器或系统设置打开地址。
type BrowserOpener interface {
	OpenURL(url string) error
}

// NewRunnerFunc 创建 Moonlight 启动器，找不到 Moonlight 时返回错误。
type NewRunnerFunc func() (connector.MoonlightRunner, error)

// SleepFunc 等待 delay 后返回 true，ctx 取消时提前返回 false。
type SleepFunc func(ctx context.Context, delay time.Duration) bool

// FileDialogs 弹出系统原生的文件与文件夹选择对话框，用户取消时返回空结果。
type FileDialogs interface {
	// PickSendPaths 选择待发送的多个文件，isDirectory 为 true 时选择文件夹。
	PickSendPaths(isDirectory bool) ([]string, error)
	// PickDirectory 选择一个文件夹。
	PickDirectory(title string) (string, error)
}

// ResolveHomeDirFunc 获取当前用户的主目录。
type ResolveHomeDirFunc func() (string, error)

// ResolveDownloadsDirFunc 获取当前用户的下载文件夹。
type ResolveDownloadsDirFunc func() (string, error)

// ConnectQuality 是发起连接前算出的画质计划，Selection 为生效选择，Requested 为用户原本选择的画质。
// DisplayID 经 WithQuality 发给被控端，为空表示由被控端选主屏；StreamDisplayID 是被控端实际串流的显示器，只用于会话登记。
type ConnectQuality struct {
	Selection       quality.Selection
	Requested       quality.Selection
	DisplayID       string
	StreamDisplayID string
	IsPrivacyMode   bool
	IsRelay         bool
}

// ErrConnectQualityUnavailable 表示按 IP 直连时会话建立前读取不到对端显示器与解码能力，按默认画质连接属于预期。
var ErrConnectQualityUnavailable = errors.New("按 IP 直连时会话建立前无法读取对端显示器与解码能力")

// SessionQuality 为界面连接流程提供画质计划与会话期间的画质监视，由 streaming.Service 实现。
type SessionQuality interface {
	// BuildConnectQuality 读取该设备的保存设置、显示器与链路并算出连接用的画质计划。
	BuildConnectQuality(ctx context.Context, deviceID string) (ConnectQuality, error)
	// WatchSession 登记会话并监视链路变化，阻塞到 ctx 取消，退出时删除会话登记。
	WatchSession(ctx context.Context, deviceID string, session *connector.ActiveConnection, plan ConnectQuality)
}

// Options 是 DeskService 的可注入依赖，除 Emitter 与 Browser 外都有默认实现。
// Quality 为空时连接不带画质参数，ClipboardAccess 为空表示不启动剪贴板同步，Dialogs 为空时选择对话框方法返回错误。
type Options struct {
	Emitter         EventEmitter
	Browser         BrowserOpener
	ReadDiscovery   ReadDiscoveryFunc
	NewClients      NewClientsFunc
	NewRunner       NewRunnerFunc
	Sleep           SleepFunc
	Quality         SessionQuality
	Logger          *slog.Logger
	GOOS            string
	ClipboardAccess clipboard.Access
	ClipboardClock  clipboard.Clock
	Dialogs         FileDialogs
	ResolveHomeDir  ResolveHomeDirFunc

	ResolveDownloadsDir ResolveDownloadsDirFunc
}

// DeskService 是暴露给界面的 Wails 服务，Wails 绑定名与方法名是界面的调用契约，不得改名。
type DeskService struct {
	emitter      EventEmitter
	browser      BrowserOpener
	provider     *clientProvider
	newRunner    NewRunnerFunc
	sleep        SleepFunc
	quality      SessionQuality
	logger       *slog.Logger
	goos         string
	dialogs      FileDialogs
	downloadsDir ResolveDownloadsDirFunc
	clipboard    *clipboard.Agent
	sender       *transfer.Sender

	// emitMutex 让关闭等待进行中的推送结束，ServiceShutdown 返回后不再推送事件。
	emitMutex sync.RWMutex

	mutex              sync.Mutex
	lifecycleCtx       context.Context
	cancelLifecycle    context.CancelFunc
	isClosed           bool
	lastAuthURL        string
	isLoginOpenPending bool
	attempt            *connectAttempt
	isClipboardRunning bool
	tasks              sync.WaitGroup
	shutdownDone       chan struct{}
	shutdownAttempt    *connectAttempt
	shutdownErr        error

	pendingConnectRequest   ConnectRequestResponse
	connectRequestRevision  uint64
	connectRequestListeners []func()
	isConnectWatchStarted   bool
}

// NewDeskService 创建 DeskService，未提供的依赖使用真实实现。
func NewDeskService(options Options) *DeskService {
	if options.ReadDiscovery == nil {
		options.ReadDiscovery = readDefaultDiscovery
	}

	if options.NewClients == nil {
		options.NewClients = newDefaultClients
	}

	if options.NewRunner == nil {
		options.NewRunner = newDefaultRunner
	}

	if options.Sleep == nil {
		options.Sleep = sleepWithContext
	}

	if options.Logger == nil {
		options.Logger = slog.Default()
	}

	if options.GOOS == "" {
		options.GOOS = runtime.GOOS
	}

	if options.ResolveHomeDir == nil {
		options.ResolveHomeDir = os.UserHomeDir
	}

	if options.ResolveDownloadsDir == nil {
		options.ResolveDownloadsDir = newDownloadsDirResolver(clipboard.GetKnownDownloadsDir, options.ResolveHomeDir)
	}

	lifecycleCtx, cancelLifecycle := context.WithCancel(context.Background())

	service := &DeskService{
		emitter: options.Emitter,
		browser: options.Browser,
		provider: &clientProvider{
			readDiscovery: options.ReadDiscovery,
			newClients:    options.NewClients,
		},
		newRunner:       options.NewRunner,
		sleep:           options.Sleep,
		quality:         options.Quality,
		logger:          options.Logger,
		goos:            options.GOOS,
		dialogs:         options.Dialogs,
		downloadsDir:    options.ResolveDownloadsDir,
		lifecycleCtx:    lifecycleCtx,
		cancelLifecycle: cancelLifecycle,
	}

	service.sender = service.buildSender()
	service.clipboard = service.buildClipboardAgent(options)

	return service
}

// newDefaultRunner 定位 Moonlight 并创建真实启动器。
func newDefaultRunner() (connector.MoonlightRunner, error) {
	options, err := moonlight.Locate()

	if err != nil {
		return nil, fmt.Errorf("定位 Moonlight 失败: %w", err)
	}

	return connector.NewMoonlightRunner(moonlight.NewLauncher(options)), nil
}

// sleepWithContext 等待 delay，ctx 取消时返回 false。
func sleepWithContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// emit 向界面推送事件，服务关闭后不再推送。
func (service *DeskService) emit(name string, payload any) {
	service.emitMutex.RLock()
	defer service.emitMutex.RUnlock()

	service.mutex.Lock()
	isClosed := service.isClosed
	service.mutex.Unlock()

	if isClosed || service.emitter == nil {
		return
	}

	service.emitter.Emit(name, payload)
}

// openURL 用浏览器打开地址，浏览器未注入时返回错误。
func (service *DeskService) openURL(url string) error {
	if service.browser == nil {
		return errors.New("没有可用的浏览器")
	}

	return service.browser.OpenURL(url)
}

// GetLocalStatus 获取本机节点状态、被控开关与当前会话。
func (service *DeskService) GetLocalStatus(ctx context.Context) (LocalStatusResponse, error) {
	message, err := callWithRetry(service.provider, func(clients Clients) (*desklinkv1.GetLocalStatusResponse, error) {
		response, callErr := clients.Local.GetLocalStatus(ctx, connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))

		if callErr != nil {
			return nil, callErr
		}

		return response.Msg, nil
	})

	if err != nil {
		return LocalStatusResponse{}, err
	}

	return buildLocalStatusResponse(message, service.goos), nil
}

// ListPeerLinks 获取同一 tailnet 中各对端的链路类型与延迟，没有对端时返回空切片。
func (service *DeskService) ListPeerLinks(ctx context.Context) ([]PeerLinkResponse, error) {
	message, err := callWithRetry(service.provider, func(clients Clients) (*desklinkv1.ListPeerLinksResponse, error) {
		response, callErr := clients.Local.ListPeerLinks(ctx, connect.NewRequest(&desklinkv1.ListPeerLinksRequest{}))

		if callErr != nil {
			return nil, callErr
		}

		return response.Msg, nil
	})

	if err != nil {
		return []PeerLinkResponse{}, err
	}

	return buildPeerLinkResponses(message), nil
}

// StartLogin 发起 Tailscale 登录，此后收到的第一个非空登录链接自动用系统浏览器打开。
func (service *DeskService) StartLogin(ctx context.Context) error {
	service.mutex.Lock()
	service.isLoginOpenPending = true
	service.mutex.Unlock()

	_, err := callWithRetry(service.provider, func(clients Clients) (struct{}, error) {
		_, callErr := clients.Local.Login(ctx, connect.NewRequest(&desklinkv1.LoginRequest{}))

		return struct{}{}, callErr
	})

	if err != nil {
		service.mutex.Lock()
		service.isLoginOpenPending = false
		service.mutex.Unlock()

		return err
	}

	return nil
}

// OpenLoginPage 用浏览器重新打开最近一次收到的登录链接。
func (service *DeskService) OpenLoginPage() error {
	service.mutex.Lock()
	authURL := service.lastAuthURL
	service.mutex.Unlock()

	if authURL == "" {
		return errNoLoginURL
	}

	return service.openURL(authURL)
}

// Logout 退出 Tailscale 账号并清除本机登录凭据。
func (service *DeskService) Logout(ctx context.Context) error {
	_, err := callWithRetry(service.provider, func(clients Clients) (struct{}, error) {
		_, callErr := clients.Local.Logout(ctx, connect.NewRequest(&desklinkv1.LogoutRequest{}))

		return struct{}{}, callErr
	})

	if err != nil {
		return err
	}

	service.mutex.Lock()
	service.lastAuthURL = ""
	service.isLoginOpenPending = false
	service.mutex.Unlock()

	return nil
}

// SetRemoteControlAllowed 设置是否允许本机被远程控制。
func (service *DeskService) SetRemoteControlAllowed(ctx context.Context, isAllowed bool) error {
	_, err := callWithRetry(service.provider, func(clients Clients) (struct{}, error) {
		_, callErr := clients.Local.SetRemoteControlAllowed(ctx, connect.NewRequest(&desklinkv1.SetRemoteControlAllowedRequest{IsAllowed: isAllowed}))

		return struct{}{}, callErr
	})

	return err
}

// SetPrivacyModeEnabled 设置被控时本机屏幕是否显示遮罩。
func (service *DeskService) SetPrivacyModeEnabled(ctx context.Context, isEnabled bool) error {
	_, err := callWithRetry(service.provider, func(clients Clients) (struct{}, error) {
		_, callErr := clients.Local.SetPrivacyModeEnabled(ctx, connect.NewRequest(&desklinkv1.SetPrivacyModeEnabledRequest{IsEnabled: isEnabled}))

		return struct{}{}, callErr
	})

	return err
}

// EndActiveSession 结束当前正在控制本机的会话，后台返回 NotFound 表示没有会话，按成功处理。
func (service *DeskService) EndActiveSession(ctx context.Context) error {
	_, err := callWithRetry(service.provider, func(clients Clients) (struct{}, error) {
		_, callErr := clients.Local.EndActiveSession(ctx, connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))

		return struct{}{}, callErr
	})

	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil
	}

	return err
}
