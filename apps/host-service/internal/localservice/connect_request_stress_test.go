// 在隔离回环端口为确认请求核验压测提供真实接口与管理器
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localservice

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

func TestConnectRequestVerificationStressServer(t *testing.T) {
	stressDirectory := os.Getenv("DESKLINK_CONFIRM_VERIFY_STRESS_DIR")
	if stressDirectory == "" {
		t.Skip("未设置确认请求核验压测目录")
	}

	const stressLifetime = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), stressLifetime)
	defer cancel()

	manager := newRealManager(t, stressLifetime)
	code := manager.GetInfo().TemporaryCode
	events := manager.WatchRequests(ctx)

	go func() {
		_ = manager.VerifyCredential(ctx, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, code, "192.0.2.4:9", nil)
	}()

	var pending connectcode.ConfirmEvent
	select {
	case pending = <-events:
	case <-ctx.Done():
		t.Fatal("等待测试确认请求超时")
	}
	require.NotEmpty(t, pending.RequestID)

	token, err := localapi.GenerateToken()
	require.NoError(t, err)

	service := New(&fakeNode{}, hostinfo.NewProvider("stress-host"), session.NewManager(), nil).WithConnectCodes(manager)
	_, handler := desklinkv1connect.NewLocalServiceHandler(service)
	server := httptest.NewServer(localapi.NewGuard(token, handler))
	defer server.Close()

	require.NoError(t, os.WriteFile(filepath.Join(stressDirectory, "request-id"), []byte(pending.RequestID), 0o600))
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(stressDirectory, localapi.DiscoveryFileName), localapi.Discovery{
		Address: server.Listener.Addr().String(),
		Token:   token,
	}))

	<-ctx.Done()
}
