// InstallerService 的安装信息、目录校验、安装、卸载与并发控制，以及临时副本辅助函数的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/payload"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys/winsysfake"
)

const (
	testRequiredBytes int64 = 10 << 20
	testProductGPL          = "GNU GENERAL PUBLIC LICENSE Version 3"
	testWaitTimeout         = 5 * time.Second
	testPollInterval        = 10 * time.Millisecond
	testLogPath             = "setup-test.log"
	testSelfExeBytes  int64 = 1 << 20
)

// fakePayload 是测试用组件包，把 files 写入目标目录，blockExtract 非空时先等待它关闭。
type fakePayload struct {
	files        map[string]string
	blockExtract chan struct{}
}

func (fake *fakePayload) ProductVersion() string {
	return "1.2.0"
}

func (fake *fakePayload) RequiredBytes() int64 {
	return testRequiredBytes
}

func (fake *fakePayload) Components() []payload.Component {
	return []payload.Component{
		{ID: "desklink", Name: "DeskLink", Version: "1.2.0", License: "GPL-3.0"},
		{ID: "sunshine", Name: "Sunshine", Version: "2025.1", License: "GPL-3.0"},
	}
}

func (fake *fakePayload) LicenseText(componentID string) (string, error) {
	if componentID == "sunshine" {
		return "Sunshine license", nil
	}

	return "", payload.ErrComponentNotFound
}

func (fake *fakePayload) ProductLicenseText() (string, error) {
	return testProductGPL, nil
}

func (fake *fakePayload) Extract(ctx context.Context, destDir string, onProgress func(written int64, total int64)) ([]string, error) {
	if fake.blockExtract != nil {
		select {
		case <-fake.blockExtract:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	names := []string{}

	for name := range fake.files {
		names = append(names, name)
	}

	sort.Strings(names)

	written := []string{}

	for _, name := range names {
		target := filepath.Join(destDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return written, err
		}

		if err := os.WriteFile(target, []byte(fake.files[name]), 0o644); err != nil {
			return written, err
		}

		written = append(written, target)
	}

	return written, nil
}

// recordedEvent 是 recordingEmitter 收到的一条事件。
type recordedEvent struct {
	name string
	data any
}

// recordingEmitter 按顺序记录推送的事件。
type recordingEmitter struct {
	mutex  sync.Mutex
	events []recordedEvent
}

func (emitter *recordingEmitter) Emit(name string, data ...any) bool {
	emitter.mutex.Lock()
	defer emitter.mutex.Unlock()

	emitter.events = append(emitter.events, recordedEvent{name: name, data: data[0]})

	return false
}

// eventsNamed 返回指定名称的全部事件载荷。
func (emitter *recordingEmitter) eventsNamed(name string) []any {
	emitter.mutex.Lock()
	defer emitter.mutex.Unlock()

	payloads := []any{}

	for _, event := range emitter.events {
		if event.name == name {
			payloads = append(payloads, event.data)
		}
	}

	return payloads
}

// stubSessionProbe 返回固定的会话探测结果。
type stubSessionProbe struct {
	hasSession bool
}

func (probe stubSessionProbe) HasActiveSession(context.Context) (bool, error) {
	return probe.hasSession, nil
}

// failingSessionProbe 始终返回探测错误。
type failingSessionProbe struct{}

func (probe failingSessionProbe) HasActiveSession(context.Context) (bool, error) {
	return false, errors.New("探测失败")
}

// serviceEnvironment 汇总一个服务测试需要的目录、内存系统、事件记录与启动记录。
type serviceEnvironment struct {
	t           *testing.T
	root        string
	roots       layout.Roots
	selfExePath string
	fake        *winsysfake.Fake
	payload     *fakePayload
	emitter     *recordingEmitter
	service     *InstallerService
	launchedExe string
	launchArgs  []string
	launchErr   error
	quitCount   int
	chosenDir   string
}

// newServiceEnvironment 在临时目录下创建系统目录根、安装器自身文件与服务，探测器返回 hasSession。
func newServiceEnvironment(t *testing.T, hasSession bool) *serviceEnvironment {
	t.Helper()

	root := t.TempDir()
	roots := layout.Roots{
		ProgramFiles:   filepath.Join(root, "ProgramFiles"),
		ProgramData:    filepath.Join(root, "ProgramData"),
		CommonPrograms: filepath.Join(root, "Programs"),
		CommonDesktop:  filepath.Join(root, "Desktop"),
	}

	selfExePath := filepath.Join(root, "setup.exe")
	require.NoError(t, os.WriteFile(selfExePath, []byte("installer-binary"), 0o755))

	fake := winsysfake.New()
	fake.SetFolders(winsys.Folders{
		ProgramFiles:   roots.ProgramFiles,
		ProgramData:    roots.ProgramData,
		CommonPrograms: roots.CommonPrograms,
		CommonDesktop:  roots.CommonDesktop,
		Temp:           filepath.Join(root, "Temp"),
	})

	env := &serviceEnvironment{
		t:           t,
		root:        root,
		roots:       roots,
		selfExePath: selfExePath,
		fake:        fake,
		payload: &fakePayload{files: map[string]string{
			"desklink.exe":             "desktop",
			"desk-link.exe":            "core",
			"sunshine/sunshinesvc.exe": "sunshine",
			"moonlight/Moonlight.exe":  "moonlight",
		}},
		emitter:   &recordingEmitter{},
		chosenDir: `E:\Chosen`,
	}

	env.service = NewInstallerService(Options{
		System:       fake.System(),
		Payload:      env.payload,
		SessionProbe: stubSessionProbe{hasSession: hasSession},
		Emitter:      env.emitter,
		ChooseDir:    func() (string, error) { return env.chosenDir, nil },
		LaunchProcess: func(exePath string, args []string) error {
			env.launchedExe = exePath
			env.launchArgs = args

			return env.launchErr
		},
		QuitApp:     func() { env.quitCount++ },
		SelfExePath: selfExePath,
		LogPath:     testLogPath,
	})

	t.Cleanup(func() { _ = env.service.ServiceShutdown() })

	return env
}

// defaultLayout 返回默认安装目录的布局。
func (env *serviceEnvironment) defaultLayout() layout.Layout {
	installLayout, err := layout.New(env.roots, "")
	require.NoError(env.t, err)

	return installLayout
}

// seedInstalled 预置已安装的卸载项与磁盘文件，模拟已有的 version 版本。
func (env *serviceEnvironment) seedInstalled(version string) layout.Layout {
	installLayout := env.defaultLayout()

	env.fake.SeedUninstallEntry(winsys.UninstallEntry{
		KeyName:         layout.UninstallKeyName,
		DisplayName:     "DeskLink",
		DisplayVersion:  version,
		InstallLocation: installLayout.InstallDir(),
	})

	for _, path := range []string{
		installLayout.MarkerFile(),
		installLayout.DesktopExe(),
		installLayout.CoreServiceExe(),
		filepath.Join(installLayout.DataDir(), "settings.json"),
	} {
		require.NoError(env.t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(env.t, os.WriteFile(path, []byte("x"), 0o644))
	}

	return installLayout
}

// waitFinished 等待指定名称的结束事件出现并返回它。
func (env *serviceEnvironment) waitFinished(name string) any {
	env.t.Helper()

	require.Eventually(env.t, func() bool {
		return len(env.emitter.eventsNamed(name)) > 0
	}, testWaitTimeout, testPollInterval)

	return env.emitter.eventsNamed(name)[0]
}

func TestGetInstallInfoFreshInstall(t *testing.T) {
	env := newServiceEnvironment(t, false)

	info, err := env.service.GetInstallInfo()
	require.NoError(t, err)

	assert.Equal(t, "1.2.0", info.ProductVersion)
	assert.Equal(t, env.defaultLayout().InstallDir(), info.DefaultInstallDir)
	assert.False(t, info.IsUpgrade)
	assert.Empty(t, info.PreviousVersion)
	assert.Equal(t, testRequiredBytes+int64(len("installer-binary")), info.RequiredBytes)
	assert.Equal(t, []ComponentInfo{
		{ID: "desklink", Name: "DeskLink", Version: "1.2.0", License: "GPL-3.0"},
		{ID: "sunshine", Name: "Sunshine", Version: "2025.1", License: "GPL-3.0"},
	}, info.Components)
}

func TestGetInstallInfoWhenInstalledReportsUpgrade(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")

	info, err := env.service.GetInstallInfo()
	require.NoError(t, err)

	assert.True(t, info.IsUpgrade)
	assert.Equal(t, "1.0.0", info.PreviousVersion)
	assert.Equal(t, installLayout.InstallDir(), info.DefaultInstallDir)
}

func TestGetInstallInfoFailsWithoutPayload(t *testing.T) {
	service := NewInstallerService(Options{System: winsysfake.New().System(), PayloadError: payload.ErrBundleMissing})

	_, err := service.GetInstallInfo()

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrPayloadUnavailable)
	assert.ErrorIs(t, err, payload.ErrBundleMissing)
}

func TestGetLicenseText(t *testing.T) {
	env := newServiceEnvironment(t, false)

	productText, err := env.service.GetLicenseText(ProductLicenseComponent)
	require.NoError(t, err)
	assert.Equal(t, testProductGPL, productText)

	componentText, err := env.service.GetLicenseText("sunshine")
	require.NoError(t, err)
	assert.Equal(t, "Sunshine license", componentText)

	_, err = env.service.GetLicenseText("missing")
	assert.ErrorIs(t, err, payload.ErrComponentNotFound)
}

// resizeSelfExe 把安装器自身文件扩展为 testSelfExeBytes 字节的稀疏文件，返回文件大小。
func (env *serviceEnvironment) resizeSelfExe() int64 {
	env.t.Helper()

	require.NoError(env.t, os.Truncate(env.selfExePath, testSelfExeBytes))

	return testSelfExeBytes
}

func TestValidateInstallDirNormalizesAndChecksSpace(t *testing.T) {
	env := newServiceEnvironment(t, false)

	env.fake.SetFreeBytes(1 << 40)

	enough, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.Equal(t, `D:\Apps\DeskLink`, enough.NormalizedPath)
	assert.Equal(t, uint64(1<<40), enough.FreeBytes)
	assert.True(t, enough.IsEnough)
	assert.Empty(t, enough.ErrorMessage)

	env.fake.SetFreeBytes(uint64(testRequiredBytes) - 1)

	insufficient, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.Equal(t, `D:\Apps\DeskLink`, insufficient.NormalizedPath)
	assert.False(t, insufficient.IsEnough)
	assert.Empty(t, insufficient.ErrorMessage)
}

func TestValidateInstallDirRequiresSafetyMargin(t *testing.T) {
	env := newServiceEnvironment(t, false)
	selfExeBytes := env.resizeSelfExe()

	env.fake.SetFreeBytes(uint64(testRequiredBytes))

	response, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.False(t, response.IsEnough)

	env.fake.SetFreeBytes(uint64(testRequiredBytes) + installMarginBytes)

	response, err = env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.False(t, response.IsEnough)

	env.fake.SetFreeBytes(uint64(testRequiredBytes+selfExeBytes) + installMarginBytes - 1)

	response, err = env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.False(t, response.IsEnough)

	env.fake.SetFreeBytes(uint64(testRequiredBytes+selfExeBytes) + installMarginBytes)

	response, err = env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.True(t, response.IsEnough)
	assert.Empty(t, response.ErrorMessage)
}

func TestValidateInstallDirReportsMissingSelfExe(t *testing.T) {
	fake := winsysfake.New()
	service := NewInstallerService(Options{
		System:      fake.System(),
		Payload:     &fakePayload{},
		SelfExePath: filepath.Join(t.TempDir(), "missing-setup.exe"),
	})
	t.Cleanup(func() { _ = service.ServiceShutdown() })

	fake.SetFreeBytes(1 << 40)

	response, err := service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})

	require.NoError(t, err)
	assert.NotEmpty(t, response.ErrorMessage)
	assert.False(t, response.IsEnough)
	assert.Equal(t, `D:\Apps\DeskLink`, response.NormalizedPath)
}

func TestGetInstallInfoRequiredBytesIncludesSelfExe(t *testing.T) {
	env := newServiceEnvironment(t, false)
	selfExeBytes := env.resizeSelfExe()

	info, err := env.service.GetInstallInfo()
	require.NoError(t, err)

	assert.Equal(t, testRequiredBytes+selfExeBytes, info.RequiredBytes)
}

func TestGetInstallInfoFailsWhenSelfExeMissing(t *testing.T) {
	fake := winsysfake.New()
	service := NewInstallerService(Options{
		System:      fake.System(),
		Payload:     &fakePayload{},
		SelfExePath: filepath.Join(t.TempDir(), "missing-setup.exe"),
	})
	t.Cleanup(func() { _ = service.ServiceShutdown() })

	_, err := service.GetInstallInfo()

	require.Error(t, err)
}

func TestValidateInstallDirRejectsInvalidPaths(t *testing.T) {
	env := newServiceEnvironment(t, false)

	for _, path := range []string{"", "relative\\dir", `C:\`, `C:\a\..\b`, `\\server\share`} {
		response, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: path})
		require.NoError(t, err)

		assert.NotEmpty(t, response.ErrorMessage, path)
		assert.False(t, response.IsEnough, path)
	}
}

func TestValidateInstallDirReportsFreeSpaceQueryFailure(t *testing.T) {
	env := newServiceEnvironment(t, false)
	env.fake.SetError(winsysfake.MethodInfoFreeBytes, "", errors.New("磁盘不可读"))

	response, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.Equal(t, `D:\Apps\DeskLink`, response.NormalizedPath)
	assert.Contains(t, response.ErrorMessage, "可用空间失败")
	assert.Contains(t, response.ErrorMessage, "磁盘不可读")
	assert.False(t, response.IsEnough)
	assert.Zero(t, response.FreeBytes)
}

func TestValidateInstallDirRejectsOtherLocationWhenInstalled(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")

	other, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: `D:\Apps`})
	require.NoError(t, err)

	assert.Equal(t, reasonDirMismatch, other.ErrorMessage)

	same, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: installLayout.InstallDir()})
	require.NoError(t, err)

	assert.Empty(t, same.ErrorMessage)
	assert.True(t, same.IsEnough)
}

// seedUserNotesDir 在临时目录下创建含 my-notes.txt 的 Documents/DeskLinkNotes，返回目录路径。
func (env *serviceEnvironment) seedUserNotesDir() string {
	env.t.Helper()

	notesDir := filepath.Join(env.root, "Documents", "DeskLinkNotes")
	require.NoError(env.t, os.MkdirAll(notesDir, 0o755))
	require.NoError(env.t, os.WriteFile(filepath.Join(notesDir, "my-notes.txt"), []byte("my private notes"), 0o644))

	return notesDir
}

func TestValidateInstallDirRejectsNonEmptyExistingDir(t *testing.T) {
	env := newServiceEnvironment(t, false)
	notesDir := env.seedUserNotesDir()

	env.fake.SetFreeBytes(1 << 40)

	response, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: notesDir})
	require.NoError(t, err)

	assert.Equal(t, reasonDirNotEmpty, response.ErrorMessage)
	assert.Equal(t, notesDir, response.NormalizedPath)
	assert.False(t, response.IsEnough)
}

func TestValidateInstallDirAcceptsEmptyAndMissingDir(t *testing.T) {
	env := newServiceEnvironment(t, false)
	emptyDir := filepath.Join(env.root, "Documents", "DeskLinkEmpty")
	require.NoError(t, os.MkdirAll(emptyDir, 0o755))

	env.fake.SetFreeBytes(1 << 40)

	empty, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: emptyDir})
	require.NoError(t, err)

	assert.Empty(t, empty.ErrorMessage)
	assert.Equal(t, emptyDir, empty.NormalizedPath)
	assert.True(t, empty.IsEnough)

	missing, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: filepath.Join(env.root, "Documents", "DeskLinkMissing")})
	require.NoError(t, err)

	assert.Empty(t, missing.ErrorMessage)
	assert.True(t, missing.IsEnough)
}

func TestValidateInstallDirAllowsNonEmptyDirWhenSameInstallExists(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")

	response, err := env.service.ValidateInstallDir(ValidateInstallDirRequest{Path: installLayout.InstallDir()})
	require.NoError(t, err)

	assert.Empty(t, response.ErrorMessage)
	assert.True(t, response.IsEnough)
}

func TestInstallRejectsNonEmptyExistingDir(t *testing.T) {
	env := newServiceEnvironment(t, false)
	notesDir := env.seedUserNotesDir()

	require.NoError(t, env.service.Install(InstallRequest{InstallDir: notesDir}))

	finished, isFinished := env.waitFinished(EventInstallFinished).(InstallFinishedResponse)
	require.True(t, isFinished)

	assert.False(t, finished.IsSuccess)
	assert.Equal(t, reasonDirNotEmpty, finished.Reason)
	assert.Empty(t, finished.FailedStepID)
	assert.Equal(t, testLogPath, finished.LogPath)

	content, err := os.ReadFile(filepath.Join(notesDir, "my-notes.txt"))
	require.NoError(t, err)
	assert.Equal(t, "my private notes", string(content))

	entries, err := os.ReadDir(notesDir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestInstallSuccessPushesProgressAndFinished(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.defaultLayout()

	require.NoError(t, env.service.Install(InstallRequest{InstallDir: "", CreateDesktopShortcut: true}))

	finished, isFinished := env.waitFinished(EventInstallFinished).(InstallFinishedResponse)
	require.True(t, isFinished)

	assert.True(t, finished.IsSuccess)
	assert.Empty(t, finished.Reason)
	assert.Equal(t, testLogPath, finished.LogPath)

	progressEvents := env.emitter.eventsNamed(EventInstallProgress)
	require.NotEmpty(t, progressEvents)

	lastProgress, isProgress := progressEvents[len(progressEvents)-1].(progress.Progress)
	require.True(t, isProgress)
	assert.Equal(t, progress.StepStartServices, lastProgress.StepID)
	assert.Equal(t, progress.StateDone, lastProgress.State)
	assert.Equal(t, 100, lastProgress.Percent)

	_, err := os.Stat(installLayout.DesktopExe())
	assert.NoError(t, err)
}

func TestInstallFailurePushesReasonStepAndLogPath(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.defaultLayout()

	env.fake.SetError(winsysfake.MethodServiceCreate, "", errors.New("创建服务被拒绝"))

	require.NoError(t, env.service.Install(InstallRequest{}))

	finished, isFinished := env.waitFinished(EventInstallFinished).(InstallFinishedResponse)
	require.True(t, isFinished)

	assert.False(t, finished.IsSuccess)
	assert.Contains(t, finished.Reason, "服务创建失败")
	assert.Equal(t, progress.StepRegisterServices, finished.FailedStepID)
	assert.Equal(t, testLogPath, finished.LogPath)

	_, err := os.Stat(installLayout.DesktopExe())
	assert.True(t, os.IsNotExist(err), "失败后应已回滚安装目录里的文件")
}

func TestInstallFailureForInvalidDirectoryPushesReason(t *testing.T) {
	env := newServiceEnvironment(t, false)

	require.NoError(t, env.service.Install(InstallRequest{InstallDir: "relative"}))

	finished, isFinished := env.waitFinished(EventInstallFinished).(InstallFinishedResponse)
	require.True(t, isFinished)

	assert.False(t, finished.IsSuccess)
	assert.Contains(t, finished.Reason, "安装目录无效")
	assert.Equal(t, testLogPath, finished.LogPath)
}

func TestInstallFailsOnUnsupportedPlatform(t *testing.T) {
	emitter := &recordingEmitter{}
	service := NewInstallerService(Options{
		SystemError: winsys.ErrUnsupportedPlatform,
		Payload:     &fakePayload{},
		Emitter:     emitter,
		LogPath:     testLogPath,
	})

	require.NoError(t, service.Install(InstallRequest{}))

	require.Eventually(t, func() bool {
		return len(emitter.eventsNamed(EventInstallFinished)) > 0
	}, testWaitTimeout, testPollInterval)

	finished, isFinished := emitter.eventsNamed(EventInstallFinished)[0].(InstallFinishedResponse)
	require.True(t, isFinished)

	assert.False(t, finished.IsSuccess)
	assert.Equal(t, "仅支持 Windows", finished.Reason)
	assert.Equal(t, testLogPath, finished.LogPath)
}

func TestInstallRejectsConcurrentSecondCall(t *testing.T) {
	env := newServiceEnvironment(t, false)
	env.payload.blockExtract = make(chan struct{})

	require.NoError(t, env.service.Install(InstallRequest{}))

	assert.ErrorIs(t, env.service.Install(InstallRequest{}), ErrBusy)
	assert.ErrorIs(t, env.service.Uninstall(UninstallRequest{}), ErrBusy)

	close(env.payload.blockExtract)

	finished, isFinished := env.waitFinished(EventInstallFinished).(InstallFinishedResponse)
	require.True(t, isFinished)
	assert.True(t, finished.IsSuccess)

	require.Eventually(t, func() bool {
		return !errors.Is(env.service.Uninstall(UninstallRequest{}), ErrBusy)
	}, testWaitTimeout, testPollInterval)
}

func TestShutdownCancelsRunningInstall(t *testing.T) {
	env := newServiceEnvironment(t, false)
	env.payload.blockExtract = make(chan struct{})

	require.NoError(t, env.service.Install(InstallRequest{}))
	require.NoError(t, env.service.ServiceShutdown())

	finished, isFinished := env.waitFinished(EventInstallFinished).(InstallFinishedResponse)
	require.True(t, isFinished)

	assert.False(t, finished.IsSuccess)
	assert.NotEmpty(t, finished.Reason)
}

// slowFinishEmitter 在推送结束事件前等待一段时间，模拟耗时的回滚。
type slowFinishEmitter struct {
	recordingEmitter
	delay time.Duration
}

func (emitter *slowFinishEmitter) Emit(name string, data ...any) bool {
	if name == EventInstallFinished || name == EventUninstallFinished {
		time.Sleep(emitter.delay)
	}

	return emitter.recordingEmitter.Emit(name, data...)
}

func TestShutdownWaitsForRunningInstallToFinish(t *testing.T) {
	emitter := &slowFinishEmitter{delay: 300 * time.Millisecond}
	payloadFake := &fakePayload{blockExtract: make(chan struct{})}
	service := NewInstallerService(Options{
		SystemError: winsys.ErrUnsupportedPlatform,
		Payload:     payloadFake,
		Emitter:     emitter,
		LogPath:     testLogPath,
	})

	require.NoError(t, service.Install(InstallRequest{}))
	require.NoError(t, service.ServiceShutdown())

	assert.Len(t, emitter.eventsNamed(EventInstallFinished), 1, "ServiceShutdown 返回时安装任务必须已结束")
	assert.ErrorIs(t, service.Install(InstallRequest{}), ErrShuttingDown)
	assert.ErrorIs(t, service.Uninstall(UninstallRequest{}), ErrShuttingDown)
}

func TestShutdownWaitsForRunningUninstallToFinish(t *testing.T) {
	emitter := &slowFinishEmitter{delay: 300 * time.Millisecond}
	service := NewInstallerService(Options{
		SystemError: winsys.ErrUnsupportedPlatform,
		Emitter:     emitter,
		LogPath:     testLogPath,
	})

	require.NoError(t, service.Uninstall(UninstallRequest{}))
	require.NoError(t, service.ServiceShutdown())

	assert.Len(t, emitter.eventsNamed(EventUninstallFinished), 1, "ServiceShutdown 返回时卸载任务必须已结束")
}

func TestShutdownGivesUpAfterTimeout(t *testing.T) {
	emitter := &slowFinishEmitter{delay: 2 * time.Second}
	service := NewInstallerService(Options{
		SystemError:     winsys.ErrUnsupportedPlatform,
		Emitter:         emitter,
		ShutdownTimeout: 50 * time.Millisecond,
		LogPath:         testLogPath,
	})

	require.NoError(t, service.Uninstall(UninstallRequest{}))

	startedAt := time.Now()
	require.NoError(t, service.ServiceShutdown())

	assert.Less(t, time.Since(startedAt), time.Second, "超过等待上限后必须返回")
}

func TestGetUninstallInfoReportsSessionAndDir(t *testing.T) {
	env := newServiceEnvironment(t, true)
	installLayout := env.seedInstalled("1.0.0")

	info, err := env.service.GetUninstallInfo()
	require.NoError(t, err)

	assert.True(t, info.HasActiveSession)
	assert.Equal(t, installLayout.InstallDir(), info.InstallDir)

	idleEnv := newServiceEnvironment(t, false)
	idleEnv.seedInstalled("1.0.0")

	idleInfo, err := idleEnv.service.GetUninstallInfo()
	require.NoError(t, err)

	assert.False(t, idleInfo.HasActiveSession)
}

func TestUninstallPushesLeftoversAndKeptDataDirs(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")

	env.fake.SeedService(winsys.ServiceSpec{Name: layout.ServiceCoreName, BinaryPath: installLayout.CoreServiceExe()}, winsys.ServiceStateRunning)
	env.fake.SetError(winsysfake.MethodServiceDelete, layout.ServiceCoreName, errors.New("服务被占用"))

	require.NoError(t, env.service.Uninstall(UninstallRequest{KeepData: true}))

	finished, isFinished := env.waitFinished(EventUninstallFinished).(UninstallFinishedResponse)
	require.True(t, isFinished)

	assert.True(t, finished.IsSuccess)
	assert.Equal(t, testLogPath, finished.LogPath)
	assert.Contains(t, finished.KeptDataDirs, installLayout.DataDir())
	require.NotEmpty(t, finished.Leftovers)

	hasServiceLeftover := false

	for _, leftover := range finished.Leftovers {
		assert.NotEmpty(t, leftover.Item)
		assert.NotEmpty(t, leftover.Reason)
		assert.NotEmpty(t, leftover.ManualAction)

		if strings.Contains(leftover.Item, layout.ServiceCoreName) {
			hasServiceLeftover = true
		}
	}

	assert.True(t, hasServiceLeftover, "残留项应包含删除失败的服务")

	progressEvents := env.emitter.eventsNamed(EventUninstallProgress)
	assert.NotEmpty(t, progressEvents)

	_, err := os.Stat(filepath.Join(installLayout.DataDir(), "settings.json"))
	assert.NoError(t, err, "保留数据时数据目录不应被删除")
}

func TestUninstallWithoutInstallMarkerPushesFailure(t *testing.T) {
	env := newServiceEnvironment(t, false)

	require.NoError(t, env.service.Uninstall(UninstallRequest{}))

	finished, isFinished := env.waitFinished(EventUninstallFinished).(UninstallFinishedResponse)
	require.True(t, isFinished)

	assert.False(t, finished.IsSuccess)
	assert.Contains(t, finished.Reason, "不是 DeskLink 的安装目录")
	assert.NotNil(t, finished.Leftovers)
	assert.Empty(t, finished.Leftovers)
}

func TestUninstallFailsOnUnsupportedPlatform(t *testing.T) {
	emitter := &recordingEmitter{}
	service := NewInstallerService(Options{SystemError: winsys.ErrUnsupportedPlatform, Emitter: emitter, LogPath: testLogPath})

	require.NoError(t, service.Uninstall(UninstallRequest{}))

	require.Eventually(t, func() bool {
		return len(emitter.eventsNamed(EventUninstallFinished)) > 0
	}, testWaitTimeout, testPollInterval)

	finished, isFinished := emitter.eventsNamed(EventUninstallFinished)[0].(UninstallFinishedResponse)
	require.True(t, isFinished)

	assert.False(t, finished.IsSuccess)
	assert.Equal(t, "仅支持 Windows", finished.Reason)
}

func TestUpgradeSilentlyOverwritesExistingInstallInPlace(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")

	finished := env.service.UpgradeSilently()

	assert.True(t, finished.IsSuccess, finished.Reason)
	assert.Equal(t, testLogPath, finished.LogPath)

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)
	assert.Equal(t, "1.2.0", entry.DisplayVersion)
	assert.Equal(t, installLayout.InstallDir(), entry.InstallLocation, "必须沿用原安装目录")

	content, err := os.ReadFile(installLayout.DesktopExe())
	require.NoError(t, err)
	assert.Equal(t, "desktop", string(content), "桌面程序应已被新版本覆盖")
}

func TestUpgradeSilentlyKeepsDesktopShortcutState(t *testing.T) {
	withShortcut := newServiceEnvironment(t, false)
	withLayout := withShortcut.seedInstalled("1.0.0")
	require.NoError(t, os.MkdirAll(filepath.Dir(withLayout.DesktopShortcut()), 0o755))
	require.NoError(t, os.WriteFile(withLayout.DesktopShortcut(), []byte("link"), 0o644))

	require.True(t, withShortcut.service.UpgradeSilently().IsSuccess)
	_, hasShortcut := withShortcut.fake.Shortcut(withLayout.DesktopShortcut())
	assert.True(t, hasShortcut, "原有桌面快捷方式必须保留")

	withoutShortcut := newServiceEnvironment(t, false)
	withoutLayout := withoutShortcut.seedInstalled("1.0.0")

	require.True(t, withoutShortcut.service.UpgradeSilently().IsSuccess)
	_, hasShortcut = withoutShortcut.fake.Shortcut(withoutLayout.DesktopShortcut())
	assert.False(t, hasShortcut, "原本没有桌面快捷方式时不得新建")
}

func TestUpgradeSilentlyFailsWithoutExistingInstall(t *testing.T) {
	env := newServiceEnvironment(t, false)

	finished := env.service.UpgradeSilently()

	assert.False(t, finished.IsSuccess)
	assert.Equal(t, reasonNoExisting, finished.Reason)

	_, err := os.Stat(env.defaultLayout().DesktopExe())
	assert.True(t, os.IsNotExist(err), "没有已有安装时不得全新安装")
}

func TestUpgradeSilentlyRollsBackToOldVersionOnFailure(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")
	env.fake.SetError(winsysfake.MethodServiceCreate, "", errors.New("创建服务被拒绝"))

	finished := env.service.UpgradeSilently()

	assert.False(t, finished.IsSuccess)
	assert.Contains(t, finished.Reason, "服务创建失败")

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)
	assert.Equal(t, "1.0.0", entry.DisplayVersion, "失败后卸载项必须仍是旧版本")

	content, err := os.ReadFile(installLayout.DesktopExe())
	require.NoError(t, err)
	assert.Equal(t, "x", string(content), "失败后旧文件必须还原")
}

func TestUpgradeSilentlyRejectsConcurrentTask(t *testing.T) {
	env := newServiceEnvironment(t, false)
	env.seedInstalled("1.0.0")

	require.NoError(t, env.service.acquire())
	defer env.service.release()

	finished := env.service.UpgradeSilently()

	assert.False(t, finished.IsSuccess)
	assert.Contains(t, finished.Reason, ErrBusy.Error())
}

func TestLaunchDesktopStartsInstalledDesktopUnelevated(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")

	require.NoError(t, env.service.LaunchDesktop())

	assert.Equal(t, installLayout.DesktopExe(), env.launchedExe)
	assert.Empty(t, env.launchArgs)
}

func TestLaunchDesktopAfterInstallUsesChosenDirectory(t *testing.T) {
	env := newServiceEnvironment(t, false)
	chosenDir := filepath.Join(env.root, "Custom", "DeskLink")

	require.NoError(t, env.service.Install(InstallRequest{InstallDir: chosenDir}))
	env.waitFinished(EventInstallFinished)

	require.NoError(t, env.service.LaunchDesktop())

	assert.Equal(t, filepath.Join(chosenDir, "desklink.exe"), env.launchedExe)
}

func TestLaunchDesktopPropagatesLaunchError(t *testing.T) {
	env := newServiceEnvironment(t, false)
	env.seedInstalled("1.0.0")
	env.launchErr = errors.New("启动失败")

	assert.ErrorIs(t, env.service.LaunchDesktop(), env.launchErr)
}

func TestLaunchDesktopFailsWithoutLaunchAction(t *testing.T) {
	env := newServiceEnvironment(t, false)
	env.seedInstalled("1.0.0")

	bare := NewInstallerService(Options{System: env.fake.System()})

	assert.Error(t, bare.LaunchDesktop())
	assert.Empty(t, env.launchedExe)
}

func TestGetUninstallInfoTreatsProbeFailureAsNoSession(t *testing.T) {
	env := newServiceEnvironment(t, false)
	installLayout := env.seedInstalled("1.0.0")

	failing := NewInstallerService(Options{
		System:       env.fake.System(),
		SessionProbe: failingSessionProbe{},
	})

	info, err := failing.GetUninstallInfo()
	require.NoError(t, err)

	assert.False(t, info.HasActiveSession)
	assert.Equal(t, installLayout.InstallDir(), info.InstallDir)
}

func TestGetLicenseTextFailsWithoutPayload(t *testing.T) {
	service := NewInstallerService(Options{System: winsysfake.New().System(), PayloadError: payload.ErrBundleMissing})

	_, err := service.GetLicenseText(ProductLicenseComponent)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrPayloadUnavailable)
	assert.ErrorIs(t, err, payload.ErrBundleMissing)
}

func TestGetUninstallInfoFailsOnUnsupportedPlatform(t *testing.T) {
	service := NewInstallerService(Options{SystemError: winsys.ErrUnsupportedPlatform})

	_, err := service.GetUninstallInfo()

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrSystemUnavailable)
	assert.ErrorIs(t, err, winsys.ErrUnsupportedPlatform)
}

func TestGetInstallInfoFailsOnUnsupportedPlatform(t *testing.T) {
	service := NewInstallerService(Options{
		Payload:     &fakePayload{},
		SystemError: winsys.ErrUnsupportedPlatform,
	})

	_, err := service.GetInstallInfo()

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrSystemUnavailable)
	assert.ErrorIs(t, err, winsys.ErrUnsupportedPlatform)
}

func TestGetInstallInfoFailsWithoutInjectedSystem(t *testing.T) {
	service := NewInstallerService(Options{Payload: &fakePayload{}})

	_, err := service.GetInstallInfo()

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrSystemUnavailable)
}

func TestBrowseInstallDirAndQuitUseInjectedActions(t *testing.T) {
	env := newServiceEnvironment(t, false)

	chosen, err := env.service.BrowseInstallDir()
	require.NoError(t, err)
	assert.Equal(t, `E:\Chosen`, chosen)

	env.service.Quit()
	assert.Equal(t, 1, env.quitCount)

	bare := NewInstallerService(Options{})
	_, err = bare.BrowseInstallDir()
	assert.Error(t, err)
	assert.NotPanics(t, bare.Quit)
}

func TestIsInsideInstallDir(t *testing.T) {
	assert.True(t, IsInsideInstallDir(`C:\Program Files\DeskLink\uninstall.exe`, `C:\Program Files\DeskLink`))
	assert.True(t, IsInsideInstallDir(`c:/program files/desklink/uninstall.exe`, `C:\Program Files\DeskLink\`))
	assert.False(t, IsInsideInstallDir(`C:\Users\a\AppData\Local\Temp\DeskLink-Uninstall-1.exe`, `C:\Program Files\DeskLink`))
	assert.False(t, IsInsideInstallDir(`C:\Program Files\DeskLink2\uninstall.exe`, `C:\Program Files\DeskLink`))
}

func TestBuildTempCopyPathIncludesProcessID(t *testing.T) {
	assert.Equal(t, filepath.Join("tmp", "DeskLink-Uninstall-4321.exe"), BuildTempCopyPath("tmp", 4321))
}

func TestCopySelfToTempCopiesAndOverwrites(t *testing.T) {
	root := t.TempDir()
	selfExePath := filepath.Join(root, "uninstall.exe")
	tempDir := filepath.Join(root, "Temp")

	require.NoError(t, os.MkdirAll(tempDir, 0o755))
	require.NoError(t, os.WriteFile(selfExePath, []byte("binary-v1"), 0o755))
	require.NoError(t, os.WriteFile(BuildTempCopyPath(tempDir, 7), []byte("stale-old-content"), 0o755))

	copyPath, err := CopySelfToTemp(selfExePath, tempDir, 7)
	require.NoError(t, err)

	assert.Equal(t, BuildTempCopyPath(tempDir, 7), copyPath)

	content, err := os.ReadFile(copyPath)
	require.NoError(t, err)
	assert.Equal(t, "binary-v1", string(content))

	_, err = CopySelfToTemp(filepath.Join(root, "missing.exe"), tempDir, 7)
	assert.Error(t, err)
}

func TestResolveSelfInstallDirPrefersRegistryThenMarker(t *testing.T) {
	registryEnv := newServiceEnvironment(t, false)
	installLayout := registryEnv.seedInstalled("1.0.0")

	registryDir, isFound := ResolveSelfInstallDir(registryEnv.fake.System().Registry, installLayout.UninstallerExe())
	assert.True(t, isFound)
	assert.Equal(t, installLayout.InstallDir(), registryDir)

	markerRoot := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(markerRoot, layout.InstallMarkerFile), []byte("{}"), 0o644))

	emptyRegistry := winsysfake.New().System().Registry

	markerDir, isFound := ResolveSelfInstallDir(emptyRegistry, filepath.Join(markerRoot, "uninstall.exe"))
	assert.True(t, isFound)
	assert.Equal(t, markerRoot, markerDir)

	_, isFound = ResolveSelfInstallDir(emptyRegistry, filepath.Join(t.TempDir(), "setup.exe"))
	assert.False(t, isFound)
}
