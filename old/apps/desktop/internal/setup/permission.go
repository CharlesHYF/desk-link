// 读取实际 Sunshine 进程的权限并转交原生申请操作
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/localproxy"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	permissionQueryTimeout  = 4 * time.Second
	permissionActionTimeout = 45 * time.Second
)

type PermissionsClient interface {
	GetSunshinePermissionStatus(context.Context, *connect.Request[desklinkv1.GetSunshinePermissionStatusRequest]) (*connect.Response[desklinkv1.GetSunshinePermissionStatusResponse], error)
	UpdateSunshinePermissionCheck(context.Context, *connect.Request[desklinkv1.UpdateSunshinePermissionCheckRequest]) (*connect.Response[desklinkv1.UpdateSunshinePermissionCheckResponse], error)
	RequestSunshinePermission(context.Context, *connect.Request[desklinkv1.RequestSunshinePermissionRequest]) (*connect.Response[desklinkv1.RequestSunshinePermissionResponse], error)
}

func newSunshinePermissionsClient() (PermissionsClient, error) {
	path, err := localproxy.ResolveDiscoveryPath()
	if err != nil {
		return nil, err
	}

	discovery, err := localapi.ReadDiscovery(path)
	if err != nil {
		return nil, errors.New("未连接到 DeskLink 后台服务")
	}

	return localapi.NewClient(nil, discovery), nil
}

func (service *Service) queryPermissionStatus(ctx context.Context) (PermissionStatusResponse, error) {
	if service.GOOS != "darwin" {
		return PermissionStatusResponse{
			ScreenRecording: PermissionItemResponse{Status: PermissionNotRequired},
			Input:           PermissionItemResponse{Status: PermissionNotRequired},
			CheckStatus:     "not-required",
			IsHostReady:     true,
		}, nil
	}

	state := service.getSunshinePermissions(ctx)
	response := buildPermissionResponse(state)
	isReauthRequired, err := service.judgeReauth(state.GetSignatureIdentity(), response)
	if err != nil {
		return response, err
	}

	response.IsReauthRequired = isReauthRequired

	return response, nil
}

func (service *Service) getSunshinePermissions(ctx context.Context) *desklinkv1.GetSunshinePermissionStatusResponse {
	client, err := service.getPermissionClient()
	if err != nil {
		return nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, permissionQueryTimeout)
	defer cancel()

	response, err := client.GetSunshinePermissionStatus(queryCtx, connect.NewRequest(&desklinkv1.GetSunshinePermissionStatusRequest{}))
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		return &desklinkv1.GetSunshinePermissionStatusResponse{
			CheckStatus: desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNSUPPORTED_API,
		}
	}

	if err != nil || response == nil {
		return nil
	}

	return response.Msg
}

func (service *Service) getPermissionClient() (PermissionsClient, error) {
	if service.NewPermissionsClient == nil {
		return nil, errors.New("无法检查 Sunshine 权限")
	}

	return service.NewPermissionsClient()
}

func buildPermissionResponse(response *desklinkv1.GetSunshinePermissionStatusResponse) PermissionStatusResponse {
	screen := buildPermissionItem(response.GetScreenRecording())
	input := buildPermissionItem(response.GetInput())

	return PermissionStatusResponse{
		ScreenRecording:   screen,
		Input:             input,
		CheckStatus:       getPermissionCheckStatus(response.GetCheckStatus()),
		IsHostReady:       response.GetIsHostReady() && permissionIsSatisfied(screen) && permissionIsSatisfied(input),
		IsRestartRequired: response.GetIsRestartRequired(),
	}
}

func buildPermissionItem(item *desklinkv1.SunshinePermissionStatus) PermissionItemResponse {
	response := PermissionItemResponse{
		Status:            PermissionUnknown,
		SettingsEntryName: SettingsEntryName,
	}

	if item == nil {
		return response
	}

	response.IsRequired = item.GetIsRequired()
	response.IsVerifiable = item.GetIsVerifiable()
	response.IsRequestable = item.GetIsRequestable()

	switch {
	case !response.IsRequired:
		response.Status = PermissionNotRequired
	case !response.IsVerifiable:
	case item.GetStatus() == "granted":
		response.Status = PermissionGranted
	case item.GetStatus() == "denied":
		response.Status = PermissionMissing
	case item.GetStatus() == "not_determined":
		response.Status = PermissionNotDetermined
	}

	return response
}

func getPermissionCheckStatus(status desklinkv1.SunshinePermissionCheckStatus) string {
	switch status {
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_NOT_INSTALLED:
		return "not-installed"
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_NO_GUI_SESSION:
		return "no-gui-session"
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_IDLE:
		return "idle"
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_CHECKING:
		return "checking"
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_EXPIRED:
		return "expired"
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNSUPPORTED_API:
		return "unsupported-api"
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_READY:
		return "ready"
	default:
		return "unavailable"
	}
}

func permissionIsSatisfied(item PermissionItemResponse) bool {
	return item.Status == PermissionGranted || item.Status == PermissionNotRequired
}

func (service *Service) updatePermissionCheck(ctx context.Context, request UpdatePermissionCheckRequest) error {
	var action desklinkv1.SunshinePermissionCheckAction

	switch request.Action {
	case "start":
		action = desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START
	case "cancel":
		action = desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_CANCEL
	case "restart":
		action = desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_RESTART
	default:
		return errors.New("权限检查操作无效")
	}

	if service.GOOS != "darwin" {
		return ErrPermissionSettingsUnsupported
	}

	client, err := service.getPermissionClient()
	if err != nil {
		return err
	}

	actionCtx, cancel := context.WithTimeout(ctx, permissionActionTimeout)
	defer cancel()

	_, err = client.UpdateSunshinePermissionCheck(actionCtx, connect.NewRequest(&desklinkv1.UpdateSunshinePermissionCheckRequest{
		Action: action,
	}))

	return err
}

func (service *Service) openSettings(ctx context.Context, request OpenPermissionSettingsRequest) error {
	var kind desklinkv1.SunshinePermissionKind

	switch request.Kind {
	case PermissionKindScreenRecording:
		kind = desklinkv1.SunshinePermissionKind_SUNSHINE_PERMISSION_KIND_SCREEN_RECORDING
	case PermissionKindInput:
		kind = desklinkv1.SunshinePermissionKind_SUNSHINE_PERMISSION_KIND_INPUT
	default:
		return fmt.Errorf("权限类型 %q: %w", request.Kind, ErrPermissionKindInvalid)
	}

	if service.GOOS != "darwin" {
		return ErrPermissionSettingsUnsupported
	}

	client, err := service.getPermissionClient()
	if err != nil {
		return err
	}

	actionCtx, cancel := context.WithTimeout(ctx, permissionActionTimeout)
	defer cancel()

	response, err := client.RequestSunshinePermission(actionCtx, connect.NewRequest(&desklinkv1.RequestSunshinePermissionRequest{
		Kind: kind,
	}))
	if err != nil {
		return err
	}

	if response == nil || !response.Msg.GetIsRequested() {
		return errors.New("未收到 Sunshine 权限操作确认")
	}

	return nil
}
