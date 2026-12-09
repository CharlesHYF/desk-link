// 验证 Sunshine 权限接口严格保留返回状态与认证边界
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package sunshine

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetPermissionsPreservesRequiredAndVerifiableIndependently(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(http.StatusOK, `{"permissions":[
		{"id":"screen_recording","status":"denied","required":true,"verifiable":true,"requestable":true},
		{"id":"input","status":"granted","required":false,"verifiable":true,"requestable":true},
		{"id":"notifications","status":"granted","required":false,"verifiable":true,"requestable":true}
	]}`))
	response, err := fixture.client.GetPermissions(context.Background())

	require.NoError(t, err)
	require.NotNil(t, response.ScreenRecording)
	require.NotNil(t, response.Input)
	assert.Equal(t, PermissionDenied, response.ScreenRecording.Status)
	assert.True(t, response.ScreenRecording.IsRequired)
	assert.True(t, response.ScreenRecording.IsVerifiable)
	assert.Equal(t, PermissionGranted, response.Input.Status)
	assert.False(t, response.Input.IsRequired)
	request := fixture.lastRequest(t)
	assert.Equal(t, http.MethodGet, request.Method)
	assert.Equal(t, "/api/permissions", request.Path)
	assert.Equal(t, "desklink", request.Username)
}

func TestGetPermissionsRejectsMissingAndDuplicateEntries(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(http.StatusOK, `{"permissions":[
		{"id":"input","status":"granted","required":true,"verifiable":true},
		{"id":"screen_recording","status":"granted","required":true,"verifiable":true,"requestable":true},
		{"id":"screen_recording","status":"denied","required":true,"verifiable":true,"requestable":true}
	]}`))

	response, err := fixture.client.GetPermissions(context.Background())

	require.NoError(t, err)
	assert.Nil(t, response.Input)
	assert.Nil(t, response.ScreenRecording)
}

func TestSunshinePermissionsDistinguishesOldAPI(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(http.StatusNotFound, "{}"))

	_, err := fixture.client.GetPermissions(context.Background())

	require.ErrorIs(t, err, ErrPermissionAPIUnsupported)
	require.ErrorIs(t, err, ErrAPIRejected)
}

func TestRequestPermissionAcceptsOnlyExplicitBoolAndKnownID(t *testing.T) {
	fixture := newAdminFixture(t, respondJSON(http.StatusOK, `{"status":true}`))

	require.ErrorIs(t, fixture.client.RequestPermission(context.Background(), "notifications"), ErrInvalidArgument)
	assert.Zero(t, fixture.requestCount())
	require.NoError(t, fixture.client.RequestPermission(context.Background(), PermissionInput))
	request := fixture.lastRequest(t)
	assert.Equal(t, http.MethodPost, request.Method)
	assert.Equal(t, "/api/permissions/request", request.Path)
	assert.Equal(t, "application/json", request.Type)
	assert.JSONEq(t, `{"id":"input"}`, request.Body)

	for _, invalidReply := range []string{`{"status":"true"}`, "{}", `{"status":null}`} {
		t.Run(invalidReply, func(t *testing.T) {
			invalid := newAdminFixture(t, respondJSON(http.StatusOK, invalidReply))
			require.ErrorIs(t, invalid.client.RequestPermission(context.Background(), PermissionInput), ErrUnexpectedResponse)
		})
	}
}
