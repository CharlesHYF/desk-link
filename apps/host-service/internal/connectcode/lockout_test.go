// 输错锁定、累计锁定、锁定强制刷新与已过期验证码提示的测试，使用可注入时钟
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
)

// failTimes 用错误验证码连续核验 count 次。
func failTimes(t *testing.T, manager *Manager, count int) {
	t.Helper()

	for range count {
		require.ErrorIs(t, verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil), remoteapi.ErrCredentialRejected)
	}
}

// succeedOnce 用当前验证码核验一次并要求通过。
func succeedOnce(t *testing.T, manager *Manager) {
	t.Helper()

	require.NoError(t, verifyWith(manager, context.Background(), methodCode, manager.GetInfo().TemporaryCode, sourceAddress, nil))
}

func TestFiveConsecutiveFailuresLockFiveMinutesAndRefreshCode(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))
	codeBefore := manager.GetInfo().TemporaryCode

	failTimes(t, manager, 4)
	assert.Equal(t, codeBefore, manager.GetInfo().TemporaryCode, "未锁定时输错不刷新验证码")

	err := verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
	assert.Equal(t, "尝试次数过多，请 5 分钟后再试", err.Error())
	assert.NotEqual(t, codeBefore, manager.GetInfo().TemporaryCode, "锁定时强制刷新验证码")

	_, err = manager.CreateChallenge(sourceAddress, testClientID)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked, "锁定期间不发放质询")

	clock.Advance(consecutiveLockPeriod)
	succeedOnce(t, manager)
}

func TestTenCumulativeFailuresLockThirtyMinutes(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))

	failTimes(t, manager, 4)
	succeedOnce(t, manager)
	failTimes(t, manager, 4)
	succeedOnce(t, manager)

	err := verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
	assert.Contains(t, err.Error(), "还可以再试 1 次", "剩余次数取连续与累计中较小的一个")

	codeBefore := manager.GetInfo().TemporaryCode
	err = verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
	assert.Equal(t, "尝试次数过多，请 30 分钟后再试", err.Error())
	assert.NotEqual(t, codeBefore, manager.GetInfo().TemporaryCode)

	clock.Advance(totalLockPeriod - time.Second)
	err = verifyWith(manager, context.Background(), methodCode, manager.GetInfo().TemporaryCode, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)

	clock.Advance(time.Second)
	succeedOnce(t, manager)

	err = verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil)
	assert.Contains(t, err.Error(), "还可以再试 4 次", "30 分钟锁定结束后累计次数重新计算")
}

func TestCumulativeFailuresOutsideWindowAreNotCounted(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))

	failTimes(t, manager, 4)
	succeedOnce(t, manager)
	clock.Advance(totalFailWindow)
	failTimes(t, manager, 4)
	succeedOnce(t, manager)

	err := verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
	assert.Contains(t, err.Error(), "还可以再试 4 次")
}

func TestRetiredCodeReportsExpiredWithoutCountingFailure(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))
	oldCode := manager.GetInfo().TemporaryCode
	_, err := manager.RefreshCode()
	require.NoError(t, err)

	for range maxConsecutiveFailures + 1 {
		err = verifyWith(manager, context.Background(), methodCode, oldCode, sourceAddress, nil)
		require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
		assert.Equal(t, "验证码已过期，请向对方索取新的验证码", err.Error())
	}

	err = verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil)
	assert.Contains(t, err.Error(), "还可以再试 4 次", "已过期验证码不计入输错")

	clock.Advance(retiredCodePeriod)
	err = verifyWith(manager, context.Background(), methodCode, oldCode, sourceAddress, nil)
	assert.Contains(t, err.Error(), "验证码错误", "超过 10 分钟的旧验证码按输错处理")
}

func TestOnlyLatestThreeRetiredCodesAreKept(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))
	codes := []string{manager.GetInfo().TemporaryCode}

	for range maxRetiredCodes {
		code, err := manager.RefreshCode()
		require.NoError(t, err)

		codes = append(codes, code)
	}

	_, err := manager.RefreshCode()
	require.NoError(t, err)

	err = verifyWith(manager, context.Background(), methodCode, codes[0], sourceAddress, nil)
	assert.Contains(t, err.Error(), "验证码错误")

	for _, retired := range codes[1:] {
		err = verifyWith(manager, context.Background(), methodCode, retired, sourceAddress, nil)
		assert.Contains(t, err.Error(), "已过期")
	}
}
