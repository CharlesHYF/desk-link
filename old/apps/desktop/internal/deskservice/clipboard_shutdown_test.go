// DeskService 退出时剪贴板本地流不阻塞 ServiceShutdown 的回归测试
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package deskservice

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestServiceShutdownReturnsWhileClipboardReceiveIsIdle(t *testing.T) {
	handler := &fakeTransferHandler{clipboardRequest: make(chan *desklinkv1.SyncClipboardRequest, 1)}

	startTransferServer(t, handler)

	emitter := &fakeEmitter{}
	service := NewDeskService(Options{
		Emitter:         emitter,
		Browser:         &fakeBrowser{},
		GOOS:            "darwin",
		ClipboardAccess: &fakeClipboardAccess{},
	})

	require.NoError(t, service.ServiceStartup(context.Background(), applicationServiceOptions()))
	emitter.waitForCount(t, EventClipboardState, 1)

	done := make(chan error, 1)

	go func() {
		done <- service.ServiceShutdown()
	}()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(testWait):
		t.Fatal("剪贴板流空闲 Receive 时 ServiceShutdown 未在限定时间内返回")
	}
}
