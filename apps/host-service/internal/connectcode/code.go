// 用安全随机数均匀生成 8 位临时验证码
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"crypto/rand"
	"fmt"
	"io"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
)

// codeRandomBatchSize 是每次读取的随机字节数，拒绝采样平均每 8 个字符只丢弃约 0.26 个字节。
const codeRandomBatchSize = 16

// generateVerificationCode 用 crypto/rand 生成临时验证码。
func generateVerificationCode() (string, error) {
	return generateVerificationCodeFrom(rand.Reader)
}

// generateVerificationCodeFrom 从 reader 逐字节拒绝采样生成验证码，只接受小于字符集大小整数倍的字节，避免取余偏差。
func generateVerificationCodeFrom(reader io.Reader) (string, error) {
	alphabetSize := len(authproof.CodeAlphabet)
	acceptLimit := 256 - 256%alphabetSize
	code := make([]byte, 0, authproof.CodeLength)
	buffer := make([]byte, codeRandomBatchSize)

	for len(code) < authproof.CodeLength {
		if _, err := io.ReadFull(reader, buffer); err != nil {
			return "", fmt.Errorf("生成临时验证码失败: %w", err)
		}

		for _, randomByte := range buffer {
			if int(randomByte) >= acceptLimit {
				continue
			}

			code = append(code, authproof.CodeAlphabet[int(randomByte)%alphabetSize])

			if len(code) == authproof.CodeLength {
				break
			}
		}
	}

	return string(code), nil
}
