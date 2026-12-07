// Sunshine 可执行文件名解析的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package macdeploy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// plutilCall 记录一次 plutil 调用。
type plutilCall struct {
	name string
	args []string
}

// plutilRunner 返回预设的 plutil 输出或错误，并记录调用。
type plutilRunner struct {
	output []byte
	err    error
	calls  []plutilCall
}

// Run 实现 CommandRunner。
func (runner *plutilRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	runner.calls = append(runner.calls, plutilCall{name: name, args: args})

	return runner.output, runner.err
}

// writeSunshineExecutables 在临时 Sunshine.app 内创建指定名称的可执行文件并返回应用包路径。
func writeSunshineExecutables(t *testing.T, executableNames ...string) string {
	t.Helper()

	appBundle := filepath.Join(t.TempDir(), "Sunshine.app")
	macosDir := filepath.Join(appBundle, "Contents", "MacOS")
	require.NoError(t, os.MkdirAll(macosDir, 0o755))

	for _, executableName := range executableNames {
		require.NoError(t, os.WriteFile(filepath.Join(macosDir, executableName), []byte("x"), 0o755))
	}

	return appBundle
}

func TestResolveSunshineExecutableReturnsDefaultNameWithoutReadingPlist(t *testing.T) {
	appBundle := writeSunshineExecutables(t, SunshineExecutableName, "Other")
	runner := &plutilRunner{}

	executableName, err := ResolveSunshineExecutable(context.Background(), runner, appBundle)

	require.NoError(t, err)
	assert.Equal(t, SunshineExecutableName, executableName)
	assert.Empty(t, runner.calls)
}

func TestResolveSunshineExecutableFallsBackToBundleExecutable(t *testing.T) {
	appBundle := writeSunshineExecutables(t, "SunshineApp")
	runner := &plutilRunner{output: []byte("SunshineApp\n")}

	executableName, err := ResolveSunshineExecutable(context.Background(), runner, appBundle)

	require.NoError(t, err)
	assert.Equal(t, "SunshineApp", executableName)
	require.Len(t, runner.calls, 1)
	assert.Equal(t, "plutil", runner.calls[0].name)
	assert.Equal(t, []string{"-extract", "CFBundleExecutable", "raw", "-o", "-", filepath.Join(appBundle, "Contents", "Info.plist")}, runner.calls[0].args)
}

func TestResolveSunshineExecutableRejectsInvalidBundleExecutable(t *testing.T) {
	testCases := []struct {
		name         string
		plutilOutput string
	}{
		{name: "空名称", plutilOutput: "\n"},
		{name: "当前目录", plutilOutput: ".\n"},
		{name: "上级目录", plutilOutput: "..\n"},
		{name: "含路径分隔符", plutilOutput: "../evil\n"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			appBundle := writeSunshineExecutables(t, "SunshineApp")

			_, err := ResolveSunshineExecutable(context.Background(), &plutilRunner{output: []byte(testCase.plutilOutput)}, appBundle)

			require.ErrorIs(t, err, ErrSunshineExecutableMissing)
		})
	}
}

func TestResolveSunshineExecutableFailsWhenResolvedFileIsMissing(t *testing.T) {
	appBundle := writeSunshineExecutables(t, "SunshineApp")

	_, err := ResolveSunshineExecutable(context.Background(), &plutilRunner{output: []byte("Missing\n")}, appBundle)

	require.ErrorIs(t, err, ErrSunshineExecutableMissing)
	assert.Contains(t, err.Error(), "Missing")
}

func TestResolveSunshineExecutableFailsWhenResolvedPathIsDirectory(t *testing.T) {
	appBundle := writeSunshineExecutables(t)
	require.NoError(t, os.MkdirAll(filepath.Join(appBundle, "Contents", "MacOS", "SunshineApp"), 0o755))

	_, err := ResolveSunshineExecutable(context.Background(), &plutilRunner{output: []byte("SunshineApp\n")}, appBundle)

	require.ErrorIs(t, err, ErrSunshineExecutableMissing)
}

func TestResolveSunshineExecutableFailsWhenPlutilFails(t *testing.T) {
	appBundle := writeSunshineExecutables(t, "SunshineApp")
	plutilErr := errors.New("plutil 退出码 1")

	_, err := ResolveSunshineExecutable(context.Background(), &plutilRunner{err: plutilErr}, appBundle)

	require.ErrorIs(t, err, ErrSunshineExecutableMissing)
	require.ErrorIs(t, err, plutilErr)
}
