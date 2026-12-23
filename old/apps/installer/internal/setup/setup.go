// Windows 安装引擎的入口、选项、结果与错误类型，负责按步骤执行安装并在失败时触发回滚
// 创建日期：2026-12-04
// 修改日期：2026-12-06

// Package setup 实现 DeskLink 的全新安装、覆盖安装与失败回滚。
package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/payload"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 安装引擎的时间与空间限制。
const (
	// diskMarginBytes 是可用空间在组件包与 uninstall.exe 大小之外必须多留的余量。
	diskMarginBytes int64 = 64 << 20
	// startServiceTimeout 是启动单个服务的等待时间上限。
	startServiceTimeout = 30 * time.Second
	// stopServiceTimeout 是停止单个服务的等待时间上限。
	stopServiceTimeout = 30 * time.Second
	// deleteServiceTimeout 是回滚时删除单个服务的等待时间上限。
	deleteServiceTimeout = 30 * time.Second
	// terminateProcessTimeout 是结束安装目录下全部进程的等待时间上限。
	terminateProcessTimeout = 30 * time.Second
	// bytesPerKilobyte 用于把字节数换算为卸载项的 KB 大小。
	bytesPerKilobyte int64 = 1024
	// bytesPerMegabyte 用于在提示里把字节数换算为 MiB。
	bytesPerMegabyte int64 = 1 << 20
)

// 失败原因，写入 InstallError.Reason 直接展示给用户。
const (
	ReasonDiskInsufficient    = "磁盘空间不足，请释放空间或更换安装位置后重试"
	ReasonFileInUse           = "文件被占用，请关闭正在使用 DeskLink 的程序后重试"
	ReasonServiceCreateFailed = "服务创建失败，请确认以管理员身份运行且没有冲突的同名服务"
	ReasonCanceled            = "安装已取消，已撤销本次改动"
	reasonOtherPrefix         = "安装过程中出现错误："
)

// ErrDiskInsufficient 表示安装目录所在磁盘的可用空间不足。
var ErrDiskInsufficient = errors.New("磁盘空间不足")

// ErrInstallDirMismatch 表示已有安装的位置与本次选择的安装目录不同。
var ErrInstallDirMismatch = errors.New("覆盖安装必须使用已有安装目录")

// ErrInstallDirNotEmpty 表示全新安装的目标目录已存在且不为空，卸载会整体删除安装目录，必须拒绝。
var ErrInstallDirNotEmpty = errors.New("安装目录已存在且不为空")

// ErrOptionsInvalid 表示安装选项缺少必需项。
var ErrOptionsInvalid = errors.New("安装选项不完整")

// Payload 是安装引擎需要的离线组件包能力，由 BundlePayload 适配 *payload.Bundle 满足。
type Payload interface {
	ProductVersion() string
	RequiredBytes() int64
	Extract(ctx context.Context, destDir string, onProgress func(written int64, total int64)) ([]string, error)
}

// Options 是一次安装的输入。
type Options struct {
	Layout                layout.Layout
	Payload               Payload
	CreateDesktopShortcut bool
	SelfExePath           string
	Logger                *slog.Logger
	LogPath               string
}

// Dependencies 汇总安装引擎使用的系统操作接口。
type Dependencies struct {
	Services  winsys.ServiceController
	Firewall  winsys.FirewallController
	Registry  winsys.RegistryController
	Shortcuts winsys.ShortcutController
	Processes winsys.ProcessController
	Info      winsys.SystemInfo
	Files     winsys.FileController
}

// Result 是安装成功后的结果。
type Result struct {
	IsUpgrade       bool
	PreviousVersion string
	InstallDir      string
}

// InstallError 是安装失败的错误，Reason 可直接展示给用户，Cause 保留底层错误。
type InstallError struct {
	StepID         string
	Reason         string
	Cause          error
	RollbackErrors []error
	LogPath        string
}

// Error 返回包含步骤、原因与底层错误的描述。
func (installError *InstallError) Error() string {
	return fmt.Sprintf("安装失败(%s): %s: %v", installError.StepID, installError.Reason, installError.Cause)
}

// Unwrap 返回底层错误，使 errors.Is 能识别 ErrDiskInsufficient 等哨兵错误。
func (installError *InstallError) Unwrap() error {
	return installError.Cause
}

// BundlePayload 把 *payload.Bundle 适配为 Payload，版本号取自组件包清单。
type BundlePayload struct {
	bundle *payload.Bundle
}

// NewBundlePayload 创建组件包适配器。
func NewBundlePayload(bundle *payload.Bundle) *BundlePayload {
	return &BundlePayload{bundle: bundle}
}

// ProductVersion 返回组件包清单里的产品版本号。
func (adapter *BundlePayload) ProductVersion() string {
	return adapter.bundle.Manifest().ProductVersion
}

// RequiredBytes 返回解压全部文件所需的字节数。
func (adapter *BundlePayload) RequiredBytes() int64 {
	return adapter.bundle.RequiredBytes()
}

// Extract 把组件包解压到 destDir。
func (adapter *BundlePayload) Extract(ctx context.Context, destDir string, onProgress func(written int64, total int64)) ([]string, error) {
	return adapter.bundle.Extract(ctx, destDir, onProgress)
}

// RequiredInstallBytes 返回一次安装写入磁盘的总字节数，即组件包解压大小加安装器自身(uninstall.exe 副本)大小。
// 界面展示、目录校验与引擎检查都以它为准，selfExePath 为空或无法读取时返回错误。
func RequiredInstallBytes(payload Payload, selfExePath string) (int64, error) {
	if selfExePath == "" {
		return 0, errors.New("未指定安装器自身路径，无法计算所需磁盘空间")
	}

	selfInfo, err := os.Stat(selfExePath)
	if err != nil {
		return 0, fmt.Errorf("读取安装器自身 %s 的大小失败: %w", selfExePath, err)
	}

	payloadBytes := payload.RequiredBytes()
	if payloadBytes < 0 {
		payloadBytes = 0
	}

	return payloadBytes + selfInfo.Size(), nil
}

// ValidateFreshInstallDir 校验全新安装的目标目录：不存在或是空目录返回 nil，其余情况返回 ErrInstallDirNotEmpty。
// 卸载会整体删除安装目录，安装前已有的用户文件会随之丢失，所以不做任何例外。
func ValidateFreshInstallDir(installDir string) error {
	info, err := os.Stat(installDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("读取安装目录 %s 失败: %w", installDir, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%w: %s 是文件", ErrInstallDirNotEmpty, installDir)
	}

	entries, err := os.ReadDir(installDir)
	if err != nil {
		return fmt.Errorf("读取安装目录 %s 的内容失败: %w", installDir, err)
	}

	if len(entries) > 0 {
		return fmt.Errorf("%w: %s", ErrInstallDirNotEmpty, installDir)
	}

	return nil
}

// installStep 是安装流程中的一个步骤：isApplicable 为 false 时上报跳过，undo 为空表示没有可撤销的改动。
type installStep struct {
	id           string
	isApplicable bool
	run          func(ctx context.Context) error
	undo         func(ctx context.Context) []error
}

// Run 按步骤执行全新安装或覆盖安装，任一步失败时逆序回滚并返回 *InstallError。
// 已有安装的目录与本次选择不同时返回 ErrInstallDirMismatch，全新安装目录非空时返回 ErrInstallDirNotEmpty，均在执行任何步骤前返回。
func Run(ctx context.Context, opts Options, deps Dependencies, report progress.Reporter) (Result, error) {
	if err := validateOptions(opts, deps); err != nil {
		return Result{}, err
	}

	if report == nil {
		report = progress.Noop()
	}

	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	existing, isFound, err := DetectExisting(deps.Registry)
	if err != nil {
		return Result{}, fmt.Errorf("检测已有安装失败: %w", err)
	}

	if isFound && !isSameDir(existing.InstallDir, opts.Layout.InstallDir()) {
		return Result{}, fmt.Errorf("%w: 已安装在 %s，本次选择 %s", ErrInstallDirMismatch, existing.InstallDir, opts.Layout.InstallDir())
	}

	if !isFound {
		if err := ValidateFreshInstallDir(opts.Layout.InstallDir()); err != nil {
			return Result{}, err
		}
	}

	run := &installation{
		options:   opts,
		deps:      deps,
		report:    report,
		logger:    logger,
		layout:    opts.Layout,
		existing:  existing,
		isUpgrade: isFound,
		backupDir: opts.Layout.InstallDir() + backupDirSuffix,
	}

	return run.execute(ctx)
}

// validateOptions 校验安装选项与系统接口都已提供。
func validateOptions(opts Options, deps Dependencies) error {
	if opts.Payload == nil {
		return fmt.Errorf("%w: 缺少组件包", ErrOptionsInvalid)
	}

	if opts.Layout.InstallDir() == "" {
		return fmt.Errorf("%w: 缺少安装布局", ErrOptionsInvalid)
	}

	isDepsComplete := deps.Services != nil && deps.Firewall != nil && deps.Registry != nil && deps.Shortcuts != nil &&
		deps.Processes != nil && deps.Info != nil && deps.Files != nil
	if !isDepsComplete {
		return fmt.Errorf("%w: 系统操作接口未全部提供", ErrOptionsInvalid)
	}

	return nil
}

// execute 依次执行全部步骤，失败时回滚已开始的步骤，成功时删除旧版本备份。
func (run *installation) execute(ctx context.Context) (Result, error) {
	steps := run.buildSteps()
	started := []installStep{}

	for index, step := range steps {
		run.currentIndex = index

		if !step.isApplicable {
			run.emit(step.id, progress.StateSkipped, percentAfter(index, len(steps)), "无需执行")

			continue
		}

		started = append(started, step)
		run.emit(step.id, progress.StateRunning, percentBefore(index, len(steps)), "")
		run.logger.Info("开始执行安装步骤", "step", step.id)

		stepErr := ctx.Err()
		if stepErr == nil {
			stepErr = step.run(ctx)
		}

		if stepErr != nil {
			return Result{}, run.fail(ctx, index, len(steps), step.id, started, stepErr)
		}

		run.emit(step.id, progress.StateDone, percentAfter(index, len(steps)), "")
	}

	run.removeBackup()
	run.logger.Info("安装完成", "installDir", run.layout.InstallDir(), "isUpgrade", run.isUpgrade)

	return Result{
		IsUpgrade:       run.isUpgrade,
		PreviousVersion: run.existing.Version,
		InstallDir:      run.layout.InstallDir(),
	}, nil
}

// fail 上报失败步骤，逆序回滚已开始的步骤，返回带回滚结果的 InstallError。
func (run *installation) fail(ctx context.Context, index int, total int, stepID string, started []installStep, cause error) error {
	reason := classifyReason(stepID, cause)

	run.logger.Error("安装步骤失败", "step", stepID, "reason", reason, "error", cause)
	run.emit(stepID, progress.StateFailed, percentBefore(index, total), reason)

	rollbackCtx := context.WithoutCancel(ctx)
	rollbackErrors := run.rollback(rollbackCtx, started, total)

	return &InstallError{
		StepID:         stepID,
		Reason:         reason,
		Cause:          cause,
		RollbackErrors: rollbackErrors,
		LogPath:        run.options.LogPath,
	}
}

// classifyReason 把失败原因归为磁盘空间不足、文件被占用、服务创建失败、取消与其他。
func classifyReason(stepID string, cause error) string {
	if errors.Is(cause, ErrDiskInsufficient) {
		return ReasonDiskInsufficient
	}

	if winsys.IsFileInUse(cause) {
		return ReasonFileInUse
	}

	if errors.Is(cause, context.Canceled) {
		return ReasonCanceled
	}

	if stepID == progress.StepRegisterServices {
		return ReasonServiceCreateFailed
	}

	return reasonOtherPrefix + progress.TitleOf(stepID) + "失败"
}

// percentBefore 返回第 index 个步骤开始时的总进度百分比。
func percentBefore(index int, total int) int {
	return index * 100 / total
}

// percentAfter 返回第 index 个步骤结束时的总进度百分比。
func percentAfter(index int, total int) int {
	return (index + 1) * 100 / total
}
