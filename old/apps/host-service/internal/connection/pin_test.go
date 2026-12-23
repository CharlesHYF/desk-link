// 配对 PIN 生成的位数与字符范围测试
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package connection

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGeneratePinAlwaysReturnsFourDigits(t *testing.T) {
	distinctPins := make(map[string]bool)

	for range 5000 {
		pin, err := generatePin()

		require.NoError(t, err)
		require.Regexp(t, fourDigitPattern, pin)

		distinctPins[pin] = true
	}

	require.Greater(t, len(distinctPins), 1000, "PIN 应随机分布而不是固定值")
}
