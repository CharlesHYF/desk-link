// 桌面应用单实例配置的单元测试
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/presence"
	"github.com/CharlesHYF/desk-link/packages/core/updater"
)

// singleInstanceProbe 记录第一个实例收到第二次启动后安排的打开主窗口次数。
type singleInstanceProbe struct {
	openCount int
}

// schedule 立即执行任务，代替测试中不可用的主线程调度。
func (probe *singleInstanceProbe) schedule(task func()) {
	task()
}

// open 记录一次打开主窗口。
func (probe *singleInstanceProbe) open() {
	probe.openCount++
}

// buildProbeOptions 用探针组装单实例配置。
func buildProbeOptions(t *testing.T, launchArguments []string) (*application.SingleInstanceOptions, *singleInstanceProbe) {
	t.Helper()

	probe := &singleInstanceProbe{}

	return buildSingleInstanceOptions(launchArguments, probe.schedule, probe.open), probe
}

func TestSingleInstanceEnabledForNormalLaunch(t *testing.T) {
	options, _ := buildProbeOptions(t, nil)

	require.NotNil(t, options)
	assert.Equal(t, desktopInstanceID, options.UniqueID)
	assert.Equal(t, 0, options.ExitCode)
}

func TestSingleInstanceEnabledForBackgroundLaunch(t *testing.T) {
	options, _ := buildProbeOptions(t, []string{presence.BackgroundArg})

	require.NotNil(t, options)
}

func TestSingleInstanceDisabledForMaintenanceRelaunch(t *testing.T) {
	options, _ := buildProbeOptions(t, []string{updater.MaintenanceRelaunchArgument})

	assert.Nil(t, options)
}

func TestSecondInstanceOpensMainWindow(t *testing.T) {
	options, probe := buildProbeOptions(t, nil)
	require.NotNil(t, options)

	options.OnSecondInstanceLaunch(application.SecondInstanceData{Args: []string{`C:\Program Files\DeskLink\desklink.exe`}})

	assert.Equal(t, 1, probe.openCount)
}

func TestSecondInstanceFromLoginItemKeepsWindowHidden(t *testing.T) {
	options, probe := buildProbeOptions(t, nil)
	require.NotNil(t, options)

	options.OnSecondInstanceLaunch(application.SecondInstanceData{Args: []string{`C:\Program Files\DeskLink\desklink.exe`, presence.BackgroundArg}})

	assert.Equal(t, 0, probe.openCount)
}

func TestSecondInstanceIgnoresBackgroundArgAsProgramPath(t *testing.T) {
	options, probe := buildProbeOptions(t, nil)
	require.NotNil(t, options)

	options.OnSecondInstanceLaunch(application.SecondInstanceData{Args: []string{presence.BackgroundArg}})

	assert.Equal(t, 1, probe.openCount)
}
