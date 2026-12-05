// 生成控制端展示给用户的 4 位数字配对 PIN
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package connection

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// pinUpperBound 是 PIN 的取值上限（不含），对应 0000 到 9999。
const pinUpperBound = 10000

// generatePin 用密码学随机数生成补零到 4 位的数字 PIN。
func generatePin() (string, error) {
	number, err := rand.Int(rand.Reader, big.NewInt(pinUpperBound))

	if err != nil {
		return "", fmt.Errorf("生成配对 PIN 失败: %w", err)
	}

	return fmt.Sprintf("%04d", number.Int64()), nil
}
