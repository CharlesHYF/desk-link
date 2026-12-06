// 校验 Windows 更新安装以静默模式运行安装器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commandCall 是假执行器记录的一次命令调用。
type commandCall struct {
	name string
	args []string
}

// fakeRunner 记录命令并按 handler 返回结果，handler 为空时一律成功。
type fakeRunner struct {
	calls   []commandCall
	handler func(call commandCall) ([]byte, error)
}

func (runner *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := commandCall{name: name, args: args}
	runner.calls = append(runner.calls, call)

	if runner.handler == nil {
		return nil, nil
	}

	return runner.handler(call)
}

func TestWindowsInstallerRunsSetupInSilentMode(t *testing.T) {
	runner := &fakeRunner{}
	installer := &WindowsInstaller{Runner: runner}

	err := installer.Install(context.Background(), `C:\cache\DeskLink-Setup-1.4.0-windows-x64.exe`, Release{})

	require.NoError(t, err)
	require.Len(t, runner.calls, 1)
	assert.Equal(t, `C:\cache\DeskLink-Setup-1.4.0-windows-x64.exe`, runner.calls[0].name)
	assert.Equal(t, []string{"--silent"}, runner.calls[0].args)
}

func TestWindowsInstallerReportsNonZeroExit(t *testing.T) {
	runner := &fakeRunner{handler: func(commandCall) ([]byte, error) {
		return nil, errors.New("exit status 1")
	}}
	installer := &WindowsInstaller{Runner: runner}

	err := installer.Install(context.Background(), "setup.exe", Release{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "运行安装器失败")
}
