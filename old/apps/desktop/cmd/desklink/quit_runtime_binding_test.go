// 核对桌面后端的退出准备未列入 Wails 的业务方法
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package main

import (
	"reflect"
	"testing"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/update"
)

func TestNativeQuitActionIsOutsideBoundServices(t *testing.T) {
	for _, service := range []any{(*deskservice.DeskService)(nil), (*streaming.Service)(nil), (*update.Service)(nil)} {
		serviceType := reflect.TypeOf(service)
		if _, found := serviceType.MethodByName("PrepareQuit"); found {
			t.Errorf("%s 提供可由 Wails 绑定的退出准备方法", serviceType)
		}
	}
}
