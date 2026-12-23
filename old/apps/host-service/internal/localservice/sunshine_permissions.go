// 处理已认证的本机 Sunshine 权限状态和原生申请请求
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localservice

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

var ErrPermissionActionUnavailable = errors.New("当前 Sunshine 状态无法执行此权限操作")

type SunshinePermissionsController interface {
	GetSunshinePermissionStatus(context.Context) *desklinkv1.GetSunshinePermissionStatusResponse
	UpdateSunshinePermissionCheck(context.Context, desklinkv1.SunshinePermissionCheckAction) (*desklinkv1.GetSunshinePermissionStatusResponse, error)
	RequestSunshinePermission(context.Context, sunshine.PermissionID) error
}

func (service *Service) WithSunshinePermissions(controller SunshinePermissionsController) {
	service.permissions = controller
}

func (service *Service) GetSunshinePermissionStatus(ctx context.Context, _ *connect.Request[desklinkv1.GetSunshinePermissionStatusRequest]) (*connect.Response[desklinkv1.GetSunshinePermissionStatusResponse], error) {
	if service.permissions == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, ErrPermissionActionUnavailable)
	}

	return connect.NewResponse(service.permissions.GetSunshinePermissionStatus(ctx)), nil
}

func (service *Service) UpdateSunshinePermissionCheck(ctx context.Context, request *connect.Request[desklinkv1.UpdateSunshinePermissionCheckRequest]) (*connect.Response[desklinkv1.UpdateSunshinePermissionCheckResponse], error) {
	if service.permissions == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, ErrPermissionActionUnavailable)
	}

	action := request.Msg.GetAction()
	switch action {
	case desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START,
		desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_CANCEL,
		desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_RESTART:
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("权限检查操作无效"))
	}

	status, err := service.permissions.UpdateSunshinePermissionCheck(ctx, action)
	if err != nil {
		return nil, convertSunshinePermissionError(err)
	}

	return connect.NewResponse(&desklinkv1.UpdateSunshinePermissionCheckResponse{Status: status}), nil
}

func (service *Service) RequestSunshinePermission(ctx context.Context, request *connect.Request[desklinkv1.RequestSunshinePermissionRequest]) (*connect.Response[desklinkv1.RequestSunshinePermissionResponse], error) {
	if service.permissions == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, ErrPermissionActionUnavailable)
	}

	var id sunshine.PermissionID

	switch request.Msg.GetKind() {
	case desklinkv1.SunshinePermissionKind_SUNSHINE_PERMISSION_KIND_SCREEN_RECORDING:
		id = sunshine.PermissionScreenRecording
	case desklinkv1.SunshinePermissionKind_SUNSHINE_PERMISSION_KIND_INPUT:
		id = sunshine.PermissionInput
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("无法识别 Sunshine 权限类型"))
	}

	if err := service.permissions.RequestSunshinePermission(ctx, id); err != nil {
		return nil, convertSunshinePermissionError(err)
	}

	return connect.NewResponse(&desklinkv1.RequestSunshinePermissionResponse{IsRequested: true}), nil
}

func convertSunshinePermissionError(err error) error {
	switch {
	case errors.Is(err, ErrPermissionActionUnavailable), errors.Is(err, sunshine.ErrPermissionAPIUnsupported):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return connect.NewError(connect.CodeUnavailable, errors.New("暂时无法完成 Sunshine 权限操作"))
	}
}
