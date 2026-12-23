// 校验版本号默认值与链接参数注入
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const versionPackagePath = "github.com/CharlesHYF/desk-link/packages/core/version"

func TestGetReturnsDevDefault(t *testing.T) {
	assert.Equal(t, "0.0.0-dev", Get())
}

func TestGetReturnsInjectedVersion(t *testing.T) {
	programDir := t.TempDir()
	programFile := filepath.Join(programDir, "main.go")
	programSource := "package main\n\nimport (\n\t\"fmt\"\n\n\t\"" + versionPackagePath + "\"\n)\n\nfunc main() {\n\tfmt.Print(version.Get())\n}\n"
	require.NoError(t, os.WriteFile(programFile, []byte(programSource), 0o644))

	binaryName := "versionprobe"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	binaryFile := filepath.Join(programDir, binaryName)
	build := exec.Command("go", "build", "-ldflags", "-X "+versionPackagePath+".Version=9.8.7-test", "-o", binaryFile, programFile)
	buildOutput, err := build.CombinedOutput()
	require.NoError(t, err, string(buildOutput))

	runOutput, err := exec.Command(binaryFile).Output()
	require.NoError(t, err)
	assert.Equal(t, "9.8.7-test", strings.TrimSpace(string(runOutput)))
}
