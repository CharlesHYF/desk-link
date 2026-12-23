//go:build !windows

// 部署流程的单元测试，全部使用临时目录布局与假命令执行器
// 创建日期：2026-12-06
// 修改日期：2026-12-09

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

const legacySunshineQueryCommand = "/bin/launchctl print system/com.desklink.sunshine"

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
	// outputHandler 为 nil 时所有命令输出为空。
	outputHandler func(call string) []byte
}

func (runner *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := strings.Join(append([]string{name}, args...), " ")

	runner.mu.Lock()
	runner.calls = append(runner.calls, call)
	runner.mu.Unlock()

	var output []byte
	if runner.outputHandler != nil {
		output = runner.outputHandler(call)
	}

	if runner.handler != nil {
		if err := runner.handler(call); err != nil {
			return output, err
		}
	}

	if call == legacySunshineQueryCommand {
		return nil, &macdeploy.ExitError{Name: "launchctl", ExitCode: 113}
	}

	return output, nil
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

// writeTestSunshine 在应用包内构造含 Frameworks 相对符号链接与签名目录的假 Sunshine.app。
func writeTestSunshine(t *testing.T, appBundlePath string) {
	t.Helper()

	writeTestSunshineWithExecutable(t, appBundlePath, macdeploy.SunshineExecutableName)
}

// writeTestSunshineWithExecutable 构造假 Sunshine.app，可执行文件名可指定。
func writeTestSunshineWithExecutable(t *testing.T, appBundlePath string, executableName string) {
	t.Helper()

	sunshineApp := filepath.Join(appBundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))
	frameworkVersionDir := filepath.Join(sunshineApp, "Contents", "Frameworks", "Demo.framework", "Versions", "A")
	require.NoError(t, os.MkdirAll(frameworkVersionDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(sunshineApp, "Contents", "MacOS"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(sunshineApp, "Contents", "_CodeSignature"), 0o755))

	require.NoError(t, os.WriteFile(filepath.Join(sunshineApp, "Contents", "MacOS", executableName), []byte("sunshine-binary"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sunshineApp, "Contents", "Info.plist"), []byte("info"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(sunshineApp, "Contents", "_CodeSignature", "CodeResources"), []byte("signature"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(frameworkVersionDir, "Demo"), []byte("framework-binary"), 0o755))

	require.NoError(t, os.Symlink("../Frameworks", filepath.Join(sunshineApp, "Contents", "MacOS", "Frameworks")))
	require.NoError(t, os.Symlink("A", filepath.Join(sunshineApp, "Contents", "Frameworks", "Demo.framework", "Versions", "Current")))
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
		ConsoleUser: func() (macdeploy.ConsoleUser, error) {
			return macdeploy.ConsoleUser{UID: 501, GID: 20}, nil
		},
		PrepareSunshineStorage: func(_ macdeploy.Layout, _ macdeploy.ConsoleUser) error {
			return nil
		},
		StopLegacySunshine: func(context.Context, macdeploy.Layout) error {
			return nil
		},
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

	expectedCorePlist, err := macdeploy.BuildCorePlistForApp(fixture.layout, fixture.appBundlePath)
	require.NoError(t, err)
	actualCorePlist, err := os.ReadFile(fixture.layout.CorePlist())
	require.NoError(t, err)
	assert.Equal(t, string(expectedCorePlist), string(actualCorePlist))

	expectedSunshinePlist, err := macdeploy.BuildSunshinePlist(fixture.layout)
	require.NoError(t, err)
	actualSunshinePlist, err := os.ReadFile(fixture.layout.SunshineAgentPlist())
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

	calls := fixture.runner.getCalls()
	require.Len(t, calls, 7)
	assert.Contains(t, calls[0], "/usr/bin/codesign --verify")
	assert.Equal(t, "/bin/launchctl print gui/501", calls[1])
	assert.Equal(t, "launchctl bootout system/com.desklink.core", calls[2])
	assert.Equal(t, "/bin/launchctl bootout system/com.desklink.sunshine", calls[3])
	assert.Equal(t, legacySunshineQueryCommand, calls[4])
	assert.Contains(t, calls[5], "/usr/bin/codesign --verify")
	assert.Contains(t, calls[5], "/.sunshine-app.")
	assert.Equal(t, "launchctl bootstrap system "+fixture.layout.CorePlist(), calls[6])
	assert.NoFileExists(t, fixture.layout.SunshinePlist())
	require.NotNil(t, record.SunshineUser)
	assert.Equal(t, uint32(501), record.SunshineUser.UID)
	assert.NotEmpty(t, record.SunshineSignature)

	assert.Len(t, fixture.ownedPaths, 3)
}

func TestInstallCopiesSunshineAppBundleReplacingOldBin(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)

	staleFile := filepath.Join(fixture.layout.SunshineBinDir(), "stale.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(staleFile), 0o755))
	require.NoError(t, os.WriteFile(staleFile, []byte("old"), 0o644))
	oldBinary := filepath.Join(fixture.layout.SunshineBinDir(), "sunshine")
	require.NoError(t, os.WriteFile(oldBinary, []byte("old-binary"), 0o755))

	require.NoError(t, Install(context.Background(), fixture.options()))

	assert.NoFileExists(t, staleFile)
	assert.NoFileExists(t, oldBinary)

	binaryInfo, err := os.Stat(fixture.layout.SunshineBinary())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), binaryInfo.Mode().Perm())

	binaryContent, err := os.ReadFile(fixture.layout.SunshineBinary())
	require.NoError(t, err)
	assert.Equal(t, "sunshine-binary", string(binaryContent))

	assert.Equal(t, filepath.Join(fixture.layout.SunshineBinDir(), "Sunshine.app"), fixture.layout.SunshineAppBundle())
	assert.FileExists(t, filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "_CodeSignature", "CodeResources"))
	assert.FileExists(t, filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "Frameworks", "Demo.framework", "Versions", "A", "Demo"))
}

func TestInstallPreservesSunshineSymlinks(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)

	require.NoError(t, Install(context.Background(), fixture.options()))

	frameworksLink := filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "MacOS", "Frameworks")
	frameworksInfo, err := os.Lstat(frameworksLink)
	require.NoError(t, err)
	assert.NotZero(t, frameworksInfo.Mode()&os.ModeSymlink)

	frameworksTarget, err := os.Readlink(frameworksLink)
	require.NoError(t, err)
	assert.Equal(t, "../Frameworks", frameworksTarget)
	assert.FileExists(t, filepath.Join(frameworksLink, "Demo.framework", "Versions", "Current", "Demo"))

	currentTarget, err := os.Readlink(filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "Frameworks", "Demo.framework", "Versions", "Current"))
	require.NoError(t, err)
	assert.Equal(t, "A", currentTarget)
}

func TestInstallWritesSunshinePlistThatOnlyLoads(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)

	require.NoError(t, Install(context.Background(), fixture.options()))

	content, err := os.ReadFile(fixture.layout.SunshineAgentPlist())
	require.NoError(t, err)
	plistText := string(content)

	assert.Contains(t, plistText, "/Contents/MacOS/"+macdeploy.SunshineExecutableName)
	assert.Contains(t, plistText, "<key>RunAtLoad</key>\n\t<false/>")
	assert.Contains(t, plistText, "<key>KeepAlive</key>\n\t<false/>")
	assert.Contains(t, plistText, "<string>Aqua</string>")
	assert.NotContains(t, plistText, fixture.layout.Root())
}

func TestInstallFallsBackToBundleExecutableName(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshineWithExecutable(t, fixture.appBundlePath, "SunshineApp")
	fixture.runner.outputHandler = func(call string) []byte {
		if strings.HasPrefix(call, "plutil -extract CFBundleExecutable raw") {
			return []byte("SunshineApp\n")
		}

		return nil
	}

	require.NoError(t, Install(context.Background(), fixture.options()))

	sourceInfoPlist := filepath.Join(fixture.appBundlePath, "Contents", "Resources", "Sunshine.app", "Contents", "Info.plist")
	assert.Contains(t, fixture.runner.getCalls(), "plutil -extract CFBundleExecutable raw -o - "+sourceInfoPlist)
	assert.FileExists(t, filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "MacOS", "SunshineApp"))

	content, err := os.ReadFile(fixture.layout.SunshineAgentPlist())
	require.NoError(t, err)
	assert.Contains(t, string(content), "/Contents/MacOS/SunshineApp")
	assert.NotContains(t, fixture.runner.getCalls(), "launchctl bootstrap system "+fixture.layout.SunshinePlist())
	assert.Contains(t, fixture.runner.getCalls(), "launchctl bootstrap system "+fixture.layout.CorePlist())
}

func TestInstallFailsWhenSunshineExecutableCannotBeResolved(t *testing.T) {
	testCases := []struct {
		name         string
		plutilOutput string
	}{
		{name: "解析不到名称", plutilOutput: ""},
		{name: "名称含路径分隔符", plutilOutput: "../evil\n"},
		{name: "名称对应文件不存在", plutilOutput: "Missing\n"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newInstallFixture(t)
			writeTestSunshineWithExecutable(t, fixture.appBundlePath, "SunshineApp")
			fixture.runner.outputHandler = func(call string) []byte {
				if strings.HasPrefix(call, "plutil ") {
					return []byte(testCase.plutilOutput)
				}

				return nil
			}

			err := Install(context.Background(), fixture.options())

			require.ErrorIs(t, err, ErrSunshineExecutableMissing)
			assert.NoFileExists(t, fixture.layout.HelperBinary())
			assert.NoFileExists(t, fixture.layout.SunshinePlist())
			calls := fixture.runner.getCalls()
			require.Len(t, calls, 2)
			assert.Contains(t, calls[0], "/usr/bin/codesign --verify")
			assert.Equal(t, "plutil -extract CFBundleExecutable raw -o - "+filepath.Join(fixture.appBundlePath, "Contents", "Resources", "Sunshine.app", "Contents", "Info.plist"), calls[1])
		})
	}
}

func TestInstallFailsWhenOnlyOldSunshineDirectoryExists(t *testing.T) {
	fixture := newInstallFixture(t)
	oldPayload := filepath.Join(fixture.appBundlePath, "Contents", "Resources", "sunshine")
	require.NoError(t, os.MkdirAll(oldPayload, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(oldPayload, "sunshine"), []byte("old"), 0o755))

	err := Install(context.Background(), fixture.options())

	require.ErrorIs(t, err, ErrSunshinePayloadMissing)
	assert.Empty(t, fixture.runner.getCalls())
}

func TestInstallFailsWhenSunshinePayloadIsFile(t *testing.T) {
	fixture := newInstallFixture(t)
	payloadPath := filepath.Join(fixture.appBundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))
	require.NoError(t, os.MkdirAll(filepath.Dir(payloadPath), 0o755))
	require.NoError(t, os.WriteFile(payloadPath, []byte("not a directory"), 0o644))

	err := Install(context.Background(), fixture.options())

	require.ErrorIs(t, err, ErrSunshinePayloadMissing)
	assert.Empty(t, fixture.runner.getCalls())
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
		"launchctl bootout system/com.desklink.core",
		"/bin/launchctl bootout system/com.desklink.sunshine",
		legacySunshineQueryCommand,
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

	status, err := macdeploy.QueryStatus(context.Background(), fixture.layout, runner, macdeploy.ExpectedService{Version: version.Get()})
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
	assert.NotContains(t, calls, "tccutil reset ScreenCapture com.desklink.app")
	assert.Equal(t, "launchctl bootstrap system "+fixture.layout.CorePlist(), calls[len(calls)-1])
	assert.Less(t, slices.Index(calls, "launchctl bootout system/com.desklink.privacy"), slices.Index(calls, "launchctl bootout system/com.desklink.core"))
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
	assert.Len(t, fixture.runner.getCalls(), 7)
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

	assert.Len(t, fixture.runner.getCalls(), 7)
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
	assert.Contains(t, err.Error(), "卸载旧服务 com.desklink.core 失败")
	assert.NoFileExists(t, fixture.layout.HelperBinary())
	assert.Len(t, fixture.runner.getCalls(), 3)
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
	assert.Contains(t, err.Error(), "加载系统服务")
	assert.FileExists(t, fixture.layout.HelperBinary())
	assert.FileExists(t, fixture.layout.CorePlist())
	assert.Len(t, fixture.runner.getCalls(), 7)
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

func TestInstallRejectsUntrustedSunshineUserRecordBeforeMutatingService(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("仅验证 macOS 特权安装记录")
	}

	for _, scenario := range []string{"记录链接", "其他用户可写的记录"} {
		t.Run(scenario, func(t *testing.T) {
			fixture := newInstallFixture(t)
			fixture.markDeployed(t)
			writeTestSunshine(t, fixture.appBundlePath)
			record := macdeploy.InstallRecord{SunshineUser: &macdeploy.ConsoleUser{UID: 501, GID: 20}}
			require.NoError(t, macdeploy.WriteInstallRecord(fixture.layout, record))

			recordPath := fixture.layout.InstallRecordFile()
			if scenario == "记录链接" {
				target := filepath.Join(t.TempDir(), "outside.json")
				require.NoError(t, os.Rename(recordPath, target))
				require.NoError(t, os.Symlink(target, recordPath))
			} else {
				require.NoError(t, os.Chmod(recordPath, 0o666))
			}

			assert.Error(t, Install(t.Context(), fixture.options()))
			assert.NotContains(t, fixture.runner.getCalls(), "launchctl bootout system/"+macdeploy.CoreLabel)
			content, err := os.ReadFile(fixture.layout.HelperBinary())
			require.NoError(t, err)
			assert.Equal(t, "old-helper", string(content))
		})
	}
}

func TestInstallPreservesUnregisteredSunshineAgentBeforeChoosingUser(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	agentPlist := fixture.layout.SunshineAgentPlist()
	require.NoError(t, os.MkdirAll(filepath.Dir(agentPlist), 0o755))
	previousPlist := []byte("previous Sunshine agent")
	require.NoError(t, os.WriteFile(agentPlist, previousPlist, 0o644))

	options := fixture.options()
	didChooseUser := false
	options.ConsoleUser = func() (macdeploy.ConsoleUser, error) {
		didChooseUser = true

		return macdeploy.ConsoleUser{UID: 501, GID: 20}, nil
	}

	assert.Error(t, Install(t.Context(), options))

	assert.False(t, didChooseUser)
	assert.NotContains(t, fixture.runner.getCalls(), "launchctl bootout system/"+macdeploy.CoreLabel)
	assert.NoFileExists(t, fixture.layout.InstallRecordFile())
	assert.NoFileExists(t, fixture.layout.HelperBinary())
	content, err := os.ReadFile(agentPlist)
	require.NoError(t, err)
	assert.Equal(t, previousPlist, content)
}

func TestInstallDoesNotOverwriteResidueWhenLegacySunshineStopIsUnverified(t *testing.T) {
	fixture := newInstallFixture(t)
	writeTestSunshine(t, fixture.appBundlePath)
	residueFile := filepath.Join(fixture.layout.DataDir(), "old-state.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(residueFile), 0o755))
	require.NoError(t, os.WriteFile(residueFile, []byte("previous state"), 0o600))

	legacyStopError := &macdeploy.ExitError{Name: "launchctl", ExitCode: 5, Stderr: "Input/output error"}
	fixture.runner.handler = func(command string) error {
		if command == "/bin/launchctl bootout system/com.desklink.sunshine" || command == legacySunshineQueryCommand {
			return legacyStopError
		}

		return nil
	}

	err := Install(t.Context(), fixture.options())

	require.ErrorIs(t, err, legacyStopError)
	assert.Contains(t, fixture.runner.getCalls(), legacySunshineQueryCommand)
	assert.NotContains(t, fixture.runner.getCalls(), "launchctl bootout system/"+macdeploy.CoreLabel)
	assert.NoFileExists(t, fixture.layout.InstallRecordFile())
	assert.FileExists(t, residueFile)
}

func TestInstallMigratesLegacySunshineWithTrustedOldRecordAndBundle(t *testing.T) {
	fixture := newInstallFixture(t)
	fixture.markDeployed(t)
	writeTestSunshine(t, fixture.appBundlePath)
	legacyPlist := fixture.layout.SunshinePlist()
	require.NoError(t, os.WriteFile(legacyPlist, []byte("legacy Sunshine system job"), 0o644))
	oldRecord := macdeploy.InstallRecord{
		AppBundlePath: "/Applications/DeskLink.app",
		Version:       "0.1.0-dev.1209",
		InstalledAt:   fixture.now,
	}
	require.NoError(t, macdeploy.WriteInstallRecord(fixture.layout, oldRecord))
	require.NoError(t, os.MkdirAll(filepath.Dir(fixture.layout.SunshineBinary()), 0o755))
	require.NoError(t, os.WriteFile(fixture.layout.SunshineBinary(), []byte("legacy Sunshine executable"), 0o755))
	require.NoError(t, os.MkdirAll(fixture.layout.SunshineConfigDir(), 0o755))
	pairingPath := filepath.Join(fixture.layout.SunshineConfigDir(), "sunshine_state.json")
	require.NoError(t, os.WriteFile(pairingPath, []byte("legacy pairing state"), 0o600))

	options := fixture.options()
	didVerifyLegacy := false
	options.StopLegacySunshine = func(_ context.Context, layout macdeploy.Layout) error {
		didVerifyLegacy = true
		assert.Equal(t, fixture.layout.SunshineBinary(), layout.SunshineBinary())
		assert.Contains(t, fixture.runner.getCalls(), legacySunshineQueryCommand)
		content, err := os.ReadFile(layout.SunshineBinary())
		require.NoError(t, err)
		assert.Equal(t, "legacy Sunshine executable", string(content))

		return nil
	}

	require.NoError(t, Install(t.Context(), options))

	assert.True(t, didVerifyLegacy)
	assert.NoFileExists(t, legacyPlist)
	assert.FileExists(t, fixture.layout.SunshineAgentPlist())
	record, err := macdeploy.ReadTrustedInstallRecord(fixture.layout)
	require.NoError(t, err)
	require.NotNil(t, record.SunshineUser)
	assert.Equal(t, uint32(501), record.SunshineUser.UID)
	assert.Equal(t, macdeploy.SunshineExecutableName, record.SunshineExecutable)
	content, err := os.ReadFile(pairingPath)
	require.NoError(t, err)
	assert.Equal(t, "legacy pairing state", string(content))
}
