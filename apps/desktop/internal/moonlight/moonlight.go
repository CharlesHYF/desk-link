// 定位 Moonlight 可执行文件、维护 DeskLink 独立配置目录并执行配对命令
// 创建日期：2026-12-05
// 修改日期：2026-12-05

// Package moonlight 在用户会话里以独立进程启动 Moonlight，执行配对与串流命令。
package moonlight

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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

// maxOutputBytes 是保留的 Moonlight 输出长度，用于拼进错误信息。
const maxOutputBytes = 512

// ErrMoonlightNotFound 表示环境变量与默认位置都没有找到 Moonlight 可执行文件。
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
}

// Locate 按环境变量与平台默认位置查找 Moonlight，并给出 DeskLink 独立配置目录。
func Locate() (Options, error) {
	binaryPath, err := locateBinary()

	if err != nil {
		return Options{}, err
	}

	userConfigDir, err := os.UserConfigDir()

	if err != nil {
		return Options{}, fmt.Errorf("读取用户配置目录失败: %w", err)
	}

	return Options{
		BinaryPath: binaryPath,
		ConfigDir:  filepath.Join(userConfigDir, configDirName, moonlightDirName),
	}, nil
}

// locateBinary 返回 Moonlight 可执行文件路径，环境变量优先，其次平台默认位置。
func locateBinary() (string, error) {
	return locateBinaryIn(runtime.GOOS, os.Getenv, isExistingFile)
}

// locateBinaryIn 按系统名、环境变量读取函数与文件存在检查函数查找 Moonlight。
func locateBinaryIn(goos string, getenv func(string) string, isExisting func(string) bool) (string, error) {
	if override := getenv(BinaryEnv); override != "" {
		return override, nil
	}

	var candidate string

	switch goos {
	case "darwin":
		candidate = macOSBinaryPath
	case "windows":
		programFiles := getenv("ProgramFiles")

		if programFiles == "" {
			return "", fmt.Errorf("环境变量 ProgramFiles 为空: %w", ErrMoonlightNotFound)
		}

		candidate = filepath.Join(programFiles, windowsBinaryRelativePath)
	default:
		return "", fmt.Errorf("当前系统没有默认位置: %w", ErrMoonlightNotFound)
	}

	if !isExisting(candidate) {
		return "", fmt.Errorf("%s 不存在: %w", candidate, ErrMoonlightNotFound)
	}

	return candidate, nil
}

// isExistingFile 检查路径是否存在。
func isExistingFile(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// NewLauncher 创建启动器，不检查路径是否存在。
func NewLauncher(options Options) *Launcher {
	return &Launcher{
		options:     options,
		launchGrace: defaultLaunchGrace,
		stopGrace:   defaultStopGrace,
	}
}

// EnsureConfigDir 创建配置目录并写入空的 portable.dat，使 Moonlight 使用 DeskLink 独立配置。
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

	return nil
}

// Pair 执行 <bin> pair <address> --pin <pin>，命令以非零状态退出时返回 ErrPairFailed，无法启动时同时包装 ErrStreamLaunchFailed。
// PIN 只作为命令行参数传递，不写入日志，也不出现在返回的错误信息里。
func (launcher *Launcher) Pair(ctx context.Context, address string, pin string) error {
	if err := launcher.EnsureConfigDir(); err != nil {
		return err
	}

	command := exec.CommandContext(ctx, launcher.options.BinaryPath, "pair", address, "--pin", pin)
	command.Dir = launcher.options.ConfigDir

	var output limitedBuffer
	command.Stdout = &output
	command.Stderr = &output

	err := command.Run()

	if err == nil {
		return nil
	}

	if ctx.Err() != nil {
		return fmt.Errorf("配对被取消: %w", ctx.Err())
	}

	var exitError *exec.ExitError

	if !errors.As(err, &exitError) {
		return fmt.Errorf("启动 Moonlight 配对失败: %w: %w", ErrStreamLaunchFailed, err)
	}

	detail := strings.ReplaceAll(output.String(), pin, "****")

	return fmt.Errorf("%w: 退出码 %d: %s", ErrPairFailed, exitError.ExitCode(), detail)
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
