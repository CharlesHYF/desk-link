// 传输限额常量与剪贴板大小校验的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package transferlimit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestValidateClipboardSize(t *testing.T) {
	textType := desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT
	pngType := desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG

	testCases := []struct {
		name        string
		contentType desklinkv1.ClipboardContentType
		size        int
		expectedErr error
	}{
		{"文本空内容通过", textType, 0, nil},
		{"文本恰好 1 MiB 通过", textType, 1 << 20, nil},
		{"文本超过 1 MiB 一字节拒绝", textType, 1<<20 + 1, ErrClipboardTooLarge},
		{"PNG 恰好 16 MiB 通过", pngType, 16 << 20, nil},
		{"PNG 超过 16 MiB 一字节拒绝", pngType, 16<<20 + 1, ErrClipboardTooLarge},
		{"文本大小不能套用 PNG 上限", textType, 2 << 20, ErrClipboardTooLarge},
		{"未指定类型返回不支持", desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_UNSPECIFIED, 1, ErrClipboardTypeUnsupported},
		{"未知类型返回不支持", desklinkv1.ClipboardContentType(99), 1, ErrClipboardTypeUnsupported},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := ValidateClipboardSize(testCase.contentType, testCase.size)

			assert.ErrorIs(t, err, testCase.expectedErr)
		})
	}
}

func TestConstantsMatchSpecification(t *testing.T) {
	assert.Equal(t, 1048576, MaxClipboardTextBytes)
	assert.Equal(t, 16777216, MaxClipboardPNGBytes)
	assert.Equal(t, 1000, MaxFilesPerTransfer)
	assert.Equal(t, 262144, FileChunkBytes)
	assert.Equal(t, 16*1024*1024+64*1024, ClipboardReadMaxBytes)
	assert.Equal(t, 1048576, FileReadMaxBytes)
	assert.Equal(t, int64(300e6), int64(ClipboardDebounce))
	assert.Equal(t, int64(100e6), int64(ClipboardPollInterval))
	assert.Greater(t, FileReadMaxBytes, FileChunkBytes)
}
