// 启停 Aqua 会话中的 Sunshine 并检查自有进程身份
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	launchctlPath       = "/bin/launchctl"
	processPollInterval = 100 * time.Millisecond
	processGracePeriod  = 5 * time.Second
	processStopTimeout  = 9 * time.Second
)

var (
	ErrSunshineProcessMissing   = errors.New("没有经过核验的 Sunshine 采集进程")
	ErrSunshineProcessAmbiguous = errors.New("检测到多个活动的 Sunshine 进程")
)

// ProcessIdentity 标记一次启动产生的进程，PID 复用时仍可区分新旧进程。
type ProcessIdentity struct {
	PID         int
	ParentPID   int
	StartedSec  uint64
	StartedUsec uint64
}

func (process ProcessIdentity) IsSameInstance(other ProcessIdentity) bool {
	return process.PID == other.PID && process.StartedSec == other.StartedSec && process.StartedUsec == other.StartedUsec
}

type sunshineProcessTarget struct {
	uid        uint32
	binaryPath string
	configPath string
}

type sunshineProcessSource struct {
	list   func(sunshineProcessTarget) ([]ProcessIdentity, error)
	signal func(sunshineProcessTarget, ProcessIdentity, syscall.Signal) error
}

// InstalledSunshineStopOptions 配置已安装 Sunshine 的命令执行与旧进程核验。
type InstalledSunshineStopOptions struct {
	Runner CommandRunner
	// StopLegacyProcesses 为空时使用原生进程检查。
	StopLegacyProcesses func(context.Context, Layout) error
}

// SunshineSessionControl 仅控制已安装的 Sunshine 和已登记的 Aqua 会话。
type SunshineSessionControl struct {
	owner     ConsoleUser
	job       string
	domain    string
	plist     string
	target    sunshineProcessTarget
	runner    CommandRunner
	console   func() (ConsoleUser, error)
	processes sunshineProcessSource
}

func NewSunshineSessionControl(layout Layout, owner ConsoleUser, runner CommandRunner) *SunshineSessionControl {
	if runner == nil {
		runner = ExecRunner{}
	}

	domain := "gui/" + strconv.FormatUint(uint64(owner.UID), 10)

	return &SunshineSessionControl{
		owner:  owner,
		job:    domain + "/" + SunshineLabel,
		domain: domain,
		plist:  layout.SunshineAgentPlist(),
		target: sunshineProcessTarget{
			uid:        owner.UID,
			binaryPath: layout.SunshineBinary(),
			configPath: layout.SunshineConfigFile(),
		},
		runner:  runner,
		console: GetConsoleUser,
		processes: sunshineProcessSource{
			list:   listSunshineProcesses,
			signal: signalSunshineProcess,
		},
	}
}

func (control *SunshineSessionControl) Name() string {
	return control.job
}

// CheckConsole 检查已登记用户是否仍在当前 Aqua 主控台会话。
func (control *SunshineSessionControl) CheckConsole(ctx context.Context) error {
	if !control.owner.IsValid() {
		return ErrNoConsoleUser
	}

	current, err := control.console()
	if err != nil || current != control.owner {
		return ErrNoConsoleUser
	}

	if _, err := control.runner.Run(ctx, launchctlPath, "print", control.domain); err != nil {
		if isSunshineJobNotLoaded(err) {
			return fmt.Errorf("检查 Aqua 会话失败: %w: %w", ErrNoConsoleUser, err)
		}

		return fmt.Errorf("检查 Aqua 会话失败: %w", err)
	}

	return nil
}

// Start 校验主控台会话并启动 root 写入的固定 LaunchAgent。
func (control *SunshineSessionControl) Start(ctx context.Context) error {
	if err := control.CheckConsole(ctx); err != nil {
		return err
	}

	isLoaded, err := control.checkJob(ctx)
	if err != nil {
		return err
	}

	if !isLoaded {
		if _, err := control.runner.Run(ctx, launchctlPath, "bootstrap", control.domain, control.plist); err != nil {
			return fmt.Errorf("加载 Sunshine 用户服务失败: %w", err)
		}
	}

	if err := control.CheckConsole(ctx); err != nil {
		return errors.Join(err, control.Stop(context.WithoutCancel(ctx)))
	}

	if _, err := control.runner.Run(ctx, launchctlPath, "kickstart", control.job); err != nil {
		return errors.Join(fmt.Errorf("启动 Sunshine 用户服务失败: %w", err), control.Stop(context.WithoutCancel(ctx)))
	}

	return nil
}

// GetActiveProcess 获取当前采集进程，fork 重启时以已核验的末端进程为准。
func (control *SunshineSessionControl) GetActiveProcess(ctx context.Context) (ProcessIdentity, error) {
	if err := control.CheckConsole(ctx); err != nil {
		return ProcessIdentity{}, err
	}

	processes, err := control.processes.list(control.target)
	if err != nil {
		return ProcessIdentity{}, err
	}

	var active ProcessIdentity

	for _, process := range processes {
		hasChild := false

		for _, candidate := range processes {
			if candidate.ParentPID == process.PID {
				hasChild = true
				break
			}
		}

		if hasChild {
			continue
		}

		if active.PID != 0 {
			return ProcessIdentity{}, ErrSunshineProcessAmbiguous
		}

		active = process
	}

	if active.PID == 0 {
		return ProcessIdentity{}, ErrSunshineProcessMissing
	}

	return active, nil
}

// Stop 停止自有作业并检查进程，用户切换或注销后仍按原归属清理。
func (control *SunshineSessionControl) Stop(ctx context.Context) error {
	if !control.owner.IsValid() {
		return ErrNoConsoleUser
	}

	stopCtx, cancel := context.WithTimeout(ctx, processStopTimeout)
	defer cancel()

	isLoaded, err := control.checkJob(stopCtx)
	if err != nil {
		return errors.Join(err, stopSunshineProcesses(stopCtx, control.target, control.processes))
	}

	if isLoaded {
		if _, err := control.runner.Run(stopCtx, launchctlPath, "bootout", control.job); err != nil && !isSunshineJobNotLoaded(err) {
			return errors.Join(fmt.Errorf("停止 Sunshine 用户服务失败: %w", err), stopSunshineProcesses(stopCtx, control.target, control.processes))
		}

		return stopSunshineProcessesWithJobCheck(stopCtx, control.target, control.processes, control.checkJob)
	}

	return stopSunshineProcesses(stopCtx, control.target, control.processes)
}

// StopInstalledSunshine 核验部署记录并停止已登记的用户作业与旧系统作业。
func StopInstalledSunshine(ctx context.Context, layout Layout, options InstalledSunshineStopOptions) error {
	runner := options.Runner
	if runner == nil {
		runner = ExecRunner{}
	}

	record, err := ReadSunshineInstallRecord(layout)
	if err != nil {
		return err
	}

	layout, hasPrevious, err := ResolveSunshineStopLayout(ctx, runner, layout, record)
	if err != nil {
		return err
	}

	if err := StopLegacySunshineJob(ctx, runner); err != nil {
		return err
	}

	if !hasPrevious {
		return nil
	}

	if record.SunshineUser != nil {
		control := NewSunshineSessionControl(layout, *record.SunshineUser, runner)
		if err := control.Stop(ctx); err != nil {
			return err
		}
	}

	stopLegacyProcesses := options.StopLegacyProcesses
	if stopLegacyProcesses == nil {
		stopLegacyProcesses = StopLegacySunshineProcesses
	}

	return stopLegacyProcesses(ctx, layout)
}

// StopLegacySunshineJob 停止旧 system 作业并复核已卸载。
func StopLegacySunshineJob(ctx context.Context, runner CommandRunner) error {
	job := "system/" + SunshineLabel
	_, stopErr := runner.Run(ctx, launchctlPath, "bootout", job)

	var exitError *ExitError
	if stopErr != nil && !isSunshineJobNotLoaded(stopErr) &&
		(!errors.As(stopErr, &exitError) || exitError.ExitCode != launchctlIOErrorExitCode) {
		return fmt.Errorf("停止旧 Sunshine 系统服务失败: %w", stopErr)
	}

	_, queryErr := runner.Run(ctx, launchctlPath, "print", job)
	if isSunshineJobNotLoaded(queryErr) {
		return nil
	}

	if queryErr != nil {
		return fmt.Errorf("无法核验旧 Sunshine 系统服务已卸载: %w", errors.Join(stopErr, queryErr))
	}

	return errors.Join(errors.New("停止后仍能查到旧 Sunshine 系统服务"), stopErr)
}

// StopLegacySunshineProcesses 清理旧 system 作业脱离 launchd 后仍存在的自有 root Sunshine。
func StopLegacySunshineProcesses(ctx context.Context, layout Layout) error {
	stopCtx, cancel := context.WithTimeout(ctx, processStopTimeout)
	defer cancel()

	return stopSunshineProcesses(stopCtx, sunshineProcessTarget{
		binaryPath: layout.SunshineBinary(),
		configPath: layout.SunshineConfigFile(),
	}, sunshineProcessSource{
		list:   listSunshineProcesses,
		signal: signalSunshineProcess,
	})
}

func (control *SunshineSessionControl) checkJob(ctx context.Context) (bool, error) {
	output, err := control.runner.Run(ctx, launchctlPath, "print", control.job)
	if isSunshineJobNotLoaded(err) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("查询 Sunshine 用户服务失败: %w", err)
	}

	var plist, binary string

	for _, line := range strings.Split(string(output), "\n") {
		key, value, isEntry := strings.Cut(strings.TrimSpace(line), " = ")
		if !isEntry {
			continue
		}

		switch key {
		case "path":
			if plist == "" {
				plist = value
			}
		case "program":
			if binary == "" {
				binary = value
			}
		}
	}

	if filepath.Clean(plist) != control.plist || filepath.Clean(binary) != control.target.binaryPath {
		return false, errors.New("无法核验 Sunshine 用户服务的归属")
	}

	return true, nil
}

func isSunshineJobNotLoaded(err error) bool {
	var exitError *ExitError
	if !errors.As(err, &exitError) {
		return false
	}

	return exitError.ExitCode == launchctlServiceNotFoundExitCode ||
		strings.Contains(exitError.Stderr, "Could not find service") ||
		strings.Contains(exitError.Stderr, "Could not find domain") ||
		strings.Contains(exitError.Stderr, "No such process")
}

func stopSunshineProcesses(ctx context.Context, target sunshineProcessTarget, source sunshineProcessSource) error {
	return stopSunshineProcessesWithJobCheck(ctx, target, source, nil)
}

// stopSunshineProcessesWithJobCheck 在同一截止时间内停止自有进程并核验作业已卸载。
func stopSunshineProcessesWithJobCheck(ctx context.Context, target sunshineProcessTarget, source sunshineProcessSource, checkJob func(context.Context) (bool, error)) error {
	graceDeadline := time.Now().Add(processGracePeriod)
	ticker := time.NewTicker(processPollInterval)
	defer ticker.Stop()

	signaled := make(map[ProcessIdentity]syscall.Signal)
	isEmpty := false
	isJobLoaded := false

	for ctx.Err() == nil {
		processes, err := source.list(target)
		if err != nil {
			return err
		}

		if ctx.Err() != nil {
			break
		}

		if len(processes) == 0 && isEmpty {
			if checkJob == nil {
				return nil
			}

			isJobLoaded, err = checkJob(ctx)
			if err != nil {
				return errors.Join(err, ctx.Err())
			}

			if !isJobLoaded && ctx.Err() == nil {
				return nil
			}
		}

		isEmpty = len(processes) == 0
		signal := syscall.SIGTERM

		if time.Now().After(graceDeadline) {
			signal = syscall.SIGKILL
		}

		for _, process := range processes {
			if signaled[process] == signal {
				continue
			}

			if err := source.signal(target, process, signal); err != nil {
				return fmt.Errorf("停止 Sunshine 进程 %d 失败: %w", process.PID, err)
			}

			signaled[process] = signal
		}

		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}

	if isEmpty && isJobLoaded {
		return fmt.Errorf("停止后仍能查到 Sunshine 用户服务: %w", ctx.Err())
	}

	return fmt.Errorf("未能核实所有 Sunshine 进程退出: %w", ctx.Err())
}
