// Windows 安装事务的后台激活触发器测试
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package setup

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys/winsysfake"
)

func TestRunRegistersActivationForCoreOnly(t *testing.T) {
	env := newTestEnvironment(t)

	_, err := env.install(newVersionOnePayload(), false)
	require.NoError(t, err)

	assert.Contains(t, env.fake.Calls(), winsysfake.MethodServiceEnableActivation+" "+layout.ServiceCoreName)
	assert.NotContains(t, env.fake.Calls(), winsysfake.MethodServiceEnableActivation+" "+layout.ServiceSunshineName)
}

func TestRunRollsBackWhenCoreActivationRegistrationFails(t *testing.T) {
	env := newTestEnvironment(t)
	expected := errors.New("注册后台激活触发器失败")
	env.fake.SetError(winsysfake.MethodServiceEnableActivation, layout.ServiceCoreName, expected)

	_, err := env.install(newVersionOnePayload(), false)
	require.ErrorIs(t, err, expected)

	assert.False(t, env.fake.HasService(layout.ServiceCoreName))
	assert.False(t, env.fake.HasService(layout.ServiceSunshineName))
}

func TestRunUpgradeRollbackPreservesPriorActivation(t *testing.T) {
	for _, hasPriorActivation := range []bool{true, false} {
		testName := "新增触发器"
		if hasPriorActivation {
			testName = "已有触发器"
		}

		t.Run(testName, func(t *testing.T) {
			env := newTestEnvironment(t)
			installVersionOne(t, env)
			if !hasPriorActivation {
				require.NoError(t, env.deps.Services.DisableRuntimeActivation(layout.ServiceCoreName))
			}

			env.fake.ResetCalls()
			expected := errors.New("注册服务后写入卸载项失败")
			env.fake.SetError(winsysfake.MethodRegistryWrite, layout.UninstallKeyName, expected)

			_, err := env.install(newVersionTwoPayload(), false)
			require.ErrorIs(t, err, expected)

			assert.Contains(t, env.fake.Calls(), winsysfake.MethodServiceEnableActivation+" "+layout.ServiceCoreName)
			hasAdded, err := env.deps.Services.EnableRuntimeActivation(layout.ServiceCoreName)
			require.NoError(t, err)
			assert.Equal(t, !hasPriorActivation, hasAdded)
		})
	}
}
