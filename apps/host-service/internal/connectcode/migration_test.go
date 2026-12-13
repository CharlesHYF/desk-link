// 旧版设置文件迁移与验证方式切换规则的测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// writeLegacySettings 写入旧版 connect-code.json，passwordHash 为空表示没有固定密码。
func writeLegacySettings(t *testing.T, passwordHash string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), SettingsFileName)
	content := `{"password_hash":"` + passwordHash + `","is_confirm_disabled":true,"is_lan_connect_disabled":false}`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func TestLegacySettingsWithPasswordMigrateToAnyMode(t *testing.T) {
	passwordHash, err := hashPassword(validPassword)
	require.NoError(t, err)
	path := writeLegacySettings(t, passwordHash)

	manager, _ := newTestManager(t, Options{SettingsPath: path})

	info := manager.GetInfo()
	assert.True(t, info.HasFixedPassword)
	assert.Equal(t, modeAny, info.VerificationMode)
	require.NoError(t, verifyWith(manager, context.Background(), methodPassword, validPassword, sourceAddress, nil), "覆盖安装后原固定密码继续有效")
	require.NoError(t, verifyWith(manager, context.Background(), methodCode, info.TemporaryCode, sourceAddress, nil))

	require.NoError(t, manager.SetConfirmRequired(false))
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(content), `"verification_mode":"any"`, "下一次保存写入迁移后的验证方式")
}

func TestLegacySettingsWithoutPasswordMigrateToTemporaryCodeMode(t *testing.T) {
	path := writeLegacySettings(t, "")

	manager, _ := newTestManager(t, Options{SettingsPath: path})

	assert.False(t, manager.GetInfo().HasFixedPassword)
	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, manager.GetInfo().VerificationMode)
}

func TestStoredPasswordModeWithoutPasswordFallsBackToTemporaryCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	require.NoError(t, os.WriteFile(path, []byte(`{"password_hash":"","verification_mode":"fixed_password"}`), 0o600))

	manager, _ := newTestManager(t, Options{SettingsPath: path})

	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, manager.GetInfo().VerificationMode)
}

func TestDefaultModeIsTemporaryCodeAndSettingPasswordKeepsMode(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	temporaryMode := desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE

	assert.Equal(t, temporaryMode, manager.GetInfo().VerificationMode)
	require.NoError(t, manager.SetFixedPassword(validPassword))
	assert.Equal(t, temporaryMode, manager.GetInfo().VerificationMode)
}

func TestPasswordModesRequireFixedPassword(t *testing.T) {
	manager, _ := newTestManager(t, Options{})

	require.ErrorIs(t, manager.SetVerificationMode(desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD), ErrPasswordRequired)
	require.ErrorIs(t, manager.SetVerificationMode(modeAny), ErrPasswordRequired)
	require.ErrorIs(t, manager.SetVerificationMode(desklinkv1.VerificationMode_VERIFICATION_MODE_UNSPECIFIED), ErrInvalidVerificationMode)
	require.NoError(t, manager.SetVerificationMode(desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE))
}

func TestClearingPasswordRevertsModeToTemporaryCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, manager.SetVerificationMode(desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD))

	require.NoError(t, manager.ClearFixedPassword())

	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, manager.GetInfo().VerificationMode)

	restarted, _ := newTestManager(t, Options{SettingsPath: path})
	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, restarted.GetInfo().VerificationMode)
}

func TestVerificationModeSaveFailureKeepsPreviousMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Mkdir(path, 0o700))

	require.Error(t, manager.SetVerificationMode(modeAny))
	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, manager.GetInfo().VerificationMode)
}
