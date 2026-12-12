// 开机自启开关与登录项注册一致性的回归测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package presence

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
)

// newLaunchAgentPresence 创建使用临时主目录 LaunchAgent 注册器的 Presence，返回设置源与注册器。
func newLaunchAgentPresence(t *testing.T, current settings.Settings) (*Presence, *fakeSettingsSource, LaunchAgentRegistrar) {
	t.Helper()

	registrar := LaunchAgentRegistrar{HomeDir: t.TempDir()}
	source := &fakeSettingsSource{current: current}
	presence, err := NewPresence(Options{
		Sessions:       &fakeSessionSource{},
		Ender:          &fakeEnder{},
		Settings:       source,
		BannerFactory:  &fakeBannerFactory{area: ScreenArea{Width: 1920, Height: 1080}},
		TrayView:       &fakeTrayView{},
		MainWindow:     &fakeMainWindow{},
		Quit:           func() {},
		LoginItem:      registrar,
		ExecutablePath: testExecutablePath,
		Version:        "1.0.0",
		Logger:         newDiscardLogger(),
	})
	require.NoError(t, err)

	return presence, source, registrar
}

func TestRegressionStartDoesNotRegisterLoginItemWhenAutostartDisabled(t *testing.T) {
	presence, _, registrar := newLaunchAgentPresence(t, settings.Settings{IsCloseToTray: true})

	presence.Start()

	assert.NoFileExists(t, GetLaunchAgentPath(registrar.HomeDir))
}

func TestRegressionStartRemovesExistingLoginItemWhenAutostartDisabled(t *testing.T) {
	presence, _, registrar := newLaunchAgentPresence(t, settings.Settings{IsCloseToTray: true})
	require.NoError(t, registrar.Register(testExecutablePath))
	require.FileExists(t, GetLaunchAgentPath(registrar.HomeDir))

	presence.Start()

	assert.NoFileExists(t, GetLaunchAgentPath(registrar.HomeDir))
}

func TestRegressionAutostartToggleRegistersAndRemovesLoginItem(t *testing.T) {
	presence, source, registrar := newLaunchAgentPresence(t, settings.Settings{IsCloseToTray: true, IsLaunchAtLogin: true})

	presence.Start()
	require.FileExists(t, GetLaunchAgentPath(registrar.HomeDir))

	source.save(settings.Settings{IsCloseToTray: true})
	assert.NoFileExists(t, GetLaunchAgentPath(registrar.HomeDir))

	source.save(settings.Settings{IsCloseToTray: true, IsLaunchAtLogin: true})
	assert.FileExists(t, GetLaunchAgentPath(registrar.HomeDir))
}

func TestRegressionLoginStartAlwaysHidesMainWindow(t *testing.T) {
	assert.False(t, ShouldShowMainWindow(true))
}
