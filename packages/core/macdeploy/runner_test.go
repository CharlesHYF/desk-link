//go:build !windows

// 校验 launchctl 服务未加载错误的判定规则
// 创建日期：2026-12-06
// 修改日期：2026-12-07

package macdeploy

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsServiceNotLoaded(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "退出码 3", err: &ExitError{ExitCode: 3}, expected: true},
		{name: "退出码 5 且 stderr 为空", err: &ExitError{ExitCode: 5}, expected: true},
		{name: "退出码 113", err: &ExitError{ExitCode: 113}, expected: true},
		{name: "stderr 含 Could not find", err: &ExitError{ExitCode: 1, Stderr: "Could not find service"}, expected: true},
		{name: "stderr 含 No such process", err: &ExitError{ExitCode: 1, Stderr: "No such process"}, expected: true},
		{name: "被包装的退出码 5", err: fmt.Errorf("外层: %w", &ExitError{ExitCode: 5}), expected: true},
		{name: "其他退出码与无关 stderr", err: &ExitError{ExitCode: 1, Stderr: "Operation not permitted"}, expected: false},
		{name: "非退出错误", err: errors.New("启动命令失败"), expected: false},
		{name: "空错误", err: nil, expected: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, IsServiceNotLoaded(testCase.err))
		})
	}
}
