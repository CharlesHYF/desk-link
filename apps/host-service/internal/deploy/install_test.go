// 部署流程的单元测试，全部使用临时目录布局与假命令执行器
// 创建日期：2026-12-06
// 修改日期：2026-12-06

package deploy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/version"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testInfoPlistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>%s</string>
</dict>
</plist>
`

// fakeRunner 记录命令并按需返回预设错误。
type fakeRunner struct {
	mu      sync.Mutex
	calls   []string
	handler func(call string) error
}

func (runner *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := strings.Join(append([]string{name}, args...), " ")

	runner.mu.Lock()
	runner.calls = append(runner.calls, call)
	runner.mu.Unlock()

	if runner.handler != nil {
		return nil, runner.handler(call)
	}

	return nil, nil
}

func (runner *fakeRunner) getCalls() []string {
	runner.mu.Lock()
	defer runner.mu.Unlock()

	return append([]string(nil), runner.calls...)
}

// installFixture 是一次部署测试的临时环境。
type installFixture struct {
	layout        macdeploy.Layout
	runner        *fakeRunner
	appBundlePath string
	helperSource  string
	ownedPaths    []string
	now           time.Time
}

func newInstallFixture(t *testing.T) *installFixture {
	t.Helper()

	root := t.TempDir()
	layout, err := macdeploy.NewLayout(root)
	require.NoError(t, err)

	appBundlePath := filepath.Join(t.TempDir(), "DeskLink.app")
	writeTestBundle(t, appBundlePath, macdeploy.AppBundleID)

	helperSource := filepath.Join(t.TempDir(), "desk-link")
	require.NoError(t, os.WriteFile(helperSource, []byte("helper-binary"), 0o600))

	return &installFixture{
		layout:        layout,
		runner:        &fakeRunner{},
		appBundlePath: appBundlePath,
		helperSource:  helperSource,
		now:           time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC),
	}
}

func writeTestBundle(t *testing.T, appBundlePath string, identifier string) {
	t.Helper()

	contentsDir := filepath.Join(appBundlePath, "Contents")
	require.NoError(t, os.MkdirAll(contentsDir, 0o755))

	plistContent := strings.Replace(testInfoPlistTemplate, "%s", identifier, 1)
	require.NoError(t, os.WriteFile(filepath.Join(contentsDir, "Info.plist"), []byte(plistContent), 0o644))
}

func writeTestSunshine(t *testing.T, appBundlePath string) {
	t.Helper()

	sunshineDir := filepath.Join(appBundlePath, "Contents", "Resources", "sunshine")
	require.NoError(t, os.MkdirAll(filepath.Join(sunshineDir, "assets"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sunshineDir, "sunshine"), []byte("sunshine-binary"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sunshineDir, "assets", "web.html"), []byte("web"), 0o644))
	require.NoError(t, os.Symlink("sunshine", filepath.Join(sunshineDir, "sunshine-link")))
}

// markDeployed 写入旧版服务程序与 plist，使其不被判定为残留。
func (fixture *installFixture) markDeployed(t *testing.T) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(fixture.layout.HelperBinary()), 0o755))
	require.NoError(t, os.WriteFile(fixture.layout.HelperBinary(), []byte("old-helper"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Dir(fixture.layout.CorePlist()), 0o755))
	require.NoError(t, os.WriteFile(fixture.layout.CorePlist(), []byte("old-plist"), 0o644))
}

func (fixture *installFixture) options() InstallOptions {
	return InstallOptions{
		Layout:        fixture.layout,
		Runner:        fixture.runner,
		AppBundlePath: fixture.appBundlePath,
		HelperSource:  fixture.helperSource,
		Now:           func() time.Time { return fixture.now },
		ChangeOwner: func(path string) error {
			fixture.ownedPaths = append(fixture.ownedPaths, path)

			return nil
		},
	}
}

func TestInstallDeploysEverything(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	fixture.markDeployed(t)
	require.NoError(t, macdeploy.WritePauseMarker(fixture.layout, 10*time.Minute, fixture.now))

	require.NoError(t, Install(context.Background(), fixture.options()))

	helperInfo, err := os.Stat(fixture.layout.HelperBinary())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), helperInfo.Mode().Perm())

	helperContent, err := os.ReadFile(fixture.layout.HelperBinary())
	require.NoError(t, err)
	assert.Equal(t, "helper-binary", string(helperContent))

	expectedCorePlist, err := macdeploy.BuildCorePlist(fixture.layout)
	require.NoError(t, err)
	actualCorePlist, err := os.ReadFile(fixture.layout.CorePlist())
	require.NoError(t, err)
	assert.Equal(t, string(expectedCorePlist), string(actualCorePlist))

	expectedSunshinePlist, err := macdeploy.BuildSunshinePlist(fixture.layout)
	require.NoError(t, err)
	actualSunshinePlist, err := os.ReadFile(fixture.layout.SunshinePlist())
	require.NoError(t, err)
	assert.Equal(t, string(expectedSunshinePlist), string(actualSunshinePlist))

	plistInfo, err := os.Stat(fixture.layout.CorePlist())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), plistInfo.Mode().Perm())

	record, err := macdeploy.ReadInstallRecord(fixture.layout)
	require.NoError(t, err)
	assert.Equal(t, fixture.appBundlePath, record.AppBundlePath)
	assert.Equal(t, version.Get(), record.Version)
	assert.True(t, fixture.now.Equal(record.InstalledAt))

	_, err = os.Stat(fixture.layout.PauseMarkerFile())
	assert.ErrorIs(t, err, os.ErrNotExist)

	assert.DirExists(t, fixture.layout.LogDir())
	assert.DirExists(t, fixture.layout.SunshineConfigDir())

	assert.Equal(t, []string{
		"launchctl bootout system/com.desklink.sunshine",
		"launchctl bootout system/com.desklink.core",
		"launchctl bootstrap system " + fixture.layout.SunshinePlist(),
		"launchctl bootstrap system " + fixture.layout.CorePlist(),
	}, fixture.runner.getCalls())

	assert.Len(t, fixture.ownedPaths, 3)
}

func TestInstallCopiesSunshineDirectoryReplacingOldOne(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)

	staleFile := filepath.Join(fixture.layout.SunshineBinDir(), "stale.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(staleFile), 0o755))
	require.NoError(t, os.WriteFile(staleFile, []byte("old"), 0o644))

	require.NoError(t, Install(context.Background(), fixture.options()))

	_, err := os.Stat(staleFile)
	assert.ErrorIs(t, err, os.ErrNotExist)

	binaryInfo, err := os.Stat(fixture.layout.SunshineBinary())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), binaryInfo.Mode().Perm())
	assert.FileExists(t, filepath.Join(fixture.layout.SunshineBinDir(), "assets", "web.html"))

	linkTarget, err := os.Readlink(filepath.Join(fixture.layout.SunshineBinDir(), "sunshine-link"))
	require.NoError(t, err)
	assert.Equal(t, "sunshine", linkTarget)
}

func TestInstallRejectsUnstableBundlePaths(t *testing.T) {
	testCases := []struct {
		name string
		path string
	}{
		{name: "挂载卷", path: "/Volumes/DeskLink/DeskLink.app"},
		{name: "随机转移路径", path: "/private/var/folders/ab/T/AppTranslocation/1234/d/DeskLink.app"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newInstallFixture(t)
			options := fixture.options()
			options.AppBundlePath = testCase.path

			err := Install(context.Background(), options)

			require.ErrorIs(t, err, ErrBundleNotInstalled)
			assert.Contains(t, err.Error(), "请先把 DeskLink 拖进'应用程序'再打开")
			assert.Empty(t, fixture.runner.getCalls())
		})
	}
}

func TestInstallRejectsInvalidBundle(t *testing.T) {
	fixture := newInstallFixture(t)
	wrongIdentifierBundle := filepath.Join(t.TempDir(), "Other.app")
	writeTestBundle(t, wrongIdentifierBundle, "com.example.other")
	missingPlistBundle := filepath.Join(t.TempDir(), "Empty.app")
	require.NoError(t, os.MkdirAll(missingPlistBundle, 0o755))

	testCases := []struct {
		name          string
		path          string
		expectedError error
	}{
		{name: "相对路径", path: "DeskLink.app", expectedError: ErrBundleInvalid},
		{name: "后缀不是 app", path: filepath.Join(t.TempDir(), "DeskLink"), expectedError: ErrBundleInvalid},
		{name: "标识不符", path: wrongIdentifierBundle, expectedError: ErrBundleInvalid},
		{name: "缺少 Info.plist", path: missingPlistBundle, expectedError: os.ErrNotExist},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			options := fixture.options()
			options.AppBundlePath = testCase.path

			err := Install(context.Background(), options)

			require.ErrorIs(t, err, testCase.expectedError)
			assert.Contains(t, err.Error(), "部署失败")
		})
	}

	assert.Empty(t, fixture.runner.getCalls())
	assert.NoFileExists(t, fixture.layout.HelperBinary())
}

func TestInstallFailsWhenSunshinePayloadMissing(t *testing.T) {
	fixture := newInstallFixture(t)

	err := Install(context.Background(), fixture.options())

	require.ErrorIs(t, err, ErrSunshinePayloadMissing)
	assert.Empty(t, fixture.runner.getCalls())
	assert.NoFileExists(t, fixture.layout.HelperBinary())
}

func TestInstallSkipsSunshineWhenOptional(t *testing.T) {
	fixture := newInstallFixture(t)
	options := fixture.options()
	options.IsSunshineOptional = true

	require.NoError(t, Install(context.Background(), options))

	assert.FileExists(t, fixture.layout.CorePlist())
	assert.NoFileExists(t, fixture.layout.SunshinePlist())
	assert.NoDirExists(t, fixture.layout.SunshineBinDir())
	assert.Equal(t, []string{
		"launchctl bootout system/com.desklink.sunshine",
		"launchctl bootout system/com.desklink.core",
		"launchctl bootstrap system " + fixture.layout.CorePlist(),
	}, fixture.runner.getCalls())
}

// statusRunner 对服务程序 version 返回固定版本，对 launchctl print 记录调用并成功。
type statusRunner struct {
	versionOutput string
	printedLabels []string
}

func (runner *statusRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	if name == "launchctl" {
		if len(args) == 2 && args[0] == "print" {
			runner.printedLabels = append(runner.printedLabels, args[1])
		}

		return nil, nil
	}

	return []byte(runner.versionOutput), nil
}

func TestInstallRecordsSunshineSkippedWhenOptional(t *testing.T) {
	fixture := newInstallFixture(t)
	options := fixture.options()
	options.IsSunshineOptional = true

	require.NoError(t, Install(context.Background(), options))

	record, err := macdeploy.ReadInstallRecord(fixture.layout)
	require.NoError(t, err)
	assert.True(t, record.IsSunshineSkipped)
}

func TestInstallRecordsSunshineNotSkippedWhenPayloadPresent(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	options := fixture.options()
	options.IsSunshineOptional = true

	require.NoError(t, Install(context.Background(), options))

	record, err := macdeploy.ReadInstallRecord(fixture.layout)
	require.NoError(t, err)
	assert.False(t, record.IsSunshineSkipped)
}

func TestQueryStatusReadyAfterInstallSkippedSunshine(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("部署状态查询只在 macOS 上执行")
	}

	fixture := newInstallFixture(t)
	options := fixture.options()
	options.IsSunshineOptional = true

	require.NoError(t, Install(context.Background(), options))

	runner := &statusRunner{versionOutput: version.Get() + "\n"}

	status, err := macdeploy.QueryStatus(context.Background(), fixture.layout, runner, version.Get())
	require.NoError(t, err)

	assert.Equal(t, macdeploy.StateReady, status.State)
	assert.Equal(t, []string{"system/" + macdeploy.CoreLabel}, runner.printedLabels)
}

func TestInstallCleansResidueWhenHelperMissing(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)

	residueFile := filepath.Join(fixture.layout.DataDir(), "old-state.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(residueFile), 0o755))
	require.NoError(t, os.WriteFile(residueFile, []byte("old"), 0o644))

	require.NoError(t, Install(context.Background(), fixture.options()))

	assert.NoFileExists(t, residueFile)
	assert.FileExists(t, fixture.layout.InstallRecordFile())

	calls := fixture.runner.getCalls()
	require.GreaterOrEqual(t, len(calls), 6)
	assert.Contains(t, calls, "tccutil reset ScreenCapture com.desklink.app")
	assert.Equal(t, "launchctl bootstrap system "+fixture.layout.CorePlist(), calls[len(calls)-1])
	assert.Less(t, slices.Index(calls, "tccutil reset ScreenCapture com.desklink.app"), slices.Index(calls, "launchctl bootout system/com.desklink.core"))
}

func TestInstallKeepsDataWhenAlreadyDeployed(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)

	fixture.markDeployed(t)

	keepFile := filepath.Join(fixture.layout.DataDir(), "tailnet", "state.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(keepFile), 0o755))
	require.NoError(t, os.WriteFile(keepFile, []byte("keep"), 0o600))

	require.NoError(t, Install(context.Background(), fixture.options()))

	assert.FileExists(t, keepFile)

	helperContent, err := os.ReadFile(fixture.layout.HelperBinary())
	require.NoError(t, err)
	assert.Equal(t, "helper-binary", string(helperContent))
	assert.Len(t, fixture.runner.getCalls(), 4)
}

func TestInstallIgnoresServicesNotLoaded(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	fixture.runner.handler = func(call string) error {
		if strings.Contains(call, "bootout") {
			return &macdeploy.ExitError{Name: "launchctl", ExitCode: 113, Stderr: "Could not find service"}
		}

		return nil
	}

	require.NoError(t, Install(context.Background(), fixture.options()))

	assert.Len(t, fixture.runner.getCalls(), 4)
}

func TestInstallFailsWhenBootoutFails(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	fixture.runner.handler = func(call string) error {
		if strings.Contains(call, "bootout") {
			return &macdeploy.ExitError{Name: "launchctl", ExitCode: 1, Stderr: "Operation not permitted"}
		}

		return nil
	}

	err := Install(context.Background(), fixture.options())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "卸载旧服务 com.desklink.sunshine 失败")
	assert.NoFileExists(t, fixture.layout.HelperBinary())
	assert.Len(t, fixture.runner.getCalls(), 1)
}

func TestInstallKeepsCopiedFilesWhenBootstrapFails(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	bootstrapErr := errors.New("bootstrap 失败")
	fixture.runner.handler = func(call string) error {
		if strings.HasPrefix(call, "launchctl bootstrap") {
			return bootstrapErr
		}

		return nil
	}

	err := Install(context.Background(), fixture.options())

	require.ErrorIs(t, err, bootstrapErr)
	assert.Contains(t, err.Error(), "加载服务")
	assert.FileExists(t, fixture.layout.HelperBinary())
	assert.FileExists(t, fixture.layout.CorePlist())
	assert.Len(t, fixture.runner.getCalls(), 3)
}

func TestInstallFailsWhenHelperSourceMissing(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	options := fixture.options()
	options.HelperSource = filepath.Join(t.TempDir(), "missing")

	err := Install(context.Background(), options)

	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Contains(t, err.Error(), "复制服务程序失败")
	assert.NoFileExists(t, fixture.layout.CorePlist())
}

func TestInstallFailsWhenOwnerChangeFails(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	options := fixture.options()
	ownerErr := errors.New("operation not permitted")
	options.ChangeOwner = func(string) error { return ownerErr }

	err := Install(context.Background(), options)

	require.ErrorIs(t, err, ownerErr)
	assert.NoFileExists(t, fixture.layout.HelperBinary())

	entries, readErr := os.ReadDir(filepath.Dir(fixture.layout.HelperBinary()))
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestInstallRejectsMissingLayout(t *testing.T) {
	fixture := newInstallFixture(t)
	options := fixture.options()
	options.Layout = macdeploy.Layout{}

	err := Install(context.Background(), options)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "缺少部署布局")
}

func TestIsServiceNotLoaded(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "退出码 3", err: &macdeploy.ExitError{ExitCode: 3}, expected: true},
		{name: "退出码 5", err: &macdeploy.ExitError{ExitCode: 5}, expected: true},
		{name: "退出码 113", err: &macdeploy.ExitError{ExitCode: 113}, expected: true},
		{name: "stderr 含 Could not find", err: &macdeploy.ExitError{ExitCode: 1, Stderr: "Could not find service"}, expected: true},
		{name: "stderr 含 No such process", err: &macdeploy.ExitError{ExitCode: 1, Stderr: "No such process"}, expected: true},
		{name: "其他退出码", err: &macdeploy.ExitError{ExitCode: 1, Stderr: "denied"}, expected: false},
		{name: "非退出错误", err: errors.New("启动失败"), expected: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, isServiceNotLoaded(testCase.err))
		})
	}
}
