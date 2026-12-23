// 服务默认运行配置解析的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package daemon

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultOptionsUsesEnvironmentOverrides(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(DataDirEnv, dataDir)
	t.Setenv(HostnameEnv, "office-pc")
	t.Setenv(SunshineBinaryEnv, "/opt/sunshine/sunshine")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Equal(t, "office-pc", options.TailnetConfig.Hostname)
	assert.Equal(t, filepath.Join(dataDir, "tailnet"), options.TailnetConfig.StateDir)
	assert.Nil(t, options.NewTailnetNode)
	assert.Equal(t, ":47980", options.RemoteAPIAddress)
	assert.Equal(t, filepath.Join(dataDir, "local-api.json"), options.LocalAPIDiscoveryPath)
	assert.Equal(t, filepath.Join(dataDir, "remote-control.json"), options.RemoteSettingsPath)
	assert.Equal(t, localapi.DiscoveryAccess{}, options.LocalAPIAccess, "覆盖数据目录时发现文件只有所有者可读")
	assert.Equal(t, "/opt/sunshine/sunshine", options.SunshineBinaryPath)
	assert.Equal(t, filepath.Join(dataDir, "sunshine"), options.SunshineConfigDir)
	assert.Equal(t, filepath.Join(dataDir, "connections.json"), options.ConnectionStatePath)
	assert.Equal(t, filepath.Join(dataDir, "connection-records.json"), getConnectionRecordsPath(options))
	assert.Equal(t, filepath.Join(dataDir, "receive-dir.json"), getReceiveDirectoryPath(options))
}

func TestDefaultOptionsLeavesSunshineBinaryEmptyWithoutEnvironment(t *testing.T) {
	t.Setenv(DataDirEnv, t.TempDir())
	t.Setenv(SunshineBinaryEnv, "")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Empty(t, options.SunshineBinaryPath, "未设置环境变量时不启动 Sunshine")
}

func TestGetLocalAPIAccessOpensFileToAdminGroupOnlyOnMacOSSystemDirectory(t *testing.T) {
	t.Setenv(DataDirEnv, "")

	access := getLocalAPIAccess()

	if runtime.GOOS == "darwin" {
		assert.Equal(t, localapi.DiscoveryAccess{Mode: 0o640, GroupName: "admin"}, access)
	} else {
		assert.Equal(t, localapi.DiscoveryAccess{}, access)
	}

	t.Setenv(DataDirEnv, t.TempDir())

	assert.Equal(t, localapi.DiscoveryAccess{}, getLocalAPIAccess())
}

func TestDefaultOptionsFallsBackToComputerName(t *testing.T) {
	t.Setenv(DataDirEnv, t.TempDir())
	t.Setenv(HostnameEnv, "")

	computerName, err := os.Hostname()
	require.NoError(t, err)

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Equal(t, computerName, options.TailnetConfig.Hostname)
}

func TestGetDataDirUsesSystemLocationWithoutOverride(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	t.Setenv("ProgramData", `C:\ProgramData`)

	dataDir, err := getDataDir()

	require.NoError(t, err)

	switch runtime.GOOS {
	case "darwin":
		assert.Equal(t, "/Library/Application Support/DeskLink", dataDir)
	case "windows":
		assert.Equal(t, filepath.Join(`C:\ProgramData`, "DeskLink"), dataDir)
	default:
		assert.Equal(t, "DeskLink", filepath.Base(dataDir))
	}
}

func TestDefaultOptionsDisablesAppWatchWithDataDirOverride(t *testing.T) {
	t.Setenv(DataDirEnv, t.TempDir())
	t.Setenv(DisableAppWatchEnv, "")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Nil(t, options.AppWatch)
}

func TestDefaultOptionsDisablesAppWatchWithDisableEnv(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	t.Setenv(DisableAppWatchEnv, "1")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Nil(t, options.AppWatch)
}

func TestDefaultOptionsSkipsAppWatchWhenNotRunningFromHelperPath(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	t.Setenv(DisableAppWatchEnv, "")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Nil(t, options.AppWatch)
}

func TestCreateAppWatchRequiresDarwinAndHelperPath(t *testing.T) {
	layout, err := macdeploy.NewLayout(t.TempDir())
	require.NoError(t, err)

	logger := slog.New(slog.DiscardHandler)
	testCases := []struct {
		name           string
		goos           string
		executablePath string
		isCreated      bool
	}{
		{name: "darwin 且路径一致", goos: "darwin", executablePath: layout.HelperBinary(), isCreated: true},
		{name: "非 darwin", goos: "windows", executablePath: layout.HelperBinary(), isCreated: false},
		{name: "linux", goos: "linux", executablePath: layout.HelperBinary(), isCreated: false},
		{name: "路径在应用包内", goos: "darwin", executablePath: "/Applications/DeskLink.app/Contents/Resources/desk-link", isCreated: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			appWatch, createErr := createAppWatch(testCase.goos, testCase.executablePath, layout, logger)

			require.NoError(t, createErr)

			if testCase.isCreated {
				assert.NotNil(t, appWatch)
			} else {
				assert.Nil(t, appWatch)
			}
		})
	}
}

// locateFixture 保存定位测试用的布局、存在文件集合、环境变量与日志缓冲。
type locateFixture struct {
	layout      macdeploy.Layout
	existing    map[string]bool
	logOutput   *bytes.Buffer
	logger      *slog.Logger
	environment map[string]string
}

// newLocateFixture 创建以临时目录为根的部署布局和空的文件集合。
func newLocateFixture(t *testing.T) *locateFixture {
	t.Helper()

	layout, err := macdeploy.NewLayout(t.TempDir())
	require.NoError(t, err)

	logOutput := &bytes.Buffer{}

	return &locateFixture{
		layout:      layout,
		existing:    map[string]bool{},
		logOutput:   logOutput,
		logger:      slog.New(slog.NewTextHandler(logOutput, nil)),
		environment: map[string]string{},
	}
}

// resolve 以注入的环境变量与文件集合调用 resolveSunshineLaunch。
func (fixture *locateFixture) resolve(goos string, executablePath string) (sunshineLaunch, error) {
	return resolveSunshineLaunch(goos, executablePath, func(name string) string {
		return fixture.environment[name]
	}, func(path string) bool {
		return fixture.existing[path]
	}, fixture.resolveExecutable, fixture.layout, fixture.logger)
}

// resolveExecutable 模拟按 Sunshine.app 路径解析可执行文件，任何已存在的 Contents/MacOS 下文件都视为可执行文件。
func (fixture *locateFixture) resolveExecutable(appBundle string) (string, bool) {
	macosDir := filepath.Join(appBundle, "Contents", "MacOS")

	for path := range fixture.existing {
		if filepath.Dir(path) == macosDir {
			return path, true
		}
	}

	return "", false
}

func writeSunshineLaunchRecord(t *testing.T, fixture *locateFixture, binary string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(binary), 0o755))
	require.NoError(t, os.WriteFile(binary, []byte("signed-binary"), 0o755))
	fixture.existing[binary] = true
	signature, err := macdeploy.GetSunshineSignatureIdentity(binary)
	require.NoError(t, err)
	require.NoError(t, macdeploy.WriteInstallRecord(fixture.layout, macdeploy.InstallRecord{
		SunshineUser:      &macdeploy.ConsoleUser{UID: 501, GID: 20},
		SunshineSignature: signature,
	}))
}

func TestInstalledMacOSDoesNotUseLegacyOrOverrideSunshine(t *testing.T) {
	fixture := newLocateFixture(t)
	fixture.environment[SunshineBinaryEnv] = "/path/to/development/sunshine"
	fixture.existing[fixture.layout.SunshineBinary()] = true

	launch, err := fixture.resolve("darwin", fixture.layout.HelperBinary())

	require.NoError(t, err)
	assert.True(t, launch.IsInstalledMacOS)
	assert.Empty(t, launch.BinaryPath)
	assert.Nil(t, launch.ServiceControl)
}

func TestResolveSunshineLaunchPrefersEnvironmentOverride(t *testing.T) {
	fixture := newLocateFixture(t)
	fixture.environment[SunshineBinaryEnv] = "/opt/sunshine/sunshine"
	fixture.existing[fixture.layout.SunshineBinary()] = true

	launch, err := fixture.resolve("darwin", "/usr/local/bin/desk-link")

	require.NoError(t, err)
	assert.Equal(t, "/opt/sunshine/sunshine", launch.BinaryPath)
	assert.Nil(t, launch.ServiceControl, "环境变量覆盖时以子进程启动")
	assert.Empty(t, launch.ServiceName)
}

func TestResolveSunshineLaunchUsesServiceModeWhenDarwinDeployed(t *testing.T) {
	fixture := newLocateFixture(t)
	writeSunshineLaunchRecord(t, fixture, fixture.layout.SunshineBinary())

	launch, err := fixture.resolve("darwin", fixture.layout.HelperBinary())

	require.NoError(t, err)
	assert.Equal(t, fixture.layout.SunshineBinary(), launch.BinaryPath)
	assert.NotNil(t, launch.ServiceControl)
	assert.Equal(t, macdeploy.SunshineLabel, launch.ServiceName)
}

func TestResolveSunshineLaunchUsesServiceModeWhenDeployedExecutableIsRenamed(t *testing.T) {
	fixture := newLocateFixture(t)
	renamedBinary := filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "MacOS", "Sunshine")
	writeSunshineLaunchRecord(t, fixture, renamedBinary)

	launch, err := fixture.resolve("darwin", fixture.layout.HelperBinary())

	require.NoError(t, err)
	assert.Equal(t, renamedBinary, launch.BinaryPath)
	assert.NotNil(t, launch.ServiceControl)
	assert.Equal(t, macdeploy.SunshineLabel, launch.ServiceName)
	assert.NotContains(t, fixture.logOutput.String(), "没有找到内置 Sunshine")
}

func TestResolveSunshineLaunchDisablesWhenDarwinDeployedWithoutSunshineApp(t *testing.T) {
	fixture := newLocateFixture(t)

	launch, err := fixture.resolve("darwin", fixture.layout.HelperBinary())

	require.NoError(t, err)
	assert.Empty(t, launch.BinaryPath)
	assert.Nil(t, launch.ServiceControl)
	assert.Contains(t, fixture.logOutput.String(), formatLogValue(fixture.layout.SunshineBinary()))
}

func TestResolveSunshineLaunchUsesSubprocessInsideAppBundle(t *testing.T) {
	fixture := newLocateFixture(t)
	appDir := filepath.Join(t.TempDir(), "DeskLink.app")
	executablePath := filepath.Join(appDir, "Contents", "Resources", "desk-link")
	bundledBinary := filepath.Join(appDir, filepath.FromSlash(macdeploy.SunshineBundleRelativePath), "Contents", "MacOS", "sunshine")
	fixture.existing[bundledBinary] = true

	launch, err := fixture.resolve("darwin", executablePath)

	require.NoError(t, err)
	assert.Equal(t, bundledBinary, launch.BinaryPath)
	assert.Nil(t, launch.ServiceControl, "应用包内直接运行时以子进程启动")
	assert.Empty(t, launch.ServiceName)
}

func TestResolveSunshineLaunchUsesSubprocessInsideAppBundleWithRenamedExecutable(t *testing.T) {
	fixture := newLocateFixture(t)
	appDir := filepath.Join(t.TempDir(), "DeskLink.app")
	executablePath := filepath.Join(appDir, "Contents", "Resources", "desk-link")
	bundledBinary := filepath.Join(appDir, filepath.FromSlash(macdeploy.SunshineBundleRelativePath), "Contents", "MacOS", "Sunshine")
	fixture.existing[bundledBinary] = true

	launch, err := fixture.resolve("darwin", executablePath)

	require.NoError(t, err)
	assert.Equal(t, bundledBinary, launch.BinaryPath)
	assert.Nil(t, launch.ServiceControl)
	assert.Empty(t, launch.ServiceName)
	assert.NotContains(t, fixture.logOutput.String(), "没有找到内置 Sunshine")
}

// plistRunner 对 plutil 调用返回固定的 CFBundleExecutable 值。
type plistRunner struct {
	executableName string
}

// Run 实现 macdeploy.CommandRunner。
func (runner plistRunner) Run(_ context.Context, _ string, _ ...string) ([]byte, error) {
	return []byte(runner.executableName + "\n"), nil
}

func TestResolveSunshineLaunchSharesExecutableResolutionWithDeploy(t *testing.T) {
	fixture := newLocateFixture(t)
	macosDir := filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "MacOS")
	require.NoError(t, os.MkdirAll(macosDir, 0o755))
	writeSunshineLaunchRecord(t, fixture, filepath.Join(macosDir, "SunshineApp"))

	resolveExecutable := func(appBundle string) (string, bool) {
		executableName, resolveErr := macdeploy.ResolveSunshineExecutable(context.Background(), plistRunner{executableName: "SunshineApp"}, appBundle)
		if resolveErr != nil {
			return "", false
		}

		return filepath.Join(appBundle, "Contents", "MacOS", executableName), true
	}

	launch, err := resolveSunshineLaunch("darwin", fixture.layout.HelperBinary(), func(string) string { return "" }, isRegularFile, resolveExecutable, fixture.layout, fixture.logger)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(macosDir, "SunshineApp"), launch.BinaryPath)
	assert.Equal(t, macdeploy.SunshineLabel, launch.ServiceName)
}

func TestResolveSunshineLaunchIgnoresPathsOutsideAppBundle(t *testing.T) {
	fixture := newLocateFixture(t)
	appDir := filepath.Join(t.TempDir(), "DeskLink.app")
	bundledBinary := filepath.Join(appDir, filepath.FromSlash(macdeploy.SunshineBundleRelativePath), "Contents", "MacOS", "sunshine")
	fixture.existing[bundledBinary] = true

	testCases := []struct {
		name           string
		goos           string
		executablePath string
	}{
		{name: "程序名不是 desk-link", goos: "darwin", executablePath: filepath.Join(appDir, "Contents", "Resources", "other")},
		{name: "不在 Resources 目录", goos: "darwin", executablePath: filepath.Join(appDir, "Contents", "MacOS", "desk-link")},
		{name: "不在 app 目录内", goos: "darwin", executablePath: filepath.Join(t.TempDir(), "Contents", "Resources", "desk-link")},
		{name: "linux 不走应用包规则", goos: "linux", executablePath: filepath.Join(appDir, "Contents", "Resources", "desk-link")},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			launch, err := fixture.resolve(testCase.goos, testCase.executablePath)

			require.NoError(t, err)
			assert.Empty(t, launch.BinaryPath)
			assert.Nil(t, launch.ServiceControl)
		})
	}
}

func TestResolveSunshineLaunchUsesServiceModeInWindowsInstallDir(t *testing.T) {
	fixture := newLocateFixture(t)
	installDir := t.TempDir()
	sunshineBinary := filepath.Join(installDir, "sunshine", "sunshine.exe")
	fixture.existing[sunshineBinary] = true

	launch, err := fixture.resolve("windows", filepath.Join(installDir, "desk-link.exe"))

	require.NoError(t, err)
	assert.Equal(t, sunshineBinary, launch.BinaryPath)
	assert.NotNil(t, launch.ServiceControl)
	assert.Equal(t, "desk-link-sunshine", launch.ServiceName)
}

func TestResolveSunshineLaunchPlacesWindowsConfigFileNextToSunshineExe(t *testing.T) {
	fixture := newLocateFixture(t)
	installDir := filepath.Join(t.TempDir(), "DeskLink")
	sunshineDir := filepath.Join(installDir, "sunshine")
	fixture.existing[filepath.Join(sunshineDir, "sunshine.exe")] = true

	launch, err := fixture.resolve("windows", filepath.Join(installDir, "desk-link.exe"))

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(sunshineDir, "config", "sunshine.conf"), launch.ConfigFile, "sunshinesvc 不转交参数，sunshine.exe 无参数时读取自身目录下 config 里的配置")
}

func TestResolveSunshineLaunchLeavesConfigFileEmptyOutsideWindowsServiceMode(t *testing.T) {
	fixture := newLocateFixture(t)

	fixture.environment[SunshineBinaryEnv] = "/opt/sunshine/sunshine"

	overrideLaunch, err := fixture.resolve("windows", `C:\Program Files\DeskLink\desk-link.exe`)

	require.NoError(t, err)
	assert.Empty(t, overrideLaunch.ConfigFile, "环境变量覆盖的子进程模式沿用数据目录下的配置文件")

	delete(fixture.environment, SunshineBinaryEnv)

	deployedBinary := filepath.Join(fixture.layout.SunshineAppBundle(), "Contents", "MacOS", "sunshine")
	writeSunshineLaunchRecord(t, fixture, deployedBinary)

	launch, err := fixture.resolve("darwin", fixture.layout.HelperBinary())

	require.NoError(t, err)
	assert.Equal(t, fixture.layout.SunshineConfigFile(), launch.ConfigFile)
}

func TestResolveSunshineLaunchDisablesAndWarnsWhenNothingFound(t *testing.T) {
	fixture := newLocateFixture(t)
	installDir := t.TempDir()

	testCases := []struct {
		name           string
		goos           string
		executablePath string
		checkedPath    string
	}{
		{name: "darwin 已部署", goos: "darwin", executablePath: fixture.layout.HelperBinary(), checkedPath: fixture.layout.SunshineBinary()},
		{name: "windows 安装目录", goos: "windows", executablePath: filepath.Join(installDir, "desk-link.exe"), checkedPath: filepath.Join(installDir, "sunshine", "sunshine.exe")},
		{name: "linux", goos: "linux", executablePath: "/usr/bin/desk-link", checkedPath: ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture.logOutput.Reset()

			launch, err := fixture.resolve(testCase.goos, testCase.executablePath)

			require.NoError(t, err)
			assert.Empty(t, launch.BinaryPath)
			assert.Nil(t, launch.ServiceControl)
			assert.Equal(t, 1, bytes.Count(fixture.logOutput.Bytes(), []byte("level=WARN")), "只记录一条告警")
			assert.Contains(t, fixture.logOutput.String(), formatLogValue(testCase.checkedPath))
		})
	}
}

func TestResolveSunshineLaunchRejectsEmptyExecutablePathWithoutOverride(t *testing.T) {
	fixture := newLocateFixture(t)

	_, err := fixture.resolve("darwin", "")

	require.Error(t, err)
}

func TestSunshineConfigDirMatchesDarwinServiceConfigFile(t *testing.T) {
	// macOS 的绝对路径在 Windows 上不是绝对路径，sunshine.NewLayout 按本机规则校验，只能在 Unix 上核验
	if runtime.GOOS == "windows" {
		t.Skip("macOS 配置目录核验依赖 Unix 绝对路径规则，由 macOS 构建执行")
	}

	layout, err := macdeploy.NewLayout("")
	require.NoError(t, err)

	dataDir, err := getDataDirForSystem("darwin", func(string) string { return "" })
	require.NoError(t, err)

	configDir := filepath.Join(dataDir, sunshineDirName)
	sunshineLayout, err := sunshine.NewLayout(configDir)
	require.NoError(t, err)

	assert.Equal(t, layout.SunshineConfigDir(), configDir)
	assert.Equal(t, layout.SunshineConfigFile(), sunshineLayout.ConfigFile(), "服务参数中的 sunshine.conf 必须是 desk-link 写的那个")
}

func TestSunshineConfigDirMatchesWindowsServiceConfigFile(t *testing.T) {
	programData := t.TempDir()

	dataDir, err := getDataDirForSystem("windows", func(name string) string {
		if name == "ProgramData" {
			return programData
		}

		return ""
	})
	require.NoError(t, err)

	configDir := filepath.Join(dataDir, sunshineDirName)
	sunshineLayout, err := sunshine.NewLayout(configDir)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(programData, "DeskLink", "sunshine"), configDir)
	assert.Equal(t, filepath.Join(programData, "DeskLink", "sunshine", "sunshine.conf"), sunshineLayout.ConfigFile())
}

func TestDefaultOptionsKeepsServiceControlNilWithEnvironmentOverride(t *testing.T) {
	t.Setenv(DataDirEnv, t.TempDir())
	t.Setenv(SunshineBinaryEnv, "/opt/sunshine/sunshine")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Nil(t, options.SunshineServiceControl)
}

// formatLogValue 按 slog 文本格式转换路径，路径含空格时日志会加引号并转义反斜杠
func formatLogValue(value string) string {
	var output bytes.Buffer
	slog.New(slog.NewTextHandler(&output, nil)).Info("", slog.String("value", value))

	_, formatted, _ := strings.Cut(strings.TrimSpace(output.String()), " value=")

	return formatted
}

func TestBuildDefaultOptionsPassesWindowsConfigFileFromLaunch(t *testing.T) {
	dataDir := t.TempDir()
	configFile := filepath.Join(`C:\Program Files`, "DeskLink", "sunshine", "config", "sunshine.conf")

	options := buildDefaultOptions(dataDir, "office-pc", nil, sunshineLaunch{
		BinaryPath: `C:\Program Files\DeskLink\sunshine\sunshine.exe`,
		ConfigFile: configFile,
	})

	assert.Equal(t, configFile, options.SunshineConfigFile)
	assert.Equal(t, filepath.Join(dataDir, "sunshine"), options.SunshineConfigDir, "状态与凭据目录不变")
}

func TestBuildDefaultOptionsLeavesConfigFileEmptyWithoutLaunchConfigFile(t *testing.T) {
	options := buildDefaultOptions(t.TempDir(), "office-pc", nil, sunshineLaunch{BinaryPath: "/opt/sunshine/sunshine"})

	assert.Empty(t, options.SunshineConfigFile, "macOS 与子进程模式沿用数据目录下的配置文件")
}
