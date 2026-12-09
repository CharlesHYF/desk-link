//go:build darwin && cgo

// 验证 macOS 覆盖部署等待旧 Sunshine 用户作业完成卸载
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package deploy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallWaitsForPreviousSunshineUserJobToUnload(t *testing.T) {
	fixture := newInstallFixture(t)
	layout := fixture.layout
	fixture.markDeployed(t)
	writeTestSunshine(t, fixture.appBundlePath)
	require.NoError(t, os.MkdirAll(filepath.Dir(layout.SunshineBinary()), 0o755))
	require.NoError(t, os.WriteFile(layout.SunshineBinary(), []byte("old Sunshine"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Dir(layout.SunshineAgentPlist()), 0o755))
	require.NoError(t, os.WriteFile(layout.SunshineAgentPlist(), []byte("old user agent"), 0o644))
	owner := macdeploy.ConsoleUser{
		UID: 501,
		GID: 20,
	}
	require.NoError(t, macdeploy.WriteInstallRecord(layout, macdeploy.InstallRecord{
		AppBundlePath:      "/Applications/DeskLink.app",
		Version:            "0.1.0-dev.1209",
		SunshineUser:       &owner,
		SunshineExecutable: macdeploy.SunshineExecutableName,
	}))

	const query = "/bin/launchctl print gui/501/com.desklink.sunshine"
	const bootout = "/bin/launchctl bootout gui/501/com.desklink.sunshine"
	loaded := []byte("path = " + layout.SunshineAgentPlist() + "\nprogram = " + layout.SunshineBinary())
	var queries, stops int
	fixture.runner.outputHandler = func(call string) []byte {
		if call == query {
			return loaded
		}

		return nil
	}
	fixture.runner.handler = func(call string) error {
		switch call {
		case bootout:
			stops++
		case query:
			queries++
			if queries > 2 {
				return &macdeploy.ExitError{
					Name:     "launchctl",
					ExitCode: 113,
					Stderr:   "Could not find service",
				}
			}
		}

		return nil
	}

	require.NoError(t, Install(t.Context(), fixture.options()))

	assert.Equal(t, 1, stops)
	assert.Equal(t, 3, queries)
	installed, err := os.ReadFile(layout.SunshineBinary())
	require.NoError(t, err)
	assert.Equal(t, "sunshine-binary", string(installed))
}
