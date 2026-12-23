// 外部命令执行接口及其 exec 实现，供平台安装器调用系统命令
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// maxOutputSummaryLength 是错误信息中保留的命令输出最大字节数。
const maxOutputSummaryLength = 256

// CommandRunner 执行外部命令并返回合并后的输出，测试时用假实现替换。
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (output []byte, err error)
}

// ExecRunner 用 os/exec 执行命令。
type ExecRunner struct{}

// Run 执行命令并返回标准输出与标准错误，失败时错误带输出摘要。
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return output, fmt.Errorf("命令 %s 失败，输出摘要 %q: %w", name, summarizeOutput(output), err)
	}

	return output, nil
}

// summarizeOutput 截取命令输出的前若干字节，避免错误信息过长。
func summarizeOutput(output []byte) string {
	summary := strings.TrimSpace(string(output))
	if len(summary) > maxOutputSummaryLength {
		summary = strings.ToValidUTF8(summary[:maxOutputSummaryLength], "")
	}

	return summary
}
