// 本地接口防窥设置的读取、保存与未接入时的返回
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package localservice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingPrivacySwitch 保存防窥设置时总是失败。
type failingPrivacySwitch struct{}

func (failingPrivacySwitch) IsPrivacyModeEnabled() bool {
	return false
}

func (failingPrivacySwitch) SetPrivacyModeEnabled(_ bool) error {
	return errors.New("磁盘已满")
}

// newPrivacyClient 启动接入指定防窥设置的本地服务，privacy 为 nil 时不接入。
func newPrivacyClient(t *testing.T, provider *hostinfo.Provider, privacy PrivacyModeSwitch) desklinkv1connect.LocalServiceClient {
	t.Helper()

	service := New(&fakeNode{}, provider, session.NewManager(), nil)

	if privacy != nil {
		service.WithPrivacyMode(privacy)
	}

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(service))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)
}

func TestPrivacyModeDefaultsOffAndIsSavedAcrossRestart(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), hostinfo.SettingsFileName)
	provider, err := hostinfo.NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)

	client := newPrivacyClient(t, provider, provider)

	status, err := client.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	assert.False(t, status.Msg.GetIsPrivacyModeEnabled())

	_, err = client.SetPrivacyModeEnabled(context.Background(), connect.NewRequest(&desklinkv1.SetPrivacyModeEnabledRequest{IsEnabled: true}))
	require.NoError(t, err)

	status, err = client.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	assert.True(t, status.Msg.GetIsPrivacyModeEnabled())

	restarted, err := hostinfo.NewPersistentProvider("work-mac", settingsPath)
	require.NoError(t, err)
	assert.True(t, restarted.IsPrivacyModeEnabled())
}

func TestSetPrivacyModeEnabledReportsSaveFailure(t *testing.T) {
	client := newPrivacyClient(t, hostinfo.NewProvider("work-mac"), failingPrivacySwitch{})

	_, err := client.SetPrivacyModeEnabled(context.Background(), connect.NewRequest(&desklinkv1.SetPrivacyModeEnabledRequest{IsEnabled: true}))

	requireConnectCode(t, err, connect.CodeInternal)
}

func TestSetPrivacyModeEnabledIsUnimplementedWithoutPrivacySwitch(t *testing.T) {
	client := newPrivacyClient(t, hostinfo.NewProvider("work-mac"), nil)

	_, err := client.SetPrivacyModeEnabled(context.Background(), connect.NewRequest(&desklinkv1.SetPrivacyModeEnabledRequest{IsEnabled: true}))

	requireConnectCode(t, err, connect.CodeUnimplemented)
}
