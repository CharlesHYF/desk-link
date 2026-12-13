// 定位 Moonlight 可执行文件、维护 DeskLink 独立配置目录并执行配对命令
// 创建日期：2026-12-05
// 修改日期：2026-12-13

// Package moonlight 在用户会话里以独立进程启动 Moonlight，执行配对与串流命令。
package moonlight

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BinaryEnv 是覆盖 Moonlight 可执行文件路径的环境变量。
const BinaryEnv = "DESKLINK_MOONLIGHT_BIN"

// DefaultAppName 是串流默认启动的应用名，对应 Sunshine 的桌面应用。
const DefaultAppName = "Desktop"

// portableFileName 是配置目录下的标记文件，Moonlight 看到它就使用工作目录里的独立配置。
const portableFileName = "portable.dat"

// configDirName 与 moonlightDirName 组成配置目录 <用户配置目录>/DeskLink/moonlight。
const configDirName = "DeskLink"

const moonlightDirName = "moonlight"

// macOSBinaryPath 是 macOS 上 Moonlight 的默认安装位置。
const macOSBinaryPath = "/Applications/Moonlight.app/Contents/MacOS/Moonlight"

// windowsBinaryRelativePath 是 Windows 上 Moonlight 相对 ProgramFiles 的默认安装位置。
const windowsBinaryRelativePath = `Moonlight Game Streaming\Moonlight.exe`

// windowsBundledDirName 与 windowsBundledBinaryName 组成安装器放在 desklink.exe 同级的内置位置 moonlight\Moonlight.exe。
const windowsBundledDirName = "moonlight"

const windowsBundledBinaryName = "Moonlight.exe"

// macOSBundledRelativePath 是 Moonlight.app 相对 DeskLink.app 的 Contents 目录的内置位置。
const macOSBundledRelativePath = "Resources/Moonlight.app/Contents/MacOS/Moonlight"

// pairPollInterval 是配对期间检查 Moonlight 配置的间隔。
const pairPollInterval = 200 * time.Millisecond

// outputLogPrefix 是 DeskLink 记录 Moonlight 输出的日志文件名前缀，诊断包按 Moonlight-*.log 收集。
const outputLogPrefix = "Moonlight-desklink-"

// maxOutputLogFiles 是配置目录里保留的 DeskLink 输出日志个数，超出时删除最旧的。
const maxOutputLogFiles = 10

// maxOutputBytes 是保留的 Moonlight 输出长度，用于拼进错误信息。
const maxOutputBytes = 512

// ErrMoonlightNotFound 表示环境变量、内置位置与系统安装位置都没有找到 Moonlight 可执行文件。
var ErrMoonlightNotFound = errors.New("未找到 Moonlight 可执行文件")

// ErrStreamLaunchFailed 表示 Moonlight 进程无法启动，或启动后很快以非零状态退出。
var ErrStreamLaunchFailed = errors.New("启动 Moonlight 失败")

// ErrPairFailed 表示 Moonlight 配对命令以非零状态退出。
var ErrPairFailed = errors.New("执行 Moonlight 配对失败")

// Options 是启动 Moonlight 所需的路径。
type Options struct {
	// BinaryPath 是 Moonlight 可执行文件路径。
	BinaryPath string
	// ConfigDir 是 DeskLink 独立的 Moonlight 配置目录，同时作为 Moonlight 的工作目录。
	ConfigDir string
}

// Launcher 按 Options 启动 Moonlight 进程。
type Launcher struct {
	options     Options
	launchGrace time.Duration
	stopGrace   time.Duration
	// logPollInterval 是串流期间读取 Moonlight 日志的间隔。
	logPollInterval time.Duration
	// isOutputLogged 为 true 时把 Moonlight 的标准输出与标准错误写入配置目录的日志文件。
	isOutputLogged bool
}

// Locate 按环境变量、内置位置与平台默认位置查找 Moonlight，并给出 DeskLink 独立配置目录。
func Locate() (Options, error) {
	binaryPath, err := locateBinary()

	if err != nil {
		return Options{}, err
	}

	configDir, err := GetConfigDir()

	if err != nil {
		return Options{}, err
	}

	return Options{
		BinaryPath: binaryPath,
		ConfigDir:  configDir,
	}, nil
}

// GetConfigDir 返回 DeskLink 独立的 Moonlight 配置目录，Moonlight 的日志也写在这里。
func GetConfigDir() (string, error) {
	userConfigDir, err := os.UserConfigDir()

	if err != nil {
		return "", fmt.Errorf("读取用户配置目录失败: %w", err)
	}

	return filepath.Join(userConfigDir, configDirName, moonlightDirName), nil
}

// locateBinary 返回 Moonlight 可执行文件路径，依次查找环境变量、内置位置与系统安装位置。
func locateBinary() (string, error) {
	executablePath, err := os.Executable()

	if err != nil {
		executablePath = ""
	}

	return locateBinaryIn(runtime.GOOS, executablePath, os.Getenv, isExistingFile)
}

// locateBinaryIn 按系统名、当前程序路径、环境变量读取函数与文件存在检查函数查找 Moonlight。
// 当前程序路径为空时跳过内置位置；找不到时错误信息列出全部已检查的路径。
func locateBinaryIn(goos string, executablePath string, getenv func(string) string, isExisting func(string) bool) (string, error) {
	if override := getenv(BinaryEnv); override != "" {
		return override, nil
	}

	var candidates []string
	var skippedReasons []string

	bundledPath := bundledBinaryPath(goos, executablePath)

	if bundledPath != "" {
		candidates = append(candidates, bundledPath)
	}

	switch goos {
	case "darwin":
		candidates = append(candidates, macOSBinaryPath)
	case "windows":
		programFiles := getenv("ProgramFiles")

		if programFiles == "" {
			skippedReasons = append(skippedReasons, "环境变量 ProgramFiles 为空，已跳过系统安装位置")
		} else {
			candidates = append(candidates, filepath.Join(programFiles, windowsBinaryRelativePath))
		}
	default:
		skippedReasons = append(skippedReasons, "当前系统没有默认位置")
	}

	for _, candidate := range candidates {
		if isExisting(candidate) {
			return candidate, nil
		}
	}

	details := append([]string{}, candidates...)
	details = append(details, skippedReasons...)

	return "", fmt.Errorf("%w: 已检查 %s", ErrMoonlightNotFound, strings.Join(details, "; "))
}

// bundledBinaryPath 返回随 DeskLink 一起安装的 Moonlight 路径，当前程序不在受支持的布局内时返回空串。
func bundledBinaryPath(goos string, executablePath string) string {
	if executablePath == "" {
		return ""
	}

	switch goos {
	case "windows":
		return filepath.Join(filepath.Dir(executablePath), windowsBundledDirName, windowsBundledBinaryName)
	case "darwin":
		macOSDir := filepath.Dir(executablePath)
		contentsDir := filepath.Dir(macOSDir)
		appDir := filepath.Dir(contentsDir)

		if filepath.Base(macOSDir) != "MacOS" || filepath.Base(contentsDir) != "Contents" || filepath.Ext(appDir) != ".app" {
			return ""
		}

		return filepath.Join(contentsDir, macOSBundledRelativePath)
	default:
		return ""
	}
}

// isExistingFile 检查路径是否存在。
func isExistingFile(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// NewLauncher 创建启动器，不检查路径是否存在。
func NewLauncher(options Options) *Launcher {
	return &Launcher{
		options:         options,
		launchGrace:     defaultLaunchGrace,
		stopGrace:       defaultStopGrace,
		logPollInterval: defaultLogPollInterval,
		// Windows 上 Moonlight 发现标准错误被重定向时不写自己的日志文件，由 DeskLink 记录输出。
		isOutputLogged: runtime.GOOS == "windows",
	}
}

// openOutputLog 在配置目录创建本次 Moonlight 进程的输出日志，未开启或创建失败时返回 nil，创建失败只记录日志。
func (launcher *Launcher) openOutputLog() *os.File {
	if !launcher.isOutputLogged {
		return nil
	}

	removeOldOutputLogs(launcher.options.ConfigDir)

	name := outputLogPrefix + strconv.FormatInt(time.Now().UnixMilli(), 10) + ".log"
	file, err := os.OpenFile(filepath.Join(launcher.options.ConfigDir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)

	if err != nil {
		slog.Warn("创建 Moonlight 输出日志失败", "error", err)

		return nil
	}

	return file
}

// removeOldOutputLogs 删除配置目录里多余的 DeskLink 输出日志，只留最新的 maxOutputLogFiles-1 个给本次新建的日志让位。
func removeOldOutputLogs(configDir string) {
	paths, err := filepath.Glob(filepath.Join(configDir, outputLogPrefix+"*.log"))

	if err != nil || len(paths) < maxOutputLogFiles {
		return
	}

	// 文件名后缀是毫秒时间戳且位数相同，按名称排序即按时间排序。
	sort.Strings(paths)

	for _, path := range paths[:len(paths)-maxOutputLogFiles+1] {
		if removeErr := os.Remove(path); removeErr != nil {
			slog.Warn("删除旧的 Moonlight 输出日志失败", "error", removeErr)
		}
	}
}

// EnsureConfigDir 创建配置目录并写入空的 portable.dat，使 Moonlight 使用 DeskLink 独立配置，并写入固定设置。
func (launcher *Launcher) EnsureConfigDir() error {
	if err := os.MkdirAll(launcher.options.ConfigDir, 0o700); err != nil {
		return fmt.Errorf("创建 Moonlight 配置目录失败: %w", err)
	}

	portablePath := filepath.Join(launcher.options.ConfigDir, portableFileName)
	file, err := os.OpenFile(portablePath, os.O_CREATE|os.O_WRONLY, 0o600)

	if err != nil {
		return fmt.Errorf("写入 %s 失败: %w", portableFileName, err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("关闭 %s 失败: %w", portableFileName, err)
	}

	return launcher.applyFixedSettings()
}

// Pair 执行 <bin> pair <address> --pin <pin>，在 Moonlight 保存被控端证书后立即结束配对窗口，不等待用户关闭成功提示。
// Moonlight 配对成功与失败都弹窗并以 0 退出，所以结果以配置中是否新保存了被控端证书为准，日志出现配对失败标记时优先判定失败；PIN 不写入日志与错误信息。
func (launcher *Launcher) Pair(ctx context.Context, address string, pin string) error {
	if err := launcher.EnsureConfigDir(); err != nil {
		return err
	}

	serverUUID := launcher.prepareServerForPairing(ctx, address)
	snapshot, err := launcher.queryCertificateSnapshot()

	if err != nil {
		return fmt.Errorf("读取 Moonlight 配对前证书失败: %w", err)
	}

	command := exec.Command(launcher.options.BinaryPath, "pair", address, "--pin", pin)
	command.Dir = launcher.options.ConfigDir

	var output lockedBuffer
	var writer io.Writer = &output
	outputLogPath := ""
	var maskedLog *pinMaskingWriter

	if logFile := launcher.openOutputLog(); logFile != nil {
		maskedLog = newPinMaskingWriter(logFile, pin)

		defer func() {
			maskedLog.Flush()
			_ = logFile.Close()
		}()

		writer = io.MultiWriter(&output, maskedLog)
		outputLogPath = logFile.Name()
	}

	command.Stdout = writer
	command.Stderr = writer
	tail := newLogTail(launcher.options.ConfigDir, outputLogPath, time.Now())

	if err := command.Start(); err != nil {
		return fmt.Errorf("启动 Moonlight 配对失败: %w: %w", ErrStreamLaunchFailed, err)
	}

	process := &StreamProcess{
		command:   command,
		done:      make(chan struct{}),
		stopGrace: launcher.stopGrace,
	}

	go process.waitExit()

	ticker := time.NewTicker(pairPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			_ = process.Stop()

			return fmt.Errorf("配对被取消: %w", ctx.Err())
		case <-process.done:
			// 进程已退出，先写出暂存字节，日志监视才能读到完整的最后一行。
			if maskedLog != nil {
				maskedLog.Flush()
			}

			if detail, isFailed := tail.queryPairFailure(); isFailed {
				return fmt.Errorf("%w: %s", ErrPairFailed, detail)
			}

			return launcher.checkPairExit(ctx, address, serverUUID, snapshot, process.exitError, strings.ReplaceAll(output.String(), pin, "****"))
		case <-ticker.C:
		}

		// Moonlight 配对失败后停在需要点击的错误对话框上不退出，按日志标记立即结束，不等到配对期限。
		if detail, isFailed := tail.queryPairFailure(); isFailed {
			if err := process.Stop(); err != nil {
				slog.Warn("结束 Moonlight 配对进程失败", "error", err)
			}

			return fmt.Errorf("%w: %s", ErrPairFailed, detail)
		}

		if serverUUID == "" {
			serverUUID, _ = queryServerUUID(ctx, address)
		}

		if serverUUID == "" {
			continue
		}

		isPaired, err := launcher.isServerNewlyPairedInSettings(serverUUID, snapshot)

		if err != nil || !isPaired {
			continue
		}

		// 配置已写入被控端证书，结束进程以关闭等待点击的成功提示；结束失败不影响配对结果。
		if err := process.Stop(); err != nil {
			slog.Warn("结束 Moonlight 配对进程失败", "error", err)
		}

		return nil
	}
}

// prepareServerForPairing 读取被控端标识并删除 Moonlight 中该被控端的旧条目，读取失败时返回空串，配对过程中再重试。
func (launcher *Launcher) prepareServerForPairing(ctx context.Context, address string) string {
	serverUUID, err := queryServerUUID(ctx, address)

	if err != nil {
		return ""
	}

	removedCount, err := launcher.forgetServerInSettings(serverUUID)

	if err != nil {
		slog.Warn("配对前删除 Moonlight 旧主机失败", "address", address, "error", err)
	} else if removedCount > 0 {
		slog.Info("配对前已删除 Moonlight 中该被控端的旧条目", "address", address, "count", removedCount)
	}

	return serverUUID
}

// checkPairExit 在 Moonlight 配对进程自行退出后，按配置中是否保存了启动前不存在的被控端证书判定结果。
func (launcher *Launcher) checkPairExit(ctx context.Context, address string, serverUUID string, snapshot certificateSnapshot, exitError error, detail string) error {
	if serverUUID == "" {
		serverUUID, _ = queryServerUUID(ctx, address)
	}

	if serverUUID != "" {
		isPaired, err := launcher.isServerNewlyPairedInSettings(serverUUID, snapshot)

		if err == nil && isPaired {
			return nil
		}
	}

	var exitCodeError *exec.ExitError

	if errors.As(exitError, &exitCodeError) {
		return fmt.Errorf("%w: 退出码 %d: %s", ErrPairFailed, exitCodeError.ExitCode(), detail)
	}

	return fmt.Errorf("%w: Moonlight 已退出但没有保存被控端证书: %s", ErrPairFailed, detail)
}

// pinMaskingWriter 把写入内容里的配对 PIN 替换为星号后再写入目标，跨两次写入的 PIN 也能替换。
type pinMaskingWriter struct {
	mutex   sync.Mutex
	target  io.Writer
	pin     []byte
	mask    []byte
	pending []byte
}

// newPinMaskingWriter 创建替换 pin 的写入器，pin 为空时原样写入。
func newPinMaskingWriter(target io.Writer, pin string) *pinMaskingWriter {
	return &pinMaskingWriter{
		target: target,
		pin:    []byte(pin),
		mask:   bytes.Repeat([]byte("*"), len(pin)),
	}
}

// Write 替换已完整出现的 PIN 后写出，只有末尾恰好是 PIN 开头几位时才暂存到下一次写入。
func (writer *pinMaskingWriter) Write(content []byte) (int, error) {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()

	if len(writer.pin) == 0 {
		return writer.target.Write(content)
	}

	combined := append(writer.pending, content...)
	combined = bytes.ReplaceAll(combined, writer.pin, writer.mask)
	keep := getPinPrefixSuffixLength(combined, writer.pin)
	writer.pending = append([]byte(nil), combined[len(combined)-keep:]...)

	if _, err := writer.target.Write(combined[:len(combined)-keep]); err != nil {
		return 0, err
	}

	return len(content), nil
}

// getPinPrefixSuffixLength 计算 content 末尾与 PIN 开头相同的最长字节数，不含完整 PIN。
func getPinPrefixSuffixLength(content []byte, pin []byte) int {
	for length := min(len(pin)-1, len(content)); length > 0; length-- {
		if bytes.HasSuffix(content, pin[:length]) {
			return length
		}
	}

	return 0
}

// Flush 写出暂存的末尾字节，进程结束后调用。
func (writer *pinMaskingWriter) Flush() {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()

	if len(writer.pending) == 0 {
		return
	}

	_, _ = writer.target.Write(writer.pending)
	writer.pending = nil
}

// lockedBuffer 是可并发写入的 limitedBuffer，进程运行期间也会读取。
type lockedBuffer struct {
	mutex  sync.Mutex
	buffer limitedBuffer
}

func (locked *lockedBuffer) Write(content []byte) (int, error) {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()

	return locked.buffer.Write(content)
}

func (locked *lockedBuffer) String() string {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()

	return locked.buffer.String()
}

// limitedBuffer 只保留前 maxOutputBytes 字节的输出，超出部分丢弃。
type limitedBuffer struct {
	buffer bytes.Buffer
}

func (limited *limitedBuffer) Write(content []byte) (int, error) {
	remaining := maxOutputBytes - limited.buffer.Len()

	if remaining > 0 {
		if len(content) < remaining {
			remaining = len(content)
		}

		limited.buffer.Write(content[:remaining])
	}

	return len(content), nil
}

func (limited *limitedBuffer) String() string {
	return strings.TrimSpace(limited.buffer.String())
}
