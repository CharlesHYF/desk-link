//go:build !windows && (!darwin || !cgo)

// 验证无法核验旧 Sunshine 进程时卸载保留部署文件
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package cleanup

import (
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunPreservesDeploymentWhenLegacyProcessInspectionUnavailable(t *testing.T) {
	state := newLegacyDeployment(t)
	layout := state.layout
	runner := &fakeRunner{}
	setLegacySunshineAbsent(runner)

	report := Run(t.Context(), Options{
		Layout:    layout,
		Runner:    runner,
		UsersRoot: state.usersRoot,
	})

	require.ErrorIs(t, report.SunshineError, macdeploy.ErrNoConsoleUser)
	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemoveSunshine, report.FailedSteps[0].Step)
	assert.Equal(t, []string{pkillCommand, bootoutSunshineCommand, querySunshineCommand}, runner.commands)
	assert.FileExists(t, layout.SunshinePlist())
	assert.FileExists(t, layout.InstallRecordFile())
	assert.FileExists(t, layout.SunshineConfigFile())
	assert.FileExists(t, layout.CorePlist())
	assert.FileExists(t, layout.HelperBinary())
	assert.DirExists(t, layout.LogDir())
}
