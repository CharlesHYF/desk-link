// 验证 Sunshine 会话防窥开关接口的请求格式与响应核验
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package sunshine

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetPrivacyModeSendsEnabledFlag(t *testing.T) {
	for _, isEnabled := range []bool{true, false} {
		fixture := newAdminFixture(t, func(writer http.ResponseWriter, request *http.Request) {
			reply := `{"status":true,"enabled":false}`

			if isEnabled {
				reply = `{"status":true,"enabled":true}`
			}

			respondJSON(http.StatusOK, reply)(writer, request)
		})

		require.NoError(t, fixture.client.SetPrivacyMode(context.Background(), isEnabled))

		request := fixture.lastRequest(t)
		assert.Equal(t, http.MethodPost, request.Method)
		assert.Equal(t, "/api/desklink/privacy-mode", request.Path)
		assert.Equal(t, "application/json", request.Type)

		if isEnabled {
			assert.JSONEq(t, `{"enabled":true}`, request.Body)
		} else {
			assert.JSONEq(t, `{"enabled":false}`, request.Body)
		}
	}
}

func TestSetPrivacyModeReportsUnsupportedSunshine(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(http.StatusNotFound, `{"status":false}`))

	require.ErrorIs(t, fixture.client.SetPrivacyMode(context.Background(), true), ErrPrivacyAPIUnsupported)
}

func TestSetPrivacyModeRejectsUnconfirmedReply(t *testing.T) {
	for _, invalidReply := range []string{`{"status":true}`, `{"status":true,"enabled":false}`, `{"status":true,"enabled":"true"}`} {
		t.Run(invalidReply, func(t *testing.T) {
			fixture := newAdminFixture(t, respondJSON(http.StatusOK, invalidReply))

			require.ErrorIs(t, fixture.client.SetPrivacyMode(context.Background(), true), ErrUnexpectedResponse)
		})
	}
}

func TestSetPrivacyModeReportsRejection(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(http.StatusOK, `{"status":false,"error":"denied"}`))

	require.ErrorIs(t, fixture.client.SetPrivacyMode(context.Background(), false), ErrAPIRejected)
}
