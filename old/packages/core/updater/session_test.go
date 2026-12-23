// 校验会话计数与组合探测
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionCounterTracksBeginAndEnd(t *testing.T) {
	counter := &SessionCounter{}

	isActive, err := counter.HasActiveSession(context.Background())
	require.NoError(t, err)
	assert.False(t, isActive)

	endFirst := counter.Begin()
	endSecond := counter.Begin()

	isActive, _ = counter.HasActiveSession(context.Background())
	assert.True(t, isActive)

	endFirst()
	endFirst()

	isActive, _ = counter.HasActiveSession(context.Background())
	assert.True(t, isActive, "重复结束同一个会话不能抵消另一个会话")

	endSecond()

	isActive, _ = counter.HasActiveSession(context.Background())
	assert.False(t, isActive)
}

func TestAnyProbeReportsActiveWhenAnyProbeIsActive(t *testing.T) {
	inactive := SessionProbeFunc(func(context.Context) (bool, error) { return false, nil })
	active := SessionProbeFunc(func(context.Context) (bool, error) { return true, nil })
	broken := SessionProbeFunc(func(context.Context) (bool, error) { return false, errors.New("不可达") })

	isActive, err := AnyProbe{inactive, active}.HasActiveSession(context.Background())
	require.NoError(t, err)
	assert.True(t, isActive)

	isActive, err = AnyProbe{broken, active}.HasActiveSession(context.Background())
	require.NoError(t, err)
	assert.True(t, isActive, "一个探测出错不影响另一个报告有会话")

	isActive, err = AnyProbe{inactive, broken}.HasActiveSession(context.Background())
	require.NoError(t, err)
	assert.False(t, isActive)

	_, err = AnyProbe{broken, broken}.HasActiveSession(context.Background())
	assert.Error(t, err, "全部出错才返回错误")

	isActive, err = AnyProbe{}.HasActiveSession(context.Background())
	require.NoError(t, err)
	assert.False(t, isActive)
}
