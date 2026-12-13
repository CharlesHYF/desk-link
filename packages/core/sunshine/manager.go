// 启动、停止并检查 DeskLink 自有 Sunshine 的健康状态，支持子进程与系统服务两种模式
// 创建日期：2026-12-04
// 修改日期：2026-12-13

package sunshine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// 启动与停止的默认等待时间，Sunshine 完成编码器探测后才监听，慢机器上探测需 30 秒以上。
const (
	defaultStartTimeout = 90 * time.Second
	defaultStopTimeout  = 10 * time.Second
)

// healthPollInterval 是启动期间轮询 serverinfo 的间隔。
const healthPollInterval = 200 * time.Millisecond

// healthRequestTimeout 是单次健康检查请求的超时。
const healthRequestTimeout = 2 * time.Second

// killWaitTimeout 是强制结束进程后等待其退出的上限。
const killWaitTimeout = 5 * time.Second

// outputTailBytes 是保留的子进程输出尾部大小，用于启动失败时给出原因。
const outputTailBytes = 4096

// defaultServiceName 是服务控制没有提供名称时错误信息里使用的服务名。
const defaultServiceName = "desk-link-sunshine"

// Options 是 Manager 的构造参数。
type Options struct {
	// BinaryPath 是 Sunshine 可执行文件的绝对路径，服务模式下可为空，非空时用于每次启动前执行 --creds。
	// 服务模式下不传路径会跳过 --creds，Sunshine 管理接口无法通过 DeskLink 的认证。
	BinaryPath string
	// ConfigDir 是独立配置目录，规则见 NewLayout。
	ConfigDir string
	// ConfigFile 非空时覆盖 sunshine.conf 的位置，规则见 Layout.WithConfigFile，其余状态文件仍在 ConfigDir。
	ConfigFile string
	// StartTimeout 为 0 时使用默认 90 秒。
	StartTimeout time.Duration
	// StopTimeout 为 0 时使用默认 10 秒。
	StopTimeout time.Duration
	// IsPortSetFree 为 nil 时使用 IsPortSetFree。
	IsPortSetFree func(ports.PortSet) bool
	// CandidateBases 为空时使用 ports.CandidateBases。
	CandidateBases []int
	// ServiceControl 为 nil 时以子进程运行 Sunshine，非 nil 时启停系统服务。
	ServiceControl ServiceControl
	RuntimeUser    *macdeploy.ConsoleUser
}

// Manager 管理一个 Sunshine 子进程。
type Manager struct {
	options Options
	layout  Layout
	mutex   sync.Mutex
	current *runningInstance
	// outputName 是 output_name 配置值，为空时由 Sunshine 自选显示器。
	outputName string
	// isReusedLastBase 记录最近一次启动成功时实际基准端口是否等于启动前保存的 LastBase。
	isReusedLastBase bool
}

// runningInstance 是一次启动产生的进程与连接信息。
type runningInstance struct {
	command   *exec.Cmd
	isService bool
	done      chan struct{}
	output    *tailBuffer
	portSet   ports.PortSet
	instance  Instance
}

// tailBuffer 只保留写入内容的尾部，并发安全。
type tailBuffer struct {
	mutex   sync.Mutex
	content []byte
}

// Write 追加内容并丢弃超出上限的头部。
func (buffer *tailBuffer) Write(content []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	buffer.content = append(buffer.content, content...)

	if len(buffer.content) > outputTailBytes {
		buffer.content = buffer.content[len(buffer.content)-outputTailBytes:]
	}

	return len(content), nil
}

// String 返回当前保留的内容。
func (buffer *tailBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return strings.TrimSpace(string(buffer.content))
}

// NewManager 校验二进制与配置目录后创建 Manager，不会启动进程或服务。
func NewManager(options Options) (*Manager, error) {
	if err := validateBinaryPath(options); err != nil {
		return nil, err
	}

	layout, err := NewLayout(options.ConfigDir)

	if err != nil {
		return nil, err
	}

	if options.ConfigFile != "" {
		layout, err = layout.WithConfigFile(options.ConfigFile)

		if err != nil {
			return nil, err
		}
	}

	if options.RuntimeUser != nil {
		if !options.RuntimeUser.IsValid() || options.ServiceControl == nil {
			return nil, macdeploy.ErrNoConsoleUser
		}

		layout = layout.withUserRuntime()
	}

	if options.StartTimeout <= 0 {
		options.StartTimeout = defaultStartTimeout
	}

	if options.StopTimeout <= 0 {
		options.StopTimeout = defaultStopTimeout
	}

	if options.IsPortSetFree == nil {
		options.IsPortSetFree = IsPortSetFree
	}

	if len(options.CandidateBases) == 0 {
		options.CandidateBases = ports.CandidateBases()
	}

	return &Manager{
		options: options,
		layout:  layout,
	}, nil
}

// validateBinaryPath 校验二进制路径，服务模式下路径为空时跳过。
func validateBinaryPath(options Options) error {
	if options.ServiceControl != nil && options.BinaryPath == "" {
		return nil
	}

	if options.BinaryPath == "" || !filepath.IsAbs(options.BinaryPath) {
		return fmt.Errorf("二进制路径需要绝对路径 %q: %w", options.BinaryPath, ErrBinaryInvalid)
	}

	info, err := os.Stat(options.BinaryPath)

	if err != nil {
		return fmt.Errorf("读取二进制失败 %s: %w: %w", options.BinaryPath, err, ErrBinaryInvalid)
	}

	if info.IsDir() {
		return fmt.Errorf("二进制路径是目录 %s: %w", options.BinaryPath, ErrBinaryInvalid)
	}

	return nil
}

// Layout 返回实例的配置目录布局。
func (manager *Manager) Layout() Layout {
	return manager.layout
}

// Start 选择端口并写入配置，再启动子进程或系统服务，等待健康检查通过后返回实际使用的端口组。
func (manager *Manager) Start(ctx context.Context) (ports.PortSet, error) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	if manager.current != nil && !manager.current.isExited() {
		return ports.PortSet{}, ErrAlreadyRunning
	}

	manager.current = nil

	instance, err := manager.layout.LoadOrCreateInstance()

	if err != nil {
		return ports.PortSet{}, err
	}

	portSet, err := ports.SelectPortSetFrom(instance.LastBase, manager.options.CandidateBases, manager.options.IsPortSetFree)

	if err != nil {
		return ports.PortSet{}, fmt.Errorf("选择端口组失败: %w", err)
	}

	if err := manager.layout.WriteConfigWithOutput(portSet.Base, manager.outputName); err != nil {
		return ports.PortSet{}, err
	}

	started, err := manager.launch(ctx, portSet, instance)

	if err != nil {
		return ports.PortSet{}, err
	}

	isReused := instance.LastBase != 0 && instance.LastBase == portSet.Base

	if instance.LastBase != portSet.Base {
		instance.LastBase = portSet.Base

		if err := manager.layout.SaveInstance(instance); err != nil {
			manager.abortStarted(started)

			return ports.PortSet{}, err
		}
	}

	manager.current = started
	manager.isReusedLastBase = isReused

	return portSet, nil
}

// IsReusedLastBase 返回最近一次启动成功时是否沿用了启动前保存的基准端口，从未启动成功时为 false。
func (manager *Manager) IsReusedLastBase() bool {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	return manager.isReusedLastBase
}

// SetOutputName 把串流显示器写入配置，Sunshine 运行中时重启使其生效，未运行时只改配置。
// 重启不受 ctx 取消影响，只受停止与启动超时之和限制，重启失败时回滚原显示器并再次启动。
// 重启可能换端口组，调用方需读取 PortSet；displayID 含换行时返回 ErrConfigDirInvalid。
func (manager *Manager) SetOutputName(ctx context.Context, displayID string) error {
	if strings.ContainsAny(displayID, "\r\n") {
		return fmt.Errorf("显示器 ID 含换行: %w", ErrConfigDirInvalid)
	}

	manager.mutex.Lock()
	previousName := manager.outputName
	manager.outputName = displayID
	isRunning := manager.current != nil && !manager.current.isExited()
	manager.mutex.Unlock()

	if !isRunning {
		return manager.rewriteIdleConfig(displayID)
	}

	restartCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), manager.options.StopTimeout+manager.options.StartTimeout)
	defer cancel()

	if err := manager.Stop(restartCtx); err != nil {
		return fmt.Errorf("重启 Sunshine 前停止失败: %w", err)
	}

	_, startErr := manager.Start(restartCtx)

	if startErr == nil {
		return nil
	}

	return manager.rollbackOutputName(previousName, startErr)
}

// rollbackOutputName 在新显示器启动失败后恢复原显示器配置并重新启动，返回包含两次结果的错误。
func (manager *Manager) rollbackOutputName(previousName string, startErr error) error {
	manager.mutex.Lock()
	manager.outputName = previousName
	manager.mutex.Unlock()

	rollbackCtx, cancel := context.WithTimeout(context.Background(), manager.options.StartTimeout)
	defer cancel()

	if _, err := manager.Start(rollbackCtx); err != nil {
		return fmt.Errorf("重启 Sunshine 失败: %w，恢复原显示器后启动也失败: %w", startErr, err)
	}

	return fmt.Errorf("重启 Sunshine 失败，已恢复原显示器: %w", startErr)
}

// rewriteIdleConfig 在未运行时按上次端口重写配置文件，没有记录时使用标准基准端口。
func (manager *Manager) rewriteIdleConfig(displayID string) error {
	instance, err := manager.layout.LoadOrCreateInstance()

	if err != nil {
		return err
	}

	base := instance.LastBase

	if base == 0 {
		base = ports.StandardBase
	}

	return manager.layout.WriteConfigWithOutput(base, displayID)
}

// Stop 停止自己启动的子进程或系统服务，没有运行时返回 ErrNotRunning。
// 子进程模式下 Windows 直接结束，其他系统先发 SIGTERM，超时再强制结束。
func (manager *Manager) Stop(ctx context.Context) error {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	if manager.current == nil {
		return ErrNotRunning
	}

	stopping := manager.current

	if stopping.isService {
		if manager.options.RuntimeUser == nil {
			manager.current = nil
		}

		if err := manager.stopService(ctx); err != nil {
			return err
		}

		manager.current = nil

		return nil
	}

	manager.current = nil

	if stopping.isExited() {
		return nil
	}

	return stopProcess(ctx, stopping, manager.options.StopTimeout)
}

// CheckHealth 检查进程仍在运行且 serverinfo 返回 200。
func (manager *Manager) CheckHealth(ctx context.Context) error {
	running, err := manager.getCurrent()

	if err != nil {
		return err
	}

	if running.isExited() {
		return fmt.Errorf("%w: %s", ErrProcessExited, running.output.String())
	}

	client := NewClientForPorts(manager.layout, running.instance, running.portSet)

	checkCtx, cancel := context.WithTimeout(ctx, healthRequestTimeout)
	defer cancel()

	if _, err := client.GetServerInfo(checkCtx); err != nil {
		return fmt.Errorf("%w: %w", ErrUnhealthy, err)
	}

	return nil
}

// IsRunning 返回子进程是否仍在运行。
func (manager *Manager) IsRunning() bool {
	running, err := manager.getCurrent()

	return err == nil && !running.isExited()
}

// PortSet 返回运行中实例使用的端口组，没有运行时第二个返回值为 false。
func (manager *Manager) PortSet() (ports.PortSet, bool) {
	running, err := manager.getCurrent()

	if err != nil || running.isExited() {
		return ports.PortSet{}, false
	}

	return running.portSet, true
}

// NewClient 返回访问运行中实例的接口客户端。
func (manager *Manager) NewClient() (*Client, error) {
	running, err := manager.getCurrent()

	if err != nil {
		return nil, err
	}

	if running.isExited() {
		return nil, ErrProcessExited
	}

	return NewClientForPorts(manager.layout, running.instance, running.portSet), nil
}

// launch 按模式启动 Sunshine 并等待健康检查通过，失败时不保留任何运行中的进程或服务。
func (manager *Manager) launch(ctx context.Context, portSet ports.PortSet, instance Instance) (*runningInstance, error) {
	if manager.options.ServiceControl != nil {
		return manager.startService(ctx, portSet, instance)
	}

	if err := manager.writeCredentials(ctx, instance); err != nil {
		return nil, err
	}

	started, err := manager.spawn(portSet, instance)

	if err != nil {
		return nil, err
	}

	if err := manager.waitHealthy(ctx, started); err != nil {
		return nil, err
	}

	return started, nil
}

// abortStarted 保存实例信息失败时结束刚启动的子进程或服务。
func (manager *Manager) abortStarted(started *runningInstance) {
	if started.isService {
		_ = manager.stopService(context.Background())

		return
	}

	abortProcess(started)
}

// getCurrent 在锁内读取当前实例，没有时返回 ErrNotRunning。
func (manager *Manager) getCurrent() (*runningInstance, error) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()

	if manager.current == nil {
		return nil, ErrNotRunning
	}

	return manager.current, nil
}

// writeCredentials 执行 sunshine <配置文件> --creds <用户名> <密码>，把凭据写入独立状态文件并核验文件已生成。
// 工作目录为可执行文件目录，Sunshine 才能按相对路径找到 assets；它在配置失败时仍以退出码 0 退出。
func (manager *Manager) writeCredentials(ctx context.Context, instance Instance) error {
	command := exec.CommandContext(ctx, manager.options.BinaryPath, manager.layout.ConfigFile(), "--creds", instance.Username, instance.Password)
	command.Dir = manager.getWorkDir()
	command.Env = manager.buildEnvironment()

	if manager.options.RuntimeUser != nil {
		if err := configureRuntimeCredentials(command, *manager.options.RuntimeUser); err != nil {
			return err
		}
	}

	output, err := command.CombinedOutput()
	message := maskPassword(strings.TrimSpace(string(output)), instance.Password)

	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("写入 Sunshine 凭据被中断: %w", ctx.Err())
		}

		return fmt.Errorf("%w: %w: %s", ErrCredentialsFailed, err, message)
	}

	return manager.verifyCredentialsFile(message)
}

// verifyCredentialsFile 核验 credentials_file 已生成且非空，output 是已脱敏的命令输出。
func (manager *Manager) verifyCredentialsFile(output string) error {
	var info os.FileInfo
	var err error

	if manager.options.RuntimeUser == nil {
		info, err = os.Stat(manager.layout.StateFile())
	} else {
		file, openErr := macdeploy.OpenSunshineRuntimeState(manager.layout.ConfigDir(), *manager.options.RuntimeUser)
		if openErr != nil {
			err = openErr
		} else {
			defer func() {
				_ = file.Close()
			}()

			info, err = file.Stat()
		}
	}

	if err != nil {
		return fmt.Errorf("%w: 凭据文件未生成: %s", ErrCredentialsFailed, output)
	}

	if info.Size() == 0 {
		return fmt.Errorf("%w: 凭据文件为空: %s", ErrCredentialsFailed, output)
	}

	return nil
}

// maskPassword 把输出中的密码替换为 ***，密码为空时原样返回。
func maskPassword(output string, password string) string {
	if password == "" {
		return output
	}

	return strings.ReplaceAll(output, password, "***")
}

// getWorkDir 返回 Sunshine 的工作目录：可执行文件所在目录，SUNSHINE_ASSETS_DIR 的相对路径以它为基准。
func (manager *Manager) getWorkDir() string {
	return filepath.Dir(manager.options.BinaryPath)
}

// spawn 启动 Sunshine 子进程并开始监听其退出。
func (manager *Manager) spawn(portSet ports.PortSet, instance Instance) (*runningInstance, error) {
	command := exec.Command(manager.options.BinaryPath, manager.layout.ConfigFile())
	command.Dir = manager.getWorkDir()
	command.Env = manager.buildEnvironment()

	output := &tailBuffer{}
	command.Stdout = output
	command.Stderr = output

	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("启动 Sunshine 失败: %w", err)
	}

	started := &runningInstance{
		command:  command,
		done:     make(chan struct{}),
		output:   output,
		portSet:  portSet,
		instance: instance,
	}

	go func() {
		_ = command.Wait()

		close(started.done)
	}()

	return started, nil
}

// buildEnvironment 在继承环境上把 HOME 与 XDG 目录重定向到配置目录，避免读写用户自己的 Sunshine 目录。
func (manager *Manager) buildEnvironment() []string {
	home := manager.layout.HomeDir()

	overrides := []string{
		"HOME=" + home,
		"USERPROFILE=" + home,
		"APPDATA=" + home,
		"LOCALAPPDATA=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
	}

	return append(os.Environ(), overrides...)
}

// waitHealthy 轮询 serverinfo 直到通过；进程提前退出或超时时结束进程并返回错误。
func (manager *Manager) waitHealthy(ctx context.Context, started *runningInstance) error {
	startCtx, cancel := context.WithTimeout(ctx, manager.options.StartTimeout)
	defer cancel()

	client := NewClientForPorts(manager.layout, started.instance, started.portSet)
	ticker := time.NewTicker(healthPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-started.done:
			return fmt.Errorf("%w: %s", ErrProcessExited, started.output.String())
		case <-startCtx.Done():
			abortProcess(started)

			if ctx.Err() != nil {
				return ctx.Err()
			}

			return fmt.Errorf("%w: %s", ErrStartTimeout, started.output.String())
		case <-ticker.C:
			requestCtx, requestCancel := context.WithTimeout(startCtx, healthRequestTimeout)
			_, err := client.GetServerInfo(requestCtx)

			requestCancel()

			if err == nil {
				return nil
			}
		}
	}
}

// startService 依次清掉服务上次残留、执行 --creds 写入凭据、启动服务并等待 serverinfo 通过，配置必须已写好。
func (manager *Manager) startService(ctx context.Context, portSet ports.PortSet, instance Instance) (*runningInstance, error) {
	serviceName := manager.getServiceName()

	if err := manager.stopService(ctx); err != nil {
		return nil, err
	}

	// 旧实例停止后再写凭据，避免旧实例退出时保存的状态覆盖新凭据；路径为空时无法执行 --creds。
	if manager.options.BinaryPath != "" {
		if err := manager.writeCredentials(ctx, instance); err != nil {
			return nil, err
		}
	}

	startCtx, cancel := context.WithTimeout(ctx, manager.options.StartTimeout)
	defer cancel()

	if err := manager.options.ServiceControl.Start(startCtx); err != nil {
		return nil, fmt.Errorf("启动服务 %s 失败: %w: %w", serviceName, ErrServiceControlFailed, err)
	}

	started := &runningInstance{
		isService: true,
		done:      make(chan struct{}),
		portSet:   portSet,
		instance:  instance,
	}

	if err := manager.waitServiceHealthy(ctx, startCtx, started); err != nil {
		return nil, err
	}

	return started, nil
}

// waitServiceHealthy 轮询 serverinfo 直到通过；超时或 ctx 取消时停止服务并返回错误。
func (manager *Manager) waitServiceHealthy(ctx context.Context, startCtx context.Context, started *runningInstance) error {
	client := NewClientForPorts(manager.layout, started.instance, started.portSet)
	ticker := time.NewTicker(healthPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-startCtx.Done():
			stopErr := manager.stopService(context.WithoutCancel(ctx))

			if ctx.Err() != nil {
				return ctx.Err()
			}

			return manager.buildServiceTimeoutError(stopErr)
		case <-ticker.C:
			requestCtx, requestCancel := context.WithTimeout(startCtx, healthRequestTimeout)
			_, err := client.GetServerInfo(requestCtx)

			requestCancel()

			if err == nil {
				return nil
			}
		}
	}
}

// buildServiceTimeoutError 组装启动超时错误，包含服务名、日志位置与停止服务的失败原因。
func (manager *Manager) buildServiceTimeoutError(stopErr error) error {
	message := fmt.Sprintf("服务 %s 在 %s 内没有通过健康检查，请查看 Sunshine 服务日志 %s", manager.getServiceName(), manager.options.StartTimeout, manager.layout.LogFile())

	if stopErr != nil {
		return fmt.Errorf("%w: %s: %w", ErrStartTimeout, message, stopErr)
	}

	return fmt.Errorf("%w: %s", ErrStartTimeout, message)
}

// stopService 调用服务控制停止服务，受 StopTimeout 限制。
func (manager *Manager) stopService(ctx context.Context) error {
	stopCtx, cancel := context.WithTimeout(ctx, manager.options.StopTimeout)
	defer cancel()

	if err := manager.options.ServiceControl.Stop(stopCtx); err != nil {
		return fmt.Errorf("停止服务 %s 失败: %w: %w", manager.getServiceName(), ErrServiceControlFailed, err)
	}

	return nil
}

// getServiceName 返回服务名，服务控制没有提供 Name 方法时使用默认名。
func (manager *Manager) getServiceName() string {
	named, isNamed := manager.options.ServiceControl.(interface{ Name() string })

	if isNamed && named.Name() != "" {
		return named.Name()
	}

	return defaultServiceName
}

// isExited 判断子进程是否已退出。
func (running *runningInstance) isExited() bool {
	select {
	case <-running.done:
		return true
	default:
		return false
	}
}

// stopProcess 请求进程退出，超过 stopTimeout 或 ctx 取消后强制结束。
func stopProcess(ctx context.Context, running *runningInstance, stopTimeout time.Duration) error {
	if err := requestExit(running.command.Process); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return killProcess(running)
	}

	timer := time.NewTimer(stopTimeout)
	defer timer.Stop()

	select {
	case <-running.done:
		return nil
	case <-timer.C:
	case <-ctx.Done():
	}

	return killProcess(running)
}

// requestExit 请求进程退出：Windows 没有 SIGTERM，直接结束进程。
func requestExit(process *os.Process) error {
	if runtime.GOOS == "windows" {
		return process.Kill()
	}

	return process.Signal(syscall.SIGTERM)
}

// abortProcess 启动失败时强制结束进程并等待其退出。
func abortProcess(running *runningInstance) {
	_ = killProcess(running)
}

// killProcess 强制结束进程并最多等待 killWaitTimeout。
func killProcess(running *runningInstance) error {
	if err := running.command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("强制结束 Sunshine 失败: %w", err)
	}

	timer := time.NewTimer(killWaitTimeout)
	defer timer.Stop()

	select {
	case <-running.done:
		return nil
	case <-timer.C:
		return fmt.Errorf("强制结束后进程仍未退出: %w", ErrProcessExited)
	}
}
