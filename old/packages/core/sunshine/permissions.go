// 通过已认证的 Sunshine 管理接口检查权限和发起原生申请
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package sunshine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

type PermissionID string

const (
	PermissionScreenRecording PermissionID = "screen_recording"
	PermissionInput           PermissionID = "input"
)

type PermissionStatus string

const (
	PermissionGranted       PermissionStatus = "granted"
	PermissionDenied        PermissionStatus = "denied"
	PermissionNotDetermined PermissionStatus = "not_determined"
	PermissionOnUse         PermissionStatus = "on_use"
	PermissionUnknown       PermissionStatus = "unknown"
)

var ErrPermissionAPIUnsupported = errors.New("当前版本的 Sunshine 缺少权限接口")

type PermissionResponse struct {
	Status        PermissionStatus
	IsRequired    bool
	IsVerifiable  bool
	IsRequestable bool
}

type PermissionsResponse struct {
	ScreenRecording *PermissionResponse
	Input           *PermissionResponse
}

type permissionEntryResponse struct {
	ID            PermissionID     `json:"id"`
	Status        PermissionStatus `json:"status"`
	IsRequired    *bool            `json:"required"`
	IsVerifiable  *bool            `json:"verifiable"`
	IsRequestable *bool            `json:"requestable"`
}

// GetPermissions 查询实际 Sunshine 进程的录屏与键鼠投递状态。
func (client *Client) GetPermissions(ctx context.Context) (PermissionsResponse, error) {
	result, err := client.callAdmin(ctx, http.MethodGet, "/api/permissions", nil)
	if err != nil {
		return PermissionsResponse{}, convertPermissionAPIError(err)
	}

	var response struct {
		Permissions []permissionEntryResponse `json:"permissions"`
	}

	if err := json.Unmarshal(result, &response); err != nil || response.Permissions == nil {
		return PermissionsResponse{}, fmt.Errorf("解析 Sunshine 权限失败: %w", ErrUnexpectedResponse)
	}

	var permissions PermissionsResponse
	var hasScreenRecording, hasInput bool

	for _, entry := range response.Permissions {
		var target **PermissionResponse
		var hasEntry *bool

		switch entry.ID {
		case PermissionScreenRecording:
			target = &permissions.ScreenRecording
			hasEntry = &hasScreenRecording
		case PermissionInput:
			target = &permissions.Input
			hasEntry = &hasInput
		default:
			continue
		}

		if *hasEntry {
			*target = nil

			continue
		}

		*hasEntry = true
		*target = entry.getPermission()
	}

	return permissions, nil
}

func (entry permissionEntryResponse) getPermission() *PermissionResponse {
	if entry.IsRequired == nil || entry.IsVerifiable == nil || entry.IsRequestable == nil {
		return nil
	}

	switch entry.Status {
	case PermissionGranted, PermissionDenied, PermissionNotDetermined, PermissionOnUse, PermissionUnknown:
	default:
		return nil
	}

	return &PermissionResponse{
		Status:        entry.Status,
		IsRequired:    *entry.IsRequired,
		IsVerifiable:  *entry.IsVerifiable,
		IsRequestable: *entry.IsRequestable,
	}
}

func convertPermissionAPIError(err error) error {
	var statusError httpStatusError

	if errors.As(err, &statusError) && statusError.statusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %w", ErrPermissionAPIUnsupported, err)
	}

	return err
}

// RequestPermission 发起对应权限的原生申请，调用方需重新检查实际状态。
func (client *Client) RequestPermission(ctx context.Context, id PermissionID) error {
	if id != PermissionScreenRecording && id != PermissionInput {
		return fmt.Errorf("未知的 Sunshine 权限: %w", ErrInvalidArgument)
	}

	payload := struct {
		ID PermissionID `json:"id"`
	}{
		ID: id,
	}
	result, err := client.callAdmin(ctx, http.MethodPost, "/api/permissions/request", payload)
	if err != nil {
		return convertPermissionAPIError(err)
	}

	var response struct {
		IsRequested bool `json:"status"`
	}

	if err := json.Unmarshal(result, &response); err != nil || !response.IsRequested {
		return fmt.Errorf("权限申请未确认: %w", ErrUnexpectedResponse)
	}

	return nil
}
