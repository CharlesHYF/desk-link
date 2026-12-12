// 验证 Moonlight 日志出现配对阶段失败时 DeskLink 立即判定配对失败
// 创建日期：2026-12-12
// 修改日期：2026-12-13

package moonlight

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// emptyCertificateSettings 是 Moonlight 添加主机后、配对完成前保存的主机条目，srvcert 为空 PEM 模板。
const emptyCertificateSettings = "[hosts]\n1\\hostname=DeskLink\n1\\srvcert=@ByteArray(-----BEGIN CERTIFICATE-----\\n-----END CERTIFICATE-----\\n)\n1\\uuid=" + testServerUUID + "\nsize=1\n"

// stageFiveFailureLog 是 Moonlight 6.2.0 第 5 阶段 HTTPS pairchallenge 失败时写入的日志。
const stageFiveFailureLog = "00:00:01 - Qt Info: Pairing with server generation: 7\n00:00:02 - Qt Critical: Failed pairing at stage #5\n"

func TestPairReportsFailureWhenMoonlightLogsStageFiveFailure(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)
	t.Setenv(helperLogEnv, stageFiveFailureLog)
	t.Setenv(helperHangEnv, "1")
	t.Setenv(helperSettingsPathEnv, filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS)))
	t.Setenv(helperSettingsContentEnv, emptyCertificateSettings)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	startedAt := time.Now()
	err := launcher.Pair(ctx, address, "4821")

	require.ErrorIs(t, err, ErrPairFailed, "Moonlight 停在配对失败对话框时应立即判定失败，不等到配对期限")
	assert.Less(t, time.Since(startedAt), 2*time.Second)
	assert.NotContains(t, err.Error(), "4821", "错误信息不能出现 PIN")
}

func TestPairReportsFailureWhenStageFiveFailedEvenIfCertificateSaved(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)
	t.Setenv(helperLogEnv, stageFiveFailureLog)
	setHelperSavesPairing(t, launcher, "300")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := launcher.Pair(ctx, address, "4821")

	require.ErrorIs(t, err, ErrPairFailed, "第 5 阶段失败时即使配置里出现有效证书也不能报告配对成功")
}

func TestPairReportsFailureWhenMoonlightExitsAfterSavingEmptyCertificate(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)
	t.Setenv(helperSettingsPathEnv, filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS)))
	t.Setenv(helperSettingsContentEnv, emptyCertificateSettings)

	err := launcher.Pair(context.Background(), address, "4821")

	require.ErrorIs(t, err, ErrPairFailed, "Moonlight 只保存空 PEM 模板后退出时必须判定配对失败")
}
