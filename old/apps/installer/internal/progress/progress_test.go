// 步骤进度类型与步骤标题的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package progress

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestInstallStepsHaveChineseTitles(t *testing.T) {
	steps := InstallSteps()
	assert.Len(t, steps, 10)

	for _, stepID := range steps {
		title := TitleOf(stepID)

		assert.NotEqual(t, stepID, title, "安装步骤缺少标题: %s", stepID)
		assert.Regexp(t, `\p{Han}`, title, "安装步骤标题必须含中文: %s", stepID)
	}
}

func TestUninstallStepsHaveChineseTitles(t *testing.T) {
	steps := UninstallSteps()
	assert.Len(t, steps, 10)

	for _, stepID := range steps {
		title := TitleOf(stepID)

		assert.NotEqual(t, stepID, title, "卸载步骤缺少标题: %s", stepID)
		assert.Regexp(t, `\p{Han}`, title, "卸载步骤标题必须含中文: %s", stepID)
	}
}

func TestStepIDValues(t *testing.T) {
	assert.Equal(t, []string{
		"check-space", "stop-services", "stop-processes", "copy-files", "create-data-dir",
		"register-services", "add-firewall-rules", "write-uninstall-entry", "create-shortcuts", "start-services",
	}, InstallSteps())
	assert.Equal(t, []string{
		"stop-processes", "remove-service-sunshine", "remove-service-core", "remove-firewall-rules",
		"remove-virtual-display", "remove-program-files", "remove-shortcuts", "remove-uninstall-entry",
		"remove-webview-cache", "remove-data",
	}, UninstallSteps())
}

func TestStepIDsAreUniquePerFlow(t *testing.T) {
	for _, steps := range [][]string{InstallSteps(), UninstallSteps()} {
		seen := map[string]bool{}

		for _, stepID := range steps {
			assert.False(t, seen[stepID], "步骤 ID 重复: %s", stepID)
			seen[stepID] = true
		}
	}
}

func TestTitleOfUnknownStepReturnsID(t *testing.T) {
	assert.Equal(t, "unknown-step", TitleOf("unknown-step"))
}

func TestStepStateValues(t *testing.T) {
	assert.Equal(t, StepState("running"), StateRunning)
	assert.Equal(t, StepState("done"), StateDone)
	assert.Equal(t, StepState("failed"), StateFailed)
	assert.Equal(t, StepState("skipped"), StateSkipped)
	assert.Equal(t, StepState("rolled-back"), StateRolledBack)
}

func TestNoopDiscardsEvents(t *testing.T) {
	reporter := Noop()

	assert.NotNil(t, reporter)
	assert.NotPanics(t, func() {
		reporter(Progress{StepID: StepCopyFiles, State: StateRunning, Percent: 50})
	})
}
