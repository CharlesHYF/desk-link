// 为会话代次重试压测提供已认证的本机接口和替身对端
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package connection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

func TestConnectionQuitStressFixture(t *testing.T) {
	directory := os.Getenv("DESKLINK_RUNTIME_STRESS_DIR")
	if directory == "" {
		t.Skip("未配置会话重试压测目录")
	}

	fixture := newHarness(t)
	first := fixture.mustConnect(t)
	require.NoError(t, fixture.endConnection(testDeviceID))
	replacement := fixture.mustConnect(t)
	require.True(t, replacement.GetCanEndBySessionId())

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewConnectionServiceHandler(fixture.service))
	mux.HandleFunc("GET /stress/connection", func(writer http.ResponseWriter, _ *http.Request) {
		var current string
		if conn := fixture.service.getConnection(testDeviceID); conn != nil {
			current = conn.sessionID
		}

		writer.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(writer).Encode(map[string]string{
			"deviceId":        testDeviceID,
			"previousSession": first.GetSessionId(),
			"expectedSession": replacement.GetSessionId(),
			"currentSession":  current,
		}); err != nil {
			return
		}
	})

	token, err := localapi.GenerateToken()
	require.NoError(t, err)
	server := httptest.NewServer(localapi.NewGuard(token, mux))
	defer server.Close()
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(directory, localapi.DiscoveryFileName), localapi.Discovery{
		Address: server.Listener.Addr().String(),
		Token:   token,
	}))

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	<-ctx.Done()
}
