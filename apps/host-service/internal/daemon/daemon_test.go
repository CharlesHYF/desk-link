// desk-link 后台服务运行主流程的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package daemon

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunStopsWhenContextCanceled(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, logger)
	}()

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后 Run 没有在 2 秒内退出")
	}

	assert.Contains(t, output.String(), "desk-link 服务已启动")
	assert.Contains(t, output.String(), "desk-link 服务已停止")
}
