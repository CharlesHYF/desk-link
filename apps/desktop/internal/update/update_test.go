// 校验桌面更新服务的事件推送、绑定转发、本机会话探测与平台安装器选择
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/setup"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/updater"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const testToken = "test-token"

// recordingEmitter 记录推送的事件。
type recordingEmitter struct {
	mutex  sync.Mutex
	names  []string
	states []updater.State
}

func (emitter *recordingEmitter) Emit(name string, data ...any) bool {
	emitter.mutex.Lock()
	defer emitter.mutex.Unlock()

	emitter.names = append(emitter.names, name)

	if status, isStatus := data[0].(updater.Status); isStatus {
		emitter.states = append(emitter.states, status.State)
	}

	return true
}

// stubSource 返回固定的 Release。
type stubSource struct {
	release updater.Release
}

func (source stubSource) GetLatestRelease(context.Context) (updater.Release, error) {
	return source.release, nil
}

// stubDownloader 与 stubInstaller 不会被调用，只满足必填依赖。
type stubDownloader struct{}

func (stubDownloader) Download(context.Context, updater.Package, updater.ProgressFunc) (string, error) {
	return "", errors.New("测试不下载")
}

type stubInstaller struct{}

func (stubInstaller) Install(context.Context, string, updater.Release) error {
	return nil
}

func newTestService(t *testing.T, emitter Emitter, currentVersion string) *Service {
	release := updater.Release{
		Version: updater.Version{Major: 1, Minor: 1},
		Tag:     "v1.1.0",
		Notes:   "新版说明",
		Assets: []updater.Asset{
			{Name: "DeskLink-Setup-1.1.0-windows-x64.exe", URL: "https://example.test/a.exe"},
			{Name: updater.ChecksumAssetName, URL: "https://example.test/SHA256SUMS"},
		},
	}

	sessions := &updater.SessionCounter{}
	service, err := NewService(updater.Options{
		CurrentVersion: currentVersion,
		GOOS:           updater.PlatformWindows,
		Source:         stubSource{release: release},
		Downloader:     stubDownloader{},
		Installer:      stubInstaller{},
		Probe:          sessions,
		Store:          updater.NewFileStore(filepath.Join(t.TempDir(), "update.json")),
	}, emitter, sessions)
	require.NoError(t, err)

	t.Cleanup(func() { _ = service.ServiceShutdown() })

	return service
}

func TestServiceCheckUpdatePushesStatusEvents(t *testing.T) {
	emitter := &recordingEmitter{}
	service := newTestService(t, emitter, "1.0.0")

	status, err := service.CheckUpdate(context.Background())
	require.NoError(t, err)

	assert.Equal(t, updater.StateAvailable, status.State)
	assert.Equal(t, "1.1.0", status.LatestVersion)
	assert.Equal(t, status, service.GetUpdateStatus())
	assert.Equal(t, []updater.State{updater.StateChecking, updater.StateAvailable}, emitter.states)
	assert.Equal(t, EventStatusChanged, emitter.names[0])
}

func TestServiceWorksWithoutEmitter(t *testing.T) {
	service := newTestService(t, nil, "1.0.0")

	_, err := service.CheckUpdate(context.Background())

	assert.NoError(t, err)
}

func TestServiceSetAutoCheckAndStartUpdateDelegate(t *testing.T) {
	service := newTestService(t, nil, "1.0.0")

	require.NoError(t, service.SetAutoCheck(false))
	assert.False(t, service.GetUpdateStatus().IsAutoCheckEnabled)

	assert.ErrorIs(t, service.StartUpdate(), updater.ErrNoUpdate)
}

func TestServiceStartupChecksOnLaunch(t *testing.T) {
	emitter := &recordingEmitter{}
	service := newTestService(t, emitter, "1.0.0")

	require.NoError(t, service.ServiceStartup(context.Background(), application.ServiceOptions{}))

	assert.Eventually(t, func() bool {
		return service.GetUpdateStatus().State == updater.StateAvailable
	}, 5*time.Second, 10*time.Millisecond, "启动后应立即检查一次")
}

func TestServiceSessionsCounterIsPartOfProbe(t *testing.T) {
	service := newTestService(t, nil, "1.0.0")

	end := service.Sessions.Begin()
	defer end()

	isActive, err := service.Sessions.HasActiveSession(context.Background())
	require.NoError(t, err)
	assert.True(t, isActive)
}

// localStatusHandler 返回固定的本机会话状态，并核对令牌。
type localStatusHandler struct {
	desklinkv1connect.UnimplementedLocalServiceHandler
	hasSession bool
}

func (handler localStatusHandler) GetLocalStatus(_ context.Context, request *connect.Request[desklinkv1.GetLocalStatusRequest]) (*connect.Response[desklinkv1.GetLocalStatusResponse], error) {
	if request.Header().Get("Authorization") != "Bearer "+testToken {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("令牌错误"))
	}

	return connect.NewResponse(&desklinkv1.GetLocalStatusResponse{HasActiveSession: handler.hasSession}), nil
}

func writeTestDiscovery(t *testing.T, address string, token string) string {
	path := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)
	require.NoError(t, localapi.WriteDiscovery(path, localapi.Discovery{Address: address, Token: token}))

	return path
}

func TestLocalSessionProbeReadsHostSessionFromLocalAPI(t *testing.T) {
	for _, hasSession := range []bool{true, false} {
		route, handler := desklinkv1connect.NewLocalServiceHandler(localStatusHandler{hasSession: hasSession})
		mux := http.NewServeMux()
		mux.Handle(route, handler)
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)

		path := writeTestDiscovery(t, strings.TrimPrefix(server.URL, "http://"), testToken)

		isActive, err := LocalSessionProbe{DiscoveryPath: path}.HasActiveSession(context.Background())

		require.NoError(t, err)
		assert.Equal(t, hasSession, isActive)
	}
}

func TestLocalSessionProbeReportsUnreachableService(t *testing.T) {
	_, err := LocalSessionProbe{DiscoveryPath: filepath.Join(t.TempDir(), "missing.json")}.HasActiveSession(context.Background())
	assert.Error(t, err)

	path := writeTestDiscovery(t, "127.0.0.1:1", testToken)
	_, err = LocalSessionProbe{DiscoveryPath: path}.HasActiveSession(context.Background())
	assert.Error(t, err)

	route, handler := desklinkv1connect.NewLocalServiceHandler(localStatusHandler{hasSession: true})
	mux := http.NewServeMux()
	mux.Handle(route, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	wrongTokenPath := writeTestDiscovery(t, strings.TrimPrefix(server.URL, "http://"), "wrong")
	_, err = LocalSessionProbe{DiscoveryPath: wrongTokenPath}.HasActiveSession(context.Background())
	assert.Error(t, err, "令牌错误不能被当作有会话")
}

// fixedResolver 返回固定的应用包路径。
type fixedResolver struct {
	path string
	err  error
}

func (resolver fixedResolver) ResolveBundlePath() (string, error) {
	return resolver.path, resolver.err
}

func TestNewInstallerSelectsPlatformFlow(t *testing.T) {
	windowsInstaller, err := newInstaller("windows", fixedResolver{})
	require.NoError(t, err)
	assert.IsType(t, &updater.WindowsInstaller{}, windowsInstaller)

	macInstaller, err := newInstaller("darwin", fixedResolver{path: "/Applications/DeskLink.app"})
	require.NoError(t, err)

	typed, isMac := macInstaller.(*updater.MacInstaller)
	require.True(t, isMac)
	assert.Equal(t, "/Applications/DeskLink.app", typed.BundlePath)
	assert.Equal(t, filepath.FromSlash("/Library/PrivilegedHelperTools/com.desklink.core"), typed.HelperPath)

	notInBundle, err := newInstaller("darwin", fixedResolver{err: setup.ErrBundleNotFound})
	require.NoError(t, err)
	assert.Empty(t, notInBundle.(*updater.MacInstaller).BundlePath)

	_, err = newInstaller("darwin", fixedResolver{err: errors.New("读取失败")})
	assert.Error(t, err)

	linuxInstaller, err := newInstaller("linux", fixedResolver{})
	require.NoError(t, err)
	assert.ErrorIs(t, linuxInstaller.Install(context.Background(), "x", updater.Release{}), updater.ErrPlatformUnsupported)
}

func TestGetDataDirPrefersEnvironmentOverride(t *testing.T) {
	t.Setenv(dataDirEnv, "/custom/data")
	dir, err := getDataDir("windows")
	require.NoError(t, err)
	assert.Equal(t, "/custom/data", dir)

	t.Setenv(dataDirEnv, "")
	dir, err = getDataDir("darwin")
	require.NoError(t, err)
	assert.Equal(t, "/Library/Application Support/DeskLink", dir)

	t.Setenv("ProgramData", "")
	_, err = getDataDir("windows")
	assert.Error(t, err)

	t.Setenv("ProgramData", `C:\ProgramData`)
	dir, err = getDataDir("windows")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(`C:\ProgramData`, "DeskLink"), dir)
}

func TestResolveStateAndCacheLiveUnderDeskLinkDirectory(t *testing.T) {
	assert.Equal(t, "update.json", filepath.Base(resolveStatePath()))
	assert.Equal(t, "DeskLink", filepath.Base(filepath.Dir(resolveStatePath())))
	assert.Equal(t, "updates", filepath.Base(resolveCacheDir()))
}
