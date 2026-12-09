//go:build !windows

// 部署流程测试：应用包位置拒绝、AppleScript 转义、授权取消与部署后重新查询
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

// TestMain 把服务程序来源指向不存在的路径，避免用例读取本机已安装的真实应用包。
func TestMain(m *testing.M) {
	missingHelperPath := filepath.Join(os.TempDir(), "desklink-setup-test-missing", "desk-link")

	err := os.Setenv(helperBinaryEnvName, missingHelperPath)
	if err != nil {
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// newDeployableService 创建应用包内带 Sunshine.app 的服务，非开发版本可以直接部署。
func newDeployableService(t *testing.T) (*Service, *fakeRunner) {
	t.Helper()

	service, runner, _ := newTestService(t)
	bundlePath := filepath.Join(t.TempDir(), "DeskLink.app")
	sunshineBundle := filepath.Join(bundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))
	require.NoError(t, os.MkdirAll(sunshineBundle, 0o755))
	service.BundlePathResolver = fakeResolver{bundlePath: bundlePath}

	return service, runner
}

func TestBundleNotInstalledPathsRejectedWithoutOsascript(t *testing.T) {
	bundlePaths := []string{
		"/Volumes/DeskLink/DeskLink.app",
		"/private/var/folders/ab/T/AppTranslocation/1A2B-3C/d/DeskLink.app",
	}

	for _, bundlePath := range bundlePaths {
		t.Run(bundlePath, func(t *testing.T) {
			service, runner, _ := newTestService(t)
			service.BundlePathResolver = fakeResolver{bundlePath: bundlePath}

			statusResponse, statusErr := service.GetDeployStatus(context.Background())
			deployResponse, deployErr := service.Deploy(context.Background())

			require.NoError(t, statusErr)
			require.NoError(t, deployErr)
			assert.Equal(t, DeployStateBundleNotInstalled, statusResponse.State)
			assert.Equal(t, DeployStateBundleNotInstalled, deployResponse.State)
			assert.Equal(t, "请先把 DeskLink 拖进'应用程序'再打开", statusResponse.Message)
			assert.Equal(t, "请先把 DeskLink 拖进'应用程序'再打开", deployResponse.Message)
			assert.Empty(t, runner.calls)
		})
	}
}

func TestBuildDeployScript(t *testing.T) {
	testCases := []struct {
		name                 string
		helperPath           string
		bundlePath           string
		allowMissingSunshine bool
		expected             string
	}{
		{
			name:       "普通路径",
			helperPath: "/Applications/DeskLink.app/Contents/Resources/desk-link",
			bundlePath: "/Applications/DeskLink.app",
			expected:   `do shell script (quoted form of "/Applications/DeskLink.app/Contents/Resources/desk-link") & " install --app-bundle " & (quoted form of "/Applications/DeskLink.app") with administrator privileges`,
		},
		{
			name:       "路径含空格",
			helperPath: "/Applications/Desk Link.app/Contents/Resources/desk-link",
			bundlePath: "/Applications/Desk Link.app",
			expected:   `do shell script (quoted form of "/Applications/Desk Link.app/Contents/Resources/desk-link") & " install --app-bundle " & (quoted form of "/Applications/Desk Link.app") with administrator privileges`,
		},
		{
			name:       "路径含双引号",
			helperPath: `/tmp/a"b/desk-link`,
			bundlePath: `/Applications/My"App.app`,
			expected:   `do shell script (quoted form of "/tmp/a\"b/desk-link") & " install --app-bundle " & (quoted form of "/Applications/My\"App.app") with administrator privileges`,
		},
		{
			name:       "路径含反斜杠",
			helperPath: `/tmp/a\b/desk-link`,
			bundlePath: `/Applications/My\App.app`,
			expected:   `do shell script (quoted form of "/tmp/a\\b/desk-link") & " install --app-bundle " & (quoted form of "/Applications/My\\App.app") with administrator privileges`,
		},
		{
			name:       "反斜杠紧邻双引号",
			helperPath: `/tmp/a\"b`,
			bundlePath: "/Applications/DeskLink.app",
			expected:   `do shell script (quoted form of "/tmp/a\\\"b") & " install --app-bundle " & (quoted form of "/Applications/DeskLink.app") with administrator privileges`,
		},
		{
			name:       "路径含换行",
			helperPath: "/tmp/a\nb",
			bundlePath: "/Applications/DeskLink.app",
			expected:   `do shell script (quoted form of "/tmp/a\nb") & " install --app-bundle " & (quoted form of "/Applications/DeskLink.app") with administrator privileges`,
		},
		{
			name:                 "开发构建追加参数",
			helperPath:           "/x/desk-link",
			bundlePath:           "/Applications/DeskLink.app",
			allowMissingSunshine: true,
			expected:             `do shell script (quoted form of "/x/desk-link") & " install --app-bundle " & (quoted form of "/Applications/DeskLink.app") & " --allow-missing-sunshine" with administrator privileges`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			script := buildDeployScript(testCase.helperPath, testCase.bundlePath, testCase.allowMissingSunshine)

			assert.Equal(t, testCase.expected, script)
		})
	}
}

func TestDeployReturnsCanceledWhenOutputContainsMinus128(t *testing.T) {
	testCases := []struct {
		name   string
		stdout string
		err    error
	}{
		{name: "错误信息含取消码", err: errors.New("命令 osascript 退出码 1: execution error: User canceled. (-128)")},
		{name: "标准输出含取消码", stdout: "execution error: User canceled. (-128)", err: errors.New("exit status 1")},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			service, runner := newDeployableService(t)
			runner.handler = func(string, []string) ([]byte, error) {
				return []byte(testCase.stdout), testCase.err
			}

			_, err := service.Deploy(context.Background())

			require.ErrorIs(t, err, ErrDeployCanceled)
			assert.Equal(t, "已取消管理员授权", err.Error())
		})
	}
}

func TestDeployWrapsOtherFailureWithOutputSummary(t *testing.T) {
	service, runner := newDeployableService(t)
	cause := errors.New("exit status 1")
	runner.handler = func(string, []string) ([]byte, error) {
		return []byte("install: sunshine missing\n"), cause
	}

	_, err := service.Deploy(context.Background())

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrDeployCanceled)
	assert.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "install: sunshine missing")
}

func TestDeployTruncatesLongOutputSummary(t *testing.T) {
	service, runner := newDeployableService(t)
	longOutput := make([]byte, 4096)
	for index := range longOutput {
		longOutput[index] = 'a'
	}

	runner.handler = func(string, []string) ([]byte, error) {
		return longOutput, errors.New("exit status 1")
	}

	_, err := service.Deploy(context.Background())

	require.Error(t, err)
	assert.Less(t, len(err.Error()), 512)
}

func TestDeployAddsAllowMissingSunshineOnlyForDevVersion(t *testing.T) {
	testCases := []struct {
		name         string
		version      string
		expectsAllow bool
	}{
		{name: "开发版本", version: "0.0.0-dev", expectsAllow: true},
		{name: "发布版本", version: "1.2.3", expectsAllow: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			service, runner := newDeployableService(t)
			service.GetVersion = func() string { return testCase.version }

			_, err := service.Deploy(context.Background())

			require.NoError(t, err)
			osascriptCalls := runner.findCalls("osascript")
			require.Len(t, osascriptCalls, 1)
			require.Equal(t, []string{"-e"}, osascriptCalls[0].Args[:1])
			assert.Equal(t, testCase.expectsAllow, strings.Contains(osascriptCalls[0].Args[1], "--allow-missing-sunshine"))
		})
	}
}

func TestDeployRejectsReleaseBundleWithoutSunshineApp(t *testing.T) {
	service, runner := newDeployableService(t)
	bundlePath, err := service.BundlePathResolver.ResolveBundlePath()
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(filepath.Join(bundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))))
	service.GetVersion = func() string { return "1.2.3" }

	_, err = service.Deploy(context.Background())

	require.ErrorIs(t, err, ErrSunshineBundleMissing)
	assert.Contains(t, err.Error(), "Sunshine.app")
	assert.Empty(t, runner.findCalls("osascript"))
	assert.Empty(t, runner.calls)
}

func TestDeployRejectsReleaseBundleWhenSunshineAppIsFile(t *testing.T) {
	service, runner := newDeployableService(t)
	bundlePath, err := service.BundlePathResolver.ResolveBundlePath()
	require.NoError(t, err)
	sunshineBundle := filepath.Join(bundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))
	require.NoError(t, os.RemoveAll(sunshineBundle))
	require.NoError(t, os.WriteFile(sunshineBundle, []byte("file"), 0o644))

	_, err = service.Deploy(context.Background())

	require.ErrorIs(t, err, ErrSunshineBundleMissing)
	assert.Empty(t, runner.calls)
}

func TestDeployDevVersionAllowsMissingSunshineApp(t *testing.T) {
	service, runner := newDeployableService(t)
	bundlePath, err := service.BundlePathResolver.ResolveBundlePath()
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(filepath.Join(bundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))))
	service.GetVersion = func() string { return devVersion }

	_, err = service.Deploy(context.Background())

	require.NoError(t, err)
	osascriptCalls := runner.findCalls("osascript")
	require.Len(t, osascriptCalls, 1)
	assert.Contains(t, osascriptCalls[0].Args[1], "--allow-missing-sunshine")
}

func TestDeployUsesBundleHelperByDefaultAndEnvOverride(t *testing.T) {
	t.Setenv(helperBinaryEnvName, "")

	service, runner, _ := newTestService(t)
	service.GetVersion = func() string { return devVersion }

	_, err := service.Deploy(context.Background())
	require.NoError(t, err)

	t.Setenv(helperBinaryEnvName, "/tmp/dev/desk-link")
	_, err = service.Deploy(context.Background())
	require.NoError(t, err)

	osascriptCalls := runner.findCalls("osascript")
	require.Len(t, osascriptCalls, 2)
	assert.True(t, strings.Contains(osascriptCalls[0].Args[1], `"/Applications/DeskLink.app/Contents/Resources/desk-link"`))
	assert.True(t, strings.Contains(osascriptCalls[0].Args[1], `--app-bundle " & (quoted form of "/Applications/DeskLink.app")`))
	assert.True(t, strings.Contains(osascriptCalls[1].Args[1], `"/tmp/dev/desk-link"`))
}

func TestDeployReturnsRequeriedStatusOnSuccess(t *testing.T) {
	skipUnlessDarwin(t)

	service, runner := newDeployableService(t)
	runner.handler = func(name string, _ []string) ([]byte, error) {
		if name == "osascript" {
			writeDeployedFiles(t, service.Layout)

			return nil, nil
		}

		if name == service.Layout.HelperBinary() {
			return []byte(testAppVersion + "\n"), nil
		}

		return nil, nil
	}

	before, err := service.GetDeployStatus(context.Background())
	require.NoError(t, err)
	require.Equal(t, DeployStateNotDeployed, before.State)

	response, err := service.Deploy(context.Background())

	require.NoError(t, err)
	assert.Equal(t, DeployStateReady, response.State)
	assert.Equal(t, testAppVersion, response.ServiceVersion)
	assert.Len(t, runner.findCalls("osascript"), 1)
}

func TestDeployWaitsForAuthenticatedRuntimeAfterAuthorization(t *testing.T) {
	skipUnlessDarwin(t)

	service, runner := newDeployableService(t)
	runner.handler = func(name string, _ []string) ([]byte, error) {
		if name == "osascript" {
			writeDeployedFiles(t, service.Layout)

			return nil, nil
		}

		if name == service.Layout.HelperBinary() {
			return []byte(testAppVersion + "\n"), nil
		}

		return nil, nil
	}

	var queries int
	service.GetRuntimeState = func(context.Context) (string, error) {
		queries++
		switch queries {
		case 1:
			return "", fmt.Errorf("本机接口暂未就绪: %w", os.ErrNotExist)
		case 2:
			return "", connect.NewError(connect.CodeUnimplemented, errors.New("404 Not Found"))
		case 3:
			return localapi.RuntimeStarting, nil
		default:
			return localapi.RuntimeRunning, nil
		}
	}

	response, err := service.Deploy(t.Context())

	require.NoError(t, err)
	assert.Equal(t, DeployStateReady, response.State)
	assert.True(t, response.IsServiceLoaded)
	assert.Equal(t, 4, queries)
	assert.Len(t, runner.findCalls("osascript"), 1)

	ready, err := service.Deploy(t.Context())
	require.NoError(t, err)
	assert.Equal(t, DeployStateReady, ready.State)
	assert.Equal(t, 5, queries)
	assert.Len(t, runner.findCalls("osascript"), 1)
}

func TestDeployReportsRuntimeFailureWithoutRequestingAuthorizationAgain(t *testing.T) {
	skipUnlessDarwin(t)

	for _, scenario := range []struct {
		name    string
		state   string
		err     error
		message string
	}{
		{
			name:    "等待明确打开",
			state:   localapi.RuntimeWaiting,
			message: "后台服务等待启动",
		},
		{
			name:    "后台启动失败",
			state:   localapi.RuntimeFailed,
			message: "后台服务启动失败",
		},
		{
			name:    "认证失败",
			err:     connect.NewError(connect.CodeUnauthenticated, errors.New("认证失败")),
			message: "无法核验后台服务的运行状态",
		},
		{
			name:    "发现文件不可读",
			err:     os.ErrPermission,
			message: "无法核验后台服务的运行状态",
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			service, runner := newDeployableService(t)
			writeDeployedFiles(t, service.Layout)
			runner.handler = func(name string, _ []string) ([]byte, error) {
				if name == service.Layout.HelperBinary() {
					return []byte(testAppVersion + "\n"), nil
				}

				return nil, nil
			}

			var queries int
			service.GetRuntimeState = func(context.Context) (string, error) {
				queries++

				return scenario.state, scenario.err
			}

			_, err := service.Deploy(t.Context())

			require.ErrorContains(t, err, scenario.message)
			assert.Equal(t, 1, queries)
			assert.Empty(t, runner.findCalls("osascript"))
		})
	}
}

func TestDeployDoesNotRequestAuthorizationAfterPreflightCancellation(t *testing.T) {
	skipUnlessDarwin(t)

	service, runner := newDeployableService(t)
	writeDeployedFiles(t, service.Layout)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	runner.handler = func(name string, _ []string) ([]byte, error) {
		if name == service.Layout.HelperBinary() {
			cancel()

			return nil, context.Canceled
		}

		return nil, nil
	}

	_, err := service.Deploy(ctx)

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, runner.findCalls("osascript"))
}

func TestDeployRuntimeWaitReportsTimeoutAndCancellation(t *testing.T) {
	skipUnlessDarwin(t)

	service, runner := newDeployableService(t)
	writeDeployedFiles(t, service.Layout)
	runner.handler = func(name string, _ []string) ([]byte, error) {
		if name == service.Layout.HelperBinary() {
			return []byte(testAppVersion + "\n"), nil
		}

		return nil, nil
	}

	timeoutContext, stopTimeout := context.WithTimeout(t.Context(), 350*time.Millisecond)
	defer stopTimeout()

	service.GetRuntimeState = func(context.Context) (string, error) {
		return localapi.RuntimeStarting, nil
	}

	_, err := service.Deploy(timeoutContext)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorContains(t, err, "等待后台服务启动超时")

	cancelContext, cancel := context.WithCancel(t.Context())
	defer cancel()

	service.GetRuntimeState = func(context.Context) (string, error) {
		cancel()

		return localapi.RuntimeRunning, nil
	}

	_, err = service.Deploy(cancelContext)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, runner.findCalls("osascript"))
}

func TestGetDeployStatusDistinguishesRegisteredServiceFromRunningBusiness(t *testing.T) {
	skipUnlessDarwin(t)

	service, runner := newDeployableService(t)
	writeDeployedFiles(t, service.Layout)
	runner.handler = func(name string, _ []string) ([]byte, error) {
		if name == service.Layout.HelperBinary() {
			return []byte(testAppVersion + "\n"), nil
		}

		return nil, nil
	}

	service.GetRuntimeState = func(context.Context) (string, error) { return localapi.RuntimeWaiting, nil }
	idle, err := service.GetDeployStatus(context.Background())
	require.NoError(t, err)
	require.Equal(t, DeployStateStopped, idle.State)
	require.True(t, idle.IsServiceLoaded)

	service.GetRuntimeState = func(context.Context) (string, error) { return localapi.RuntimeRunning, nil }
	active, err := service.GetDeployStatus(context.Background())
	require.NoError(t, err)
	require.Equal(t, DeployStateReady, active.State)
	require.True(t, active.IsServiceLoaded)
}

// writeBundleHelper 在应用包内写入服务程序并返回其路径。
func writeBundleHelper(t *testing.T, bundlePath string, content string) string {
	t.Helper()

	helperPath := filepath.Join(bundlePath, "Contents", "Resources", "desk-link")
	require.NoError(t, os.MkdirAll(filepath.Dir(helperPath), 0o755))
	require.NoError(t, os.WriteFile(helperPath, []byte(content), 0o755))

	return helperPath
}

func TestGetDeployStatusOutdatedWhenBundleHelperContentDiffers(t *testing.T) {
	skipUnlessDarwin(t)

	testCases := []struct {
		name          string
		bundleContent string
		expectedState string
	}{
		{name: "应用内服务程序内容不同", bundleContent: "new-build", expectedState: DeployStateOutdated},
		{name: "应用内服务程序内容相同", bundleContent: "x", expectedState: DeployStateReady},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv(helperBinaryEnvName, "")

			service, runner := newDeployableService(t)
			bundlePath, err := service.BundlePathResolver.ResolveBundlePath()
			require.NoError(t, err)
			writeBundleHelper(t, bundlePath, testCase.bundleContent)
			writeDeployedFiles(t, service.Layout)
			runner.handler = func(name string, _ []string) ([]byte, error) {
				if name == service.Layout.HelperBinary() {
					return []byte(testAppVersion + "\n"), nil
				}

				return nil, nil
			}

			response, err := service.GetDeployStatus(context.Background())

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedState, response.State)
			assert.Equal(t, testAppVersion, response.ServiceVersion)
		})
	}
}

func TestResolveExistingHelperPath(t *testing.T) {
	t.Setenv(helperBinaryEnvName, "")

	bundlePath := filepath.Join(t.TempDir(), "DeskLink.app")

	missingPath, err := resolveExistingHelperPath(bundlePath)
	require.NoError(t, err)
	assert.Empty(t, missingPath)

	helperPath := writeBundleHelper(t, bundlePath, "x")

	existingPath, err := resolveExistingHelperPath(bundlePath)
	require.NoError(t, err)
	assert.Equal(t, helperPath, existingPath)
}

func TestDeployReturnsUnsupportedOnNonMacOS(t *testing.T) {
	service, runner, _ := newTestService(t)
	service.GOOS = "windows"

	deployResponse, deployErr := service.Deploy(context.Background())
	statusResponse, statusErr := service.GetDeployStatus(context.Background())

	require.NoError(t, deployErr)
	require.NoError(t, statusErr)
	assert.Equal(t, DeployStateUnsupported, deployResponse.State)
	assert.Equal(t, DeployStateUnsupported, statusResponse.State)
	assert.Empty(t, runner.calls)
}

func TestDeployFailsWhenNotRunningFromBundle(t *testing.T) {
	service, runner, _ := newTestService(t)
	service.BundlePathResolver = fakeResolver{err: ErrBundleNotFound}

	_, err := service.Deploy(context.Background())

	require.ErrorIs(t, err, ErrBundleNotFound)
	assert.Empty(t, runner.calls)
}

func TestGetDeployStatusSkipsBundleCheckWhenNotRunningFromBundle(t *testing.T) {
	skipUnlessDarwin(t)

	service, _, _ := newTestService(t)
	service.BundlePathResolver = fakeResolver{err: ErrBundleNotFound}

	response, err := service.GetDeployStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, DeployStateNotDeployed, response.State)
}

func TestGetDeployStatusReturnsResolverFailure(t *testing.T) {
	service, _, _ := newTestService(t)
	resolveFailure := errors.New("读取失败")
	service.BundlePathResolver = fakeResolver{err: resolveFailure}

	_, err := service.GetDeployStatus(context.Background())

	require.ErrorIs(t, err, resolveFailure)
}

func TestDeployRejectsConcurrentCalls(t *testing.T) {
	service, runner := newDeployableService(t)
	started := make(chan struct{})
	release := make(chan struct{})
	runner.handler = func(name string, _ []string) ([]byte, error) {
		if name == "osascript" {
			close(started)
			<-release
		}

		return nil, nil
	}

	firstDone := make(chan error, 1)
	go func() {
		_, err := service.Deploy(context.Background())
		firstDone <- err
	}()

	<-started
	_, secondErr := service.Deploy(context.Background())
	close(release)

	require.ErrorIs(t, secondErr, ErrDeployInProgress)
	require.NoError(t, <-firstDone)
	assert.Len(t, runner.findCalls("osascript"), 1)
}

func TestFindBundlePath(t *testing.T) {
	testCases := []struct {
		name           string
		path           string
		expectedBundle string
		expectedFound  bool
	}{
		{name: "标准应用包", path: "/Applications/DeskLink.app/Contents/MacOS/desklink", expectedBundle: "/Applications/DeskLink.app", expectedFound: true},
		{name: "路径含空格", path: "/Applications/Desk Link.app/Contents/MacOS/desklink", expectedBundle: "/Applications/Desk Link.app", expectedFound: true},
		{name: "不在应用包内", path: "/usr/local/bin/desklink", expectedFound: false},
		{name: "根路径", path: "/", expectedFound: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			bundlePath, isFound := findBundlePath(testCase.path)

			assert.Equal(t, testCase.expectedFound, isFound)
			assert.Equal(t, testCase.expectedBundle, bundlePath)
		})
	}
}

func TestExecutableBundleResolverReturnsNotFoundForTestBinary(t *testing.T) {
	executablePath, err := os.Executable()
	require.NoError(t, err)
	if _, isFound := findBundlePath(executablePath); isFound {
		t.Skip("测试二进制恰好位于 .app 目录内")
	}

	_, resolveErr := ExecutableBundleResolver{}.ResolveBundlePath()

	require.ErrorIs(t, resolveErr, ErrBundleNotFound)
}

func TestResolveHelperPathDefault(t *testing.T) {
	t.Setenv(helperBinaryEnvName, "")

	helperPath := resolveHelperPath("/Applications/DeskLink.app")

	assert.Equal(t, filepath.Join("/Applications/DeskLink.app", "Contents", "Resources", "desk-link"), helperPath)
}
