// 执行 verify.yml 中提权核验步骤的脚本，确认按进程完整性级别而不是 net session 判定管理员身份
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package ciworkflow

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const elevationStepName = "核验 Windows 运行身份已提权"

const (
	mediumIntegrityGroups = "Mandatory Label\\Medium Mandatory Level  Label  S-1-16-8192\n"
	highIntegrityGroups   = "Mandatory Label\\High Mandatory Level    Label  S-1-16-12288\n"
	systemIntegrityGroups = "Mandatory Label\\System Mandatory Level  Label  S-1-16-16384\n"
)

type stepsWorkflowFile struct {
	Jobs map[string]struct {
		Steps []struct {
			Name string `yaml:"name"`
			Run  string `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// readElevationScript 读取 build job 中提权核验步骤的 run 脚本。
func readElevationScript(t *testing.T) string {
	t.Helper()

	content, err := os.ReadFile(filepath.FromSlash(workflowRelativePath))
	require.NoError(t, err)

	var workflow stepsWorkflowFile
	require.NoError(t, yaml.Unmarshal(content, &workflow))

	for _, step := range workflow.Jobs["build"].Steps {
		if step.Name == elevationStepName {
			return step.Run
		}
	}

	require.Fail(t, "build job 中没有找到提权核验步骤")

	return ""
}

// runElevationScript 用假的 System32/whoami.exe 与总是失败的 net 执行脚本，返回退出是否成功与输出。
func runElevationScript(t *testing.T, whoamiBody string) (bool, string) {
	t.Helper()

	systemRoot := t.TempDir()
	binDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(systemRoot, "System32"), 0o755))

	whoamiScript := "#!/bin/sh\n[ \"$1\" = \"/groups\" ] || exit 64\n" + whoamiBody
	require.NoError(t, os.WriteFile(filepath.Join(systemRoot, "System32", "whoami.exe"), []byte(whoamiScript), 0o755))

	// 模拟 Server 服务未启动：net session 即使已提权也返回 2
	netScript := "#!/bin/sh\necho 'System error 2114 has occurred.' >&2\nexit 2\n"
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "net"), []byte(netScript), 0o755))

	command := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", readElevationScript(t))
	command.Env = []string{
		"PATH=" + binDir + ":/usr/bin:/bin",
		"SYSTEMROOT=" + systemRoot,
	}

	output, err := command.CombinedOutput()

	return err == nil, string(output)
}

func TestElevationStepPassesForHighIntegrityEvenIfServerServiceStopped(t *testing.T) {
	isPassed, output := runElevationScript(t, "printf '%s' '"+highIntegrityGroups+"'\n")

	assert.True(t, isPassed, output)
}

func TestElevationStepPassesForSystemIntegrity(t *testing.T) {
	isPassed, output := runElevationScript(t, "printf '%s' '"+systemIntegrityGroups+"'\n")

	assert.True(t, isPassed, output)
}

func TestElevationStepFailsForMediumIntegrity(t *testing.T) {
	isPassed, output := runElevationScript(t, "printf '%s' '"+mediumIntegrityGroups+"'\n")

	assert.False(t, isPassed, output)
	assert.Contains(t, output, "[NG]")
}

func TestElevationStepFailsWhenWhoamiFails(t *testing.T) {
	isPassed, output := runElevationScript(t, "echo 'boom' >&2\nexit 1\n")

	assert.False(t, isPassed, output)
	assert.Contains(t, output, "[NG]")
}

func TestElevationStepDoesNotDependOnNetSession(t *testing.T) {
	script := readElevationScript(t)

	assert.False(t, strings.Contains(script, "net session"), "net session 依赖 Server 服务，服务未启动时已提权也会失败")
}
