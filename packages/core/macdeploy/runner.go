// 外部命令执行接口及其 exec 实现
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package macdeploy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// maxStderrSummaryLength 是错误信息中保留的 stderr 最大字节数。
const maxStderrSummaryLength = 256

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
