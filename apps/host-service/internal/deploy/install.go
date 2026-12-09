// 部署 macOS 系统服务与 Sunshine 用户会话程序
// 创建日期：2026-12-06
// 修改日期：2026-12-09

package deploy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/appwatch"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/cleanup"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

const (
	// volumesPrefix 是挂载卷路径前缀，从 DMG 直接运行时应用包位于此处。
	volumesPrefix = "/Volumes/"

	// translocationSegment 是系统随机转移路径的特征片段，隔离属性未清除的应用会被放到这里。
	translocationSegment = "/AppTranslocation/"

	// appBundleSuffix 是应用包目录名后缀。
	appBundleSuffix = ".app"

	// helperFileMode 是服务程序的权限。
	helperFileMode = 0o755

	// plistFileMode 是 LaunchDaemon plist 的权限，launchd 要求 root 所有且他人不可写。
	plistFileMode = 0o644

	// directoryMode 是新建目录的权限。
	directoryMode = 0o755
)

// ErrBundleNotInstalled 表示应用包不在稳定位置，从 DMG 或随机转移路径运行时拒绝部署。
var ErrBundleNotInstalled = errors.New("请先把 DeskLink 拖进'应用程序'再打开")

// ErrBundleInvalid 表示应用包路径或标识不符合要求。
var ErrBundleInvalid = errors.New("应用包无效")

// ErrSunshinePayloadMissing 表示应用包内缺少 Sunshine.app。
var ErrSunshinePayloadMissing = errors.New("应用包缺少 Sunshine 程序")

// ErrSunshineExecutableMissing 表示 Sunshine.app 内找不到可执行文件。
var ErrSunshineExecutableMissing = macdeploy.ErrSunshineExecutableMissing

// InstallOptions 是部署流程的依赖与参数。
type InstallOptions struct {
	Layout macdeploy.Layout
	Runner macdeploy.CommandRunner
	// Logger 为 nil 时丢弃日志。
	Logger *slog.Logger
	// AppBundlePath 是 DeskLink.app 的绝对路径。
	AppBundlePath string
	// HelperSource 是待复制的服务程序，为空时取当前可执行文件。
	HelperSource string
	// IsSunshineOptional 为 true 时应用包缺少 Sunshine.app 则跳过 Sunshine 部署。
	IsSunshineOptional bool
	// Now 为 nil 时使用系统时间。
	Now func() time.Time
	// ChangeOwner 把文件改为 root:wheel，为 nil 时调用 os.Chown，测试传入假实现。
	ChangeOwner            func(path string) error
	ConsoleUser            func() (macdeploy.ConsoleUser, error)
	PrepareSunshineStorage func(macdeploy.Layout, macdeploy.ConsoleUser) error
	StopLegacySunshine     func(context.Context, macdeploy.Layout) error
	ReadRuntimeBootSession func() (string, error)
}

// installer 保存一次部署补全后的依赖，非并发安全。
type installer struct {
	options            InstallOptions
	runner             macdeploy.CommandRunner
	logger             *slog.Logger
	now                func() time.Time
	changeOwner        func(path string) error
	sunshineUser       *macdeploy.ConsoleUser
	sunshineSignature  string
	sunshineExecutable string
}

// Install 校验应用包后部署服务程序、Sunshine、plist 与安装记录并加载服务，覆盖安装走同一流程。
// 任一步失败立即返回错误，已复制的新文件保留，下次部署覆盖。
func Install(ctx context.Context, options InstallOptions) error {
	current, err := newInstaller(options)
	if err != nil {
		return err
	}

	err = current.validateAppBundle()
	if err != nil {
		return err
	}

	sunshineSource := filepath.Join(options.AppBundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))

	hasSunshine, err := current.checkSunshinePayload(sunshineSource)
	if err != nil {
		return err
	}

	previousRecord, err := macdeploy.ReadSunshineInstallRecord(current.options.Layout)
	if err != nil {
		return fmt.Errorf("部署失败: 读取现有安装记录失败: %w", err)
	}

	current.sunshineUser = previousRecord.SunshineUser
	current.sunshineExecutable = previousRecord.SunshineExecutable

	if hasSunshine {
		err = current.validateSunshineInstall(ctx, sunshineSource)
		if err != nil {
			return err
		}
	}

	err = current.cleanResidue(ctx)
	if err != nil {
		return err
	}

	err = current.bootoutServices(ctx)
	if err != nil {
		return err
	}

	err = current.createDirectories()
	if err != nil {
		return err
	}

	if hasSunshine {
		if err := current.options.PrepareSunshineStorage(current.options.Layout, *current.sunshineUser); err != nil {
			return fmt.Errorf("部署失败: 准备 Sunshine 用户数据失败: %w", err)
		}

		err = current.installSunshine(ctx, sunshineSource)
		if err != nil {
			return err
		}
	}

	err = current.installHelper()
	if err != nil {
		return err
	}

	err = current.writePlists(hasSunshine)
	if err != nil {
		return err
	}

	err = current.recordInstall(hasSunshine)
	if err != nil {
		return err
	}

	if err := current.initializeRuntimeIntent(); err != nil {
		return err
	}

	return current.bootstrapCore(ctx)
}

// newInstaller 校验必填项并补全默认依赖。
func newInstaller(options InstallOptions) (*installer, error) {
	if options.Layout.Root() == "" {
		return nil, errors.New("部署失败: 缺少部署布局")
	}

	runner := options.Runner
	if runner == nil {
		runner = macdeploy.ExecRunner{}
	}

	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	now := options.Now
	if now == nil {
		now = time.Now
	}

	changeOwner := options.ChangeOwner
	if changeOwner == nil {
		changeOwner = changeOwnerToRoot
	}

	if options.HelperSource == "" {
		executablePath, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("部署失败: 获取当前服务程序路径失败: %w", err)
		}

		options.HelperSource = executablePath
	}

	if options.ConsoleUser == nil {
		options.ConsoleUser = macdeploy.GetConsoleUser
	}

	if options.PrepareSunshineStorage == nil {
		options.PrepareSunshineStorage = macdeploy.PrepareSunshineStorage
	}

	if options.StopLegacySunshine == nil {
		options.StopLegacySunshine = macdeploy.StopLegacySunshineProcesses
	}

	if options.ReadRuntimeBootSession == nil && options.Layout.Root() == "/" {
		options.ReadRuntimeBootSession = macdeploy.ReadRuntimeBootSession
	}

	return &installer{
		options:     options,
		runner:      runner,
		logger:      logger,
		now:         now,
		changeOwner: changeOwner,
	}, nil
}

// validateAppBundle 校验应用包路径为稳定的绝对 .app 路径且 CFBundleIdentifier 为 com.desklink.app。
func (current *installer) validateAppBundle() error {
	appBundlePath := current.options.AppBundlePath

	if !filepath.IsAbs(appBundlePath) {
		return fmt.Errorf("部署失败: 应用包路径不是绝对路径 %q: %w", appBundlePath, ErrBundleInvalid)
	}

	if !strings.HasSuffix(appBundlePath, appBundleSuffix) {
		return fmt.Errorf("部署失败: 应用包路径不以 .app 结尾 %q: %w", appBundlePath, ErrBundleInvalid)
	}

	if strings.HasPrefix(appBundlePath, volumesPrefix) || strings.Contains(appBundlePath, translocationSegment) {
		return fmt.Errorf("部署失败: 应用包位于 %q: %w", appBundlePath, ErrBundleNotInstalled)
	}

	identifier, err := appwatch.ReadBundleIdentifier(appBundlePath)
	if err != nil {
		return fmt.Errorf("部署失败: 读取应用包标识失败: %w", err)
	}

	if identifier != macdeploy.AppBundleID {
		return fmt.Errorf("部署失败: 应用包标识为 %q，应为 %q: %w", identifier, macdeploy.AppBundleID, ErrBundleInvalid)
	}

	return nil
}

// checkSunshinePayload 检查应用包内的 Sunshine.app；缺失且允许跳过时返回 false 并记警告。
func (current *installer) checkSunshinePayload(sunshineSource string) (bool, error) {
	info, err := os.Stat(sunshineSource)
	if err == nil && info.IsDir() {
		return true, nil
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("部署失败: 检查 Sunshine.app 失败: %w", err)
	}

	if !current.options.IsSunshineOptional {
		return false, fmt.Errorf("部署失败: %s 不存在: %w", sunshineSource, ErrSunshinePayloadMissing)
	}

	current.logger.Warn("应用包缺少 Sunshine.app，已跳过 Sunshine 部署", "path", sunshineSource)

	return false, nil
}

// validateSunshineInstall 校验签名与可执行文件并确认运行用户。
func (current *installer) validateSunshineInstall(ctx context.Context, source string) error {
	if err := current.verifySunshineSignature(ctx, source); err != nil {
		return err
	}

	if err := current.resolveSunshineExecutable(ctx, source); err != nil {
		return err
	}

	if current.sunshineUser != nil {
		if !current.sunshineUser.IsValid() {
			return fmt.Errorf("部署失败: 原 Sunshine 用户记录无效: %w", macdeploy.ErrNoConsoleUser)
		}

		return nil
	}

	user, err := current.options.ConsoleUser()
	if err != nil || !user.IsValid() {
		return fmt.Errorf("部署失败: 请先登录用于屏幕共享的 macOS 用户: %w", macdeploy.ErrNoConsoleUser)
	}

	domain := "gui/" + strconv.FormatUint(uint64(user.UID), 10)
	if _, err := current.runner.Run(ctx, "/bin/launchctl", "print", domain); err != nil {
		return fmt.Errorf("部署失败: 无法确认 Aqua 登录会话: %w", err)
	}

	current.sunshineUser = &user

	return nil
}

func (current *installer) verifySunshineSignature(ctx context.Context, appPath string) error {
	if _, err := current.runner.Run(ctx, "/usr/bin/codesign", "--verify", "--strict", "--deep",
		"-R", `=identifier "dev.lizardbyte.app.Sunshine"`, appPath); err != nil {
		return fmt.Errorf("部署失败: Sunshine.app 签名校验失败: %w", err)
	}

	return nil
}

// resolveSunshineExecutable 确认 Sunshine.app 内存在可执行文件，约定名称不存在时按 CFBundleExecutable 解析实际名称并更新布局。
func (current *installer) resolveSunshineExecutable(ctx context.Context, sunshineSource string) error {
	executableName, err := macdeploy.ResolveSunshineExecutable(ctx, current.runner, sunshineSource)
	if err != nil {
		return fmt.Errorf("部署失败: %w", err)
	}

	current.sunshineExecutable = executableName

	if executableName == macdeploy.SunshineExecutableName {
		return nil
	}

	current.logger.Warn("Sunshine.app 的可执行文件名与约定不同，改用 Info.plist 记录的名称", "expected", macdeploy.SunshineExecutableName, "actual", executableName)
	current.options.Layout = current.options.Layout.WithSunshineExecutable(executableName)

	return nil
}

// cleanResidue 在服务程序或 plist 缺失而数据或日志目录仍在时清理旧残留，清理失败只记警告。
func (current *installer) cleanResidue(ctx context.Context) error {
	layout := current.options.Layout

	if _, err := macdeploy.ReadTrustedInstallRecord(layout); !errors.Is(err, macdeploy.ErrRecordMissing) {
		return nil
	}

	for _, name := range []string{"sunshine_state.json", "desklink-instance.json", "credentials", "runtime"} {
		if _, err := os.Lstat(filepath.Join(layout.SunshineConfigDir(), name)); !errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}

	isHelperMissing, err := checkPathMissing(layout.HelperBinary())
	if err != nil {
		return fmt.Errorf("部署失败: 检查服务程序失败: %w", err)
	}

	isPlistMissing, err := checkPathMissing(layout.CorePlist())
	if err != nil {
		return fmt.Errorf("部署失败: 检查服务 plist 失败: %w", err)
	}

	if !isHelperMissing && !isPlistMissing {
		return nil
	}

	isDataDirPresent, err := checkPathPresent(layout.DataDir())
	if err != nil {
		return fmt.Errorf("部署失败: 检查数据目录失败: %w", err)
	}

	isLogDirPresent, err := checkPathPresent(layout.LogDir())
	if err != nil {
		return fmt.Errorf("部署失败: 检查日志目录失败: %w", err)
	}

	if !isDataDirPresent && !isLogDirPresent {
		return nil
	}

	current.logger.Info("检测到旧残留，先执行清理")

	report := cleanup.Run(ctx, cleanup.Options{
		Layout:        layout,
		Runner:        current.runner,
		Logger:        current.logger,
		IsResidueMode: true,
	})

	if report.SunshineError != nil {
		return fmt.Errorf("部署失败: 无法清理旧 Sunshine 服务: %w", report.SunshineError)
	}

	for _, failure := range report.FailedSteps {
		current.logger.Warn("清理旧残留的步骤失败", "step", failure.Step, "error", failure.Err)
	}

	return nil
}

// bootoutServices 停止旧 core 与 Sunshine 并核实遗留的自有进程退出。
func (current *installer) bootoutServices(ctx context.Context) error {
	layout := current.options.Layout
	previous, err := macdeploy.ReadSunshineInstallRecord(layout)
	if err != nil {
		return fmt.Errorf("部署失败: 读取旧 Sunshine 安装记录失败: %w", err)
	}

	oldLayout, hasPrevious, err := macdeploy.ResolveSunshineStopLayout(ctx, current.runner, layout, previous)
	if err != nil {
		return fmt.Errorf("部署失败: 无法核验旧 Sunshine 进程的程序路径: %w", err)
	}

	if _, err := current.runner.Run(ctx, "launchctl", "bootout", "system/"+macdeploy.CoreLabel); err != nil && !macdeploy.IsServiceNotLoaded(err) {
		return fmt.Errorf("部署失败: 卸载旧服务 %s 失败: %w", macdeploy.CoreLabel, err)
	}

	if err := macdeploy.StopLegacySunshineJob(ctx, current.runner); err != nil {
		return fmt.Errorf("部署失败: %w", err)
	}

	if !hasPrevious {
		return nil
	}

	if previous.SunshineUser != nil {
		control := macdeploy.NewSunshineSessionControl(oldLayout, *previous.SunshineUser, current.runner)
		if err := control.Stop(ctx); err != nil {
			return fmt.Errorf("部署失败: 停止旧 Sunshine 用户进程失败: %w", err)
		}
	}

	return current.options.StopLegacySunshine(ctx, oldLayout)
}

// installHelper 把服务程序复制到固定安装路径。
func (current *installer) installHelper() error {
	helperPath := current.options.Layout.HelperBinary()

	err := current.copyFileAtomic(current.options.HelperSource, helperPath, helperFileMode)
	if err != nil {
		return fmt.Errorf("部署失败: 复制服务程序失败: %w", err)
	}

	return nil
}

// installSunshine 严格验签暂存应用，再替换旧的 Sunshine 程序目录。
func (current *installer) installSunshine(ctx context.Context, sunshineSource string) error {
	layout := current.options.Layout

	err := macdeploy.ValidateOwnedPath(layout.SunshineBinDir())
	if err != nil {
		return fmt.Errorf("部署失败: Sunshine 程序目录不合法: %w", err)
	}

	stage, err := os.MkdirTemp(layout.DataDir(), ".sunshine-app.")
	if err != nil {
		return fmt.Errorf("部署失败: 创建 Sunshine 暂存目录失败: %w", err)
	}

	shouldRemoveStage := true
	defer func() {
		if shouldRemoveStage {
			_ = os.RemoveAll(stage)
		}
	}()

	stagedBinDir := filepath.Join(stage, "bin")
	stagedApp := filepath.Join(stagedBinDir, "Sunshine.app")
	err = copyDirectory(sunshineSource, stagedApp)
	if err != nil {
		return fmt.Errorf("部署失败: 复制 Sunshine.app 失败: %w", err)
	}

	if err := current.verifySunshineSignature(ctx, stagedApp); err != nil {
		return err
	}

	stagedExecutable := filepath.Join(stagedApp, "Contents", "MacOS", filepath.Base(layout.SunshineBinary()))
	current.sunshineSignature, err = macdeploy.GetSunshineSignatureIdentity(stagedExecutable)
	if err != nil {
		return fmt.Errorf("部署失败: 读取 Sunshine 签名身份失败: %w", err)
	}

	oldBinDir := filepath.Join(stage, "previous")
	if err := os.Rename(layout.SunshineBinDir(), oldBinDir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("部署失败: 暂存旧 Sunshine 程序失败: %w", err)
	}

	if err := os.Rename(stagedBinDir, layout.SunshineBinDir()); err != nil {
		restoreErr := os.Rename(oldBinDir, layout.SunshineBinDir())
		if restoreErr != nil && !errors.Is(restoreErr, os.ErrNotExist) {
			shouldRemoveStage = false

			return fmt.Errorf("部署失败: 恢复旧 Sunshine 程序失败，原程序保留在 %s: %w", oldBinDir, errors.Join(err, restoreErr))
		}

		return fmt.Errorf("部署失败: 安装 Sunshine 程序失败: %w", err)
	}

	return nil
}

// createDirectories 创建日志目录与 Sunshine 配置目录。
func (current *installer) createDirectories() error {
	layout := current.options.Layout
	directories := []string{layout.LogDir(), layout.SunshineConfigDir()}

	for _, directory := range directories {
		err := os.MkdirAll(directory, directoryMode)
		if err != nil {
			return fmt.Errorf("部署失败: 创建目录 %s 失败: %w", directory, err)
		}
	}

	return nil
}

// writePlists 写入 desk-link 与 Sunshine 的 plist，没有 Sunshine 时只写 desk-link。
func (current *installer) writePlists(hasSunshine bool) error {
	layout := current.options.Layout

	corePlist, err := macdeploy.BuildCorePlistForApp(layout, current.options.AppBundlePath)
	if err != nil {
		return fmt.Errorf("部署失败: %w", err)
	}

	err = current.writeFileAtomic(layout.CorePlist(), corePlist, plistFileMode)
	if err != nil {
		return fmt.Errorf("部署失败: 写入服务 plist 失败: %w", err)
	}

	if !hasSunshine {
		return nil
	}

	sunshinePlist, err := macdeploy.BuildSunshinePlist(layout)
	if err != nil {
		return fmt.Errorf("部署失败: %w", err)
	}

	err = current.writeFileAtomic(layout.SunshineAgentPlist(), sunshinePlist, plistFileMode)
	if err != nil {
		return fmt.Errorf("部署失败: 写入 Sunshine plist 失败: %w", err)
	}

	return nil
}

func (current *installer) initializeRuntimeIntent() error {
	if current.options.ReadRuntimeBootSession == nil {
		return nil
	}

	repository := localapi.RuntimeRepository{
		Directory:          current.options.Layout.DataDir(),
		RequireSystemOwner: current.options.Layout.Root() == "/",
	}
	_, err := repository.ReadIntent()
	if err == nil {
		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		current.logger.Warn("保留无法核验的后台运行意图，等待明确打开", "error", err)

		return nil
	}

	bootSession, err := current.options.ReadRuntimeBootSession()
	if err != nil || bootSession == "" {
		return errors.Join(errors.New("部署失败: 无法核验系统启动代次"), err)
	}

	return repository.SaveIntent(localapi.RuntimeIntent{
		BootSession:  bootSession,
		DesiredState: localapi.RuntimeActiveIntent,
	})
}

// recordInstall 写入安装记录并删除遗留的暂停标记，没有 Sunshine 时标记为已跳过。
func (current *installer) recordInstall(hasSunshine bool) error {
	layout := current.options.Layout

	err := macdeploy.WriteInstallRecord(layout, macdeploy.InstallRecord{
		AppBundlePath:      current.options.AppBundlePath,
		Version:            version.Get(),
		InstalledAt:        current.now(),
		IsSunshineSkipped:  !hasSunshine,
		SunshineUser:       current.sunshineUser,
		SunshineSignature:  current.sunshineSignature,
		SunshineExecutable: current.sunshineExecutable,
	})
	if err != nil {
		return fmt.Errorf("部署失败: 写入安装记录失败: %w", err)
	}

	err = macdeploy.RemovePauseMarker(layout)
	if err != nil {
		return fmt.Errorf("部署失败: %w", err)
	}

	return nil
}

// bootstrapCore 加载系统服务，Sunshine 由 core 按用户会话启动。
func (current *installer) bootstrapCore(ctx context.Context) error {
	layout := current.options.Layout

	if err := os.Remove(layout.SunshinePlist()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("部署失败: 删除旧 Sunshine 系统服务文件失败: %w", err)
	}

	if _, err := current.runner.Run(ctx, "launchctl", "bootstrap", "system", layout.CorePlist()); err != nil {
		return fmt.Errorf("部署失败: 加载系统服务失败: %w", err)
	}

	return nil
}

// copyFileAtomic 复制文件到目标路径，先写同目录临时文件，设置权限与所有者后再重命名。
func (current *installer) copyFileAtomic(sourcePath string, targetPath string, mode os.FileMode) error {
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", sourcePath, err)
	}

	return current.writeFileAtomic(targetPath, content, mode)
}

// writeFileAtomic 写入文件，先写同目录临时文件，设置权限与所有者后再重命名。
func (current *installer) writeFileAtomic(targetPath string, content []byte, mode os.FileMode) error {
	directory := filepath.Dir(targetPath)

	err := os.MkdirAll(directory, directoryMode)
	if err != nil {
		return fmt.Errorf("创建目录 %s 失败: %w", directory, err)
	}

	tempFile, err := os.CreateTemp(directory, filepath.Base(targetPath)+".*.part")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	_, err = tempFile.Write(content)
	if err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)

		return fmt.Errorf("写入临时文件失败: %w", err)
	}

	err = tempFile.Close()
	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("关闭临时文件失败: %w", err)
	}

	err = os.Chmod(tempPath, mode)
	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("设置权限失败: %w", err)
	}

	err = current.changeOwner(tempPath)
	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("设置所有者失败: %w", err)
	}

	err = os.Rename(tempPath, targetPath)
	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("重命名临时文件失败: %w", err)
	}

	return nil
}

// changeOwnerToRoot 把路径改为 root:wheel 所有，root 与 wheel 的 uid 与 gid 都是 0。
func changeOwnerToRoot(path string) error {
	return os.Chown(path, 0, 0)
}

// copyDirectory 递归复制目录，保留文件权限与符号链接。
func copyDirectory(sourceDir string, targetDir string) error {
	return filepath.WalkDir(sourceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		relativePath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}

		targetPath := filepath.Join(targetDir, relativePath)

		info, err := entry.Info()
		if err != nil {
			return err
		}

		switch {
		case entry.IsDir():
			return os.MkdirAll(targetPath, directoryMode)
		case info.Mode()&fs.ModeSymlink != 0:
			return copySymlink(path, targetPath)
		case info.Mode().IsRegular():
			return copyRegularFile(path, targetPath, info.Mode().Perm()&^0o022)
		default:
			return fmt.Errorf("不支持的文件类型 %s", path)
		}
	})
}

// copySymlink 在目标位置重建符号链接。
func copySymlink(sourcePath string, targetPath string) error {
	linkTarget, err := os.Readlink(sourcePath)
	if err != nil {
		return err
	}

	return os.Symlink(linkTarget, targetPath)
}

// copyRegularFile 复制普通文件并设置权限。
func copyRegularFile(sourcePath string, targetPath string, mode os.FileMode) error {
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		return err
	}

	err = os.WriteFile(targetPath, content, mode)
	if err != nil {
		return err
	}

	return os.Chmod(targetPath, mode)
}

// checkPathMissing 判断路径是否不存在。
func checkPathMissing(path string) (bool, error) {
	isPresent, err := checkPathPresent(path)

	return !isPresent, err
}

// checkPathPresent 判断路径是否存在，其他错误原样返回。
func checkPathPresent(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return false, err
}
