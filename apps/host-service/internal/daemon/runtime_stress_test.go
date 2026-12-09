// 在随机回环端口为本机启停并发压测提供真实认证与文件保存
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
)

func TestRuntimeLifecycleStressFixture(t *testing.T) {
	directory := os.Getenv("DESKLINK_RUNTIME_STRESS_DIR")
	if directory == "" {
		t.Skip("未配置后台启停压测目录")
	}

	controller := newTestRuntimeController(directory, localapi.RuntimeRunning)
	control, err := startRuntimeControlServer(controller)
	require.NoError(t, err)
	defer func() { require.NoError(t, control.stop(context.Background())) }()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	<-ctx.Done()
}
