// 外部命令执行接口及其 exec 实现
// 创建日期：2026-12-04
// 修改日期：2026-12-06

package macdeploy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const (
	// maxStderrSummaryLength 是错误信息中保留的 stderr 最大字节数。
	maxStderrSummaryLength = 256

	// launchctlNoSuchProcessExitCode 是 launchctl 报告服务不存在的退出码之一。
	launchctlNoSuchProcessExitCode = 3

	// launchctlIOErrorExitCode 是旧版 macOS 对未加载服务执行 bootout 时返回的退出码。
	launchctlIOErrorExitCode = 5

	// launchctlServiceNotFoundExitCode 是 launchctl 报告找不到服务的退出码。
	launchctlServiceNotFoundExitCode = 113
)

// CommandRunner 执行外部命令并返回标准输出，测试时用假实现替换。
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout []byte, err error)
}

// ExitError 表示命令以非零状态退出。
type ExitError struct {
	Name     string
	ExitCode int
	Stderr   string
}

// Error 返回包含命令名、退出码与 stderr 摘要的错误描述。
func (exitError *ExitError) Error() string {
	return fmt.Sprintf("命令 %s 退出码 %d: %s", exitError.Name, exitError.ExitCode, exitError.Stderr)
}

// IsServiceNotLoaded 判断 launchctl 的错误是否表示服务未加载。
// 退出码为 3、5、113，或 stderr 含 Could not find、No such process 时返回 true。
func IsServiceNotLoaded(err error) bool {
	var exitError *ExitError
	if !errors.As(err, &exitError) {
		return false
	}

	switch exitError.ExitCode {
	case launchctlNoSuchProcessExitCode, launchctlIOErrorExitCode, launchctlServiceNotFoundExitCode:
		return true
	}

	return strings.Contains(exitError.Stderr, "Could not find") || strings.Contains(exitError.Stderr, "No such process")
}

// ExecRunner 用 os/exec 执行命令。
type ExecRunner struct{}

// Run 执行命令并返回标准输出，失败时错误包含 stderr 摘要。
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, args...)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	err := command.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}

	stderrSummary := summarizeStderr(stderr.String())

	var processExitError *exec.ExitError
	if errors.As(err, &processExitError) {
		return stdout.Bytes(), &ExitError{Name: name, ExitCode: processExitError.ExitCode(), Stderr: stderrSummary}
	}

	return stdout.Bytes(), fmt.Errorf("执行命令 %s 失败: %s: %w", name, stderrSummary, err)
}

// summarizeStderr 去除首尾空白并截取前 maxStderrSummaryLength 字节。
func summarizeStderr(stderr string) string {
	trimmed := strings.TrimSpace(stderr)
	if len(trimmed) > maxStderrSummaryLength {
		return strings.ToValidUTF8(trimmed[:maxStderrSummaryLength], "")
	}

	return trimmed
}
