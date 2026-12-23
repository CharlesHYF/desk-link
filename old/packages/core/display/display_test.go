// 显示器查询入口的跨平台单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"context"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListReturnsContextErrorWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	displays, err := List(ctx)

	assert.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, displays)
}

func TestListReturnsUnsupportedOnOtherSystems(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("仅 Windows 与 macOS 之外的系统返回 ErrUnsupported")
	}

	displays, err := List(context.Background())

	assert.ErrorIs(t, err, ErrUnsupported)
	assert.Nil(t, displays)
}

func TestSortDisplaysPutsPrimaryFirstThenByID(t *testing.T) {
	displays := []Display{
		{ID: "3"},
		{ID: "2", IsPrimary: true},
		{ID: "1"},
	}

	sortDisplays(displays)

	require.Len(t, displays, 3)
	assert.Equal(t, "2", displays[0].ID)
	assert.Equal(t, "1", displays[1].ID)
	assert.Equal(t, "3", displays[2].ID)
}
