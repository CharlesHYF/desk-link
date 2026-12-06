// 部署与权限服务的映射测试及各测试文件共用的假依赖
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package setup

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

const testAppVersion = "1.0.0"

const testBundlePath = "/Applications/DeskLink.app"

type commandCall struct {
	Name string
	Args []string
}

type fakeRunner struct {
	mutex   sync.Mutex
	calls   []commandCall
	handler func(name string, args []string) ([]byte, error)
}

// Run 记录调用并交给 handler 决定输出，handler 为空时返回成功。
func (runner *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	runner.mutex.Lock()
	runner.calls = append(runner.calls, commandCall{Name: name, Args: args})
	runner.mutex.Unlock()

	if runner.handler == nil {
		return nil, nil
	}

	return runner.handler(name, args)
}

// findCalls 获取指定命令名的全部调用记录。
func (runner *fakeRunner) findCalls(name string) []commandCall {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()

	var matchedCalls []commandCall
	for _, call := range runner.calls {
		if call.Name == name {
			matchedCalls = append(matchedCalls, call)
		}
	}

	return matchedCalls
}

type fakeProbe struct {
	screenRecording string
	accessibility   string
}

func (probe *fakeProbe) CheckScreenRecording() string {
	return probe.screenRecording
}

func (probe *fakeProbe) CheckAccessibility() string {
	return probe.accessibility
}

type fakeResolver struct {
	bundlePath string
	err        error
}

func (resolver fakeResolver) ResolveBundlePath() (string, error) {
	return resolver.bundlePath, resolver.err
}

// newTestService 创建使用临时目录与假依赖的服务，默认已授权且应用包位于"应用程序"。
func newTestService(t *testing.T) (*Service, *fakeRunner, *fakeProbe) {
	t.Helper()

	layout, err := macdeploy.NewLayout(t.TempDir())
	require.NoError(t, err)

	runner := &fakeRunner{}
	probe := &fakeProbe{screenRecording: PermissionGranted, accessibility: PermissionGranted}
	service := &Service{
		Layout:             layout,
		Runner:             runner,
		PermissionProbe:    probe,
		ReauthStore:        NewFileReauthStore(filepath.Join(t.TempDir(), "DeskLink", reauthStateFileName)),
		BundlePathResolver: fakeResolver{bundlePath: testBundlePath},
		GOOS:               "darwin",
		GetVersion:         func() string { return testAppVersion },
	}

	return service, runner, probe
}

// writeDeployedFiles 在临时布局中写入服务程序与两个 plist，模拟部署完成。
func writeDeployedFiles(t *testing.T, layout macdeploy.Layout) {
	t.Helper()

	deployedFiles := []string{layout.HelperBinary(), layout.CorePlist(), layout.SunshinePlist()}
	for _, deployedFile := range deployedFiles {
		require.NoError(t, os.MkdirAll(filepath.Dir(deployedFile), 0o755))
		require.NoError(t, os.WriteFile(deployedFile, []byte("x"), 0o755))
	}
}

// skipUnlessDarwin 跳过依赖 macdeploy.QueryStatus 真实平台判断的用例。
func skipUnlessDarwin(t *testing.T) {
	t.Helper()

	if runtime.GOOS != "darwin" {
		t.Skip("macdeploy.QueryStatus 只在 macOS 上查询真实状态")
	}
}

func TestGetDeployStatusMapsMacdeployStates(t *testing.T) {
	skipUnlessDarwin(t)

	testCases := []struct {
		name            string
		isFilesDeployed bool
		serviceVersion  string
		isLaunchctlOk   bool
		expectedState   string
		expectedVersion string
		expectedMessage string
	}{
		{name: "未部署", expectedState: DeployStateNotDeployed, expectedMessage: "后台服务尚未部署"},
		{name: "版本不一致", isFilesDeployed: true, serviceVersion: "0.9.0", expectedState: DeployStateOutdated, expectedVersion: "0.9.0", expectedMessage: "后台服务需要更新"},
		{name: "未加载", isFilesDeployed: true, serviceVersion: testAppVersion, expectedState: DeployStateStopped, expectedVersion: testAppVersion, expectedMessage: "后台服务已部署但没有运行"},
		{name: "就绪", isFilesDeployed: true, serviceVersion: testAppVersion, isLaunchctlOk: true, expectedState: DeployStateReady, expectedVersion: testAppVersion, expectedMessage: "后台服务运行正常"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			service, runner, _ := newTestService(t)
			if testCase.isFilesDeployed {
				writeDeployedFiles(t, service.Layout)
			}

			runner.handler = func(name string, _ []string) ([]byte, error) {
				if name == service.Layout.HelperBinary() {
					return []byte(testCase.serviceVersion + "\n"), nil
				}

				if !testCase.isLaunchctlOk {
					return nil, assert.AnError
				}

				return nil, nil
			}

			response, err := service.GetDeployStatus(context.Background())

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedState, response.State)
			assert.Equal(t, testAppVersion, response.AppVersion)
			assert.Equal(t, testCase.expectedVersion, response.ServiceVersion)
			assert.Equal(t, testCase.expectedMessage, response.Message)
		})
	}
}

func TestGetPermissionStatusMapsProbeResults(t *testing.T) {
	service, _, probe := newTestService(t)
	probe.screenRecording = PermissionGranted
	probe.accessibility = PermissionMissing

	response, err := service.GetPermissionStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, PermissionGranted, response.ScreenRecording)
	assert.Equal(t, PermissionMissing, response.Accessibility)
	assert.False(t, response.IsReauthRequired)
	assert.Equal(t, "DeskLink", response.SettingsEntryName)
}

func TestOpenPermissionSettingsDelegatesToRunner(t *testing.T) {
	service, runner, _ := newTestService(t)

	err := service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: PermissionKindAccessibility})

	require.NoError(t, err)
	require.Len(t, runner.findCalls("open"), 1)
}

func TestNewServiceUsesSystemDependencies(t *testing.T) {
	service := NewService()

	assert.NotNil(t, service.Runner)
	assert.NotNil(t, service.PermissionProbe)
	assert.NotNil(t, service.ReauthStore)
	assert.NotNil(t, service.BundlePathResolver)
	assert.Equal(t, runtime.GOOS, service.GOOS)
	assert.Equal(t, version.Get(), service.GetVersion())
	assert.Equal(t, "/", service.Layout.Root())
}
