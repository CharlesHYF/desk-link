// 提供带真实本机令牌校验的 Sunshine 权限压测接口
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localservice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

type stressSunshinePermissions struct{}

func (stressSunshinePermissions) GetSunshinePermissionStatus(context.Context) *desklinkv1.GetSunshinePermissionStatusResponse {
	return &desklinkv1.GetSunshinePermissionStatusResponse{
		CheckStatus: desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_CHECKING,
		Input: &desklinkv1.SunshinePermissionStatus{
			Status:        string(sunshine.PermissionDenied),
			IsRequired:    true,
			IsVerifiable:  true,
			IsRequestable: true,
		},
	}
}

func (permissions stressSunshinePermissions) UpdateSunshinePermissionCheck(ctx context.Context, _ desklinkv1.SunshinePermissionCheckAction) (*desklinkv1.GetSunshinePermissionStatusResponse, error) {
	return permissions.GetSunshinePermissionStatus(ctx), nil
}

func (stressSunshinePermissions) RequestSunshinePermission(context.Context, sunshine.PermissionID) error {
	return nil
}

func TestSunshinePermissionStressServer(t *testing.T) {
	discoveryPath := os.Getenv("DESKLINK_PERMISSION_STRESS_FILE")
	if discoveryPath == "" {
		t.Skip("仅由 Sunshine 权限压测脚本启动")
	}

	token, err := localapi.GenerateToken()
	require.NoError(t, err)
	permissions := New(nil, nil, nil, nil)
	permissions.WithSunshinePermissions(stressSunshinePermissions{})
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(permissions))
	server := httptest.NewServer(localapi.NewGuard(token, mux))
	defer server.Close()

	require.NoError(t, localapi.WriteDiscoveryWithAccess(discoveryPath, localapi.Discovery{
		Address: strings.TrimPrefix(server.URL, "http://"),
		Token:   token,
	}, localapi.DiscoveryAccess{}))

	<-time.After(45 * time.Second)
}
