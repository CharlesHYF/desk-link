// 临时验证码生成的字符集、长度、均匀分布与随机源失败测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
)

// codeSampleCount 是分布测试的验证码个数，共 8 万个字符。
const codeSampleCount = 10000

// failingReader 读取时总是返回错误。
type failingReader struct{}

func (failingReader) Read(_ []byte) (int, error) {
	return 0, errors.New("随机源不可用")
}

func TestVerificationCodeUsesAlphabetAndLength(t *testing.T) {
	for range 1000 {
		code, err := generateVerificationCode()
		require.NoError(t, err)
		require.Len(t, code, authproof.CodeLength)

		for _, character := range code {
			require.True(t, strings.ContainsRune(authproof.CodeAlphabet, character), code)
		}
	}
}

func TestVerificationCodeAlphabetExcludesConfusingCharacters(t *testing.T) {
	for _, confusing := range "01ILO" {
		assert.False(t, strings.ContainsRune(authproof.CodeAlphabet, confusing), string(confusing))
	}

	assert.Len(t, authproof.CodeAlphabet, 31)
}

func TestVerificationCodeCharactersAreUniformlyDistributed(t *testing.T) {
	counts := make(map[rune]int)

	for range codeSampleCount {
		code, err := generateVerificationCode()
		require.NoError(t, err)

		for _, character := range code {
			counts[character]++
		}
	}

	total := float64(codeSampleCount * authproof.CodeLength)
	expected := total / float64(len(authproof.CodeAlphabet))
	chiSquare := 0.0

	for _, character := range authproof.CodeAlphabet {
		difference := float64(counts[character]) - expected
		chiSquare += difference * difference / expected
	}

	// 自由度 30 时卡方分布 0.999 分位约为 59.7，超出说明分布明显不均匀
	assert.Less(t, chiSquare, 59.7, "卡方值 %.2f", chiSquare)
	assert.Len(t, counts, len(authproof.CodeAlphabet))
}

func TestVerificationCodeRejectsBiasedBytes(t *testing.T) {
	// 248 到 255 会被丢弃，之后的 0 到 7 依次对应字符集前 8 个字符
	source := append(bytes.Repeat([]byte{255}, 8), []byte{0, 1, 2, 3, 4, 5, 6, 7}...)
	source = append(source, bytes.Repeat([]byte{248}, 16)...)

	code, err := generateVerificationCodeFrom(bytes.NewReader(source))

	require.NoError(t, err)
	assert.Equal(t, authproof.CodeAlphabet[:8], code)
}

func TestVerificationCodeReturnsErrorWhenRandomSourceFails(t *testing.T) {
	_, err := generateVerificationCodeFrom(failingReader{})

	require.Error(t, err)
}
