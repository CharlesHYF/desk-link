// 协调 macOS Sunshine 权限检查、采集进程核验与被控接入
// 创建日期：2026-12-09
// 修改日期：2026-12-10

package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localservice"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	sunshinePermissionCheckDuration = 3 * time.Minute
	sunshinePermissionPollInterval  = 2 * time.Second
	sunshinePermissionQueryTimeout  = 2 * time.Second
	sunshinePermissionActionTimeout = 6 * time.Second
	sunshineGenerationSettleTime    = 3 * time.Second
	// sunshinePermissionQueryFailureGrace 是已可被控时容忍 Sunshine 权限查询连续失败的时长，超过后才关闭被控准入
	sunshinePermissionQueryFailureGrace = 15 * time.Second
)

type sunshineCaptureSession interface {
	CheckConsole(context.Context) error
	GetActiveProcess(context.Context) (macdeploy.ProcessIdentity, error)
}

type sunshinePermissionClient interface {
	GetPermissions(context.Context) (sunshine.PermissionsResponse, error)
	RequestPermission(context.Context, sunshine.PermissionID) error
}

// sunshinePermissionState 的读取与修改由 hostStream.reconcileMutex 串行保护。
type sunshinePermissionState struct {
	context              context.Context
	expiresAt            time.Time
	checkDisableRevision uint64
	isExpired            bool
	isStopping           bool
	isStopPending        bool
	active               macdeploy.ProcessIdentity
	readyAfter           time.Time
	hadMissingScreen     bool
	wasHostReady         bool
	queryFailedSince     time.Time
}

func (stream *hostStream) GetSunshinePermissionStatus(ctx context.Context) *desklinkv1.GetSunshinePermissionStatusResponse {
	if !stream.reconcileMutex.TryLock() {
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_CHECKING)
	}

	defer stream.reconcileMutex.Unlock()

	return stream.querySunshinePermissions(ctx)
}

func (stream *hostStream) UpdateSunshinePermissionCheck(ctx context.Context, action desklinkv1.SunshinePermissionCheckAction) (*desklinkv1.GetSunshinePermissionStatusResponse, error) {
	stream.reconcileMutex.Lock()
	defer stream.reconcileMutex.Unlock()

	state := stream.permissionState
	if state == nil || state.context == nil || state.context.Err() != nil || state.isStopping {
		return nil, localservice.ErrPermissionActionUnavailable
	}

	isAllowed, disableRevision := stream.getRemoteControlState()
	if action == desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_CANCEL {
		hadLease := !state.expiresAt.IsZero()
		state.expiresAt = time.Time{}
		state.isExpired = false

		if hadLease && !isAllowed && !stream.isRemoteControlAllowed() {
			if err := stream.stopPermissionInstance(ctx); err != nil {
				return nil, err
			}
		}

		return stream.querySunshinePermissions(ctx), nil
	}

	if err := stream.options.SunshineCapture.CheckConsole(ctx); err != nil {
		return nil, fmt.Errorf("请登录已登记的 macOS 用户: %w", localservice.ErrPermissionActionUnavailable)
	}

	switch action {
	case desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START:
		if !isAllowed && (state.expiresAt.IsZero() || state.checkDisableRevision != disableRevision || !time.Now().Before(state.expiresAt)) {
			state.checkDisableRevision = disableRevision
			state.expiresAt = time.Now().Add(sunshinePermissionCheckDuration)
			state.isExpired = false
		}
	case desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_RESTART:
		current := stream.querySunshinePermissions(ctx)
		if !current.GetIsRestartRequired() && !hasMissingRequiredPermission(current) {
			return nil, localservice.ErrPermissionActionUnavailable
		}

		if err := stream.stopPermissionInstance(ctx); err != nil {
			return nil, err
		}
	default:
		return nil, localservice.ErrPermissionActionUnavailable
	}

	stream.reconcileMacSunshine(ctx)

	return stream.querySunshinePermissions(ctx), nil
}

func (stream *hostStream) RequestSunshinePermission(ctx context.Context, id sunshine.PermissionID) error {
	stream.reconcileMutex.Lock()
	defer stream.reconcileMutex.Unlock()

	response := stream.querySunshinePermissions(ctx)
	var item *desklinkv1.SunshinePermissionStatus

	switch id {
	case sunshine.PermissionScreenRecording:
		item = response.GetScreenRecording()
	case sunshine.PermissionInput:
		item = response.GetInput()
	}

	if item == nil || !item.GetIsRequired() || !item.GetIsVerifiable() || !item.GetIsRequestable() ||
		(item.GetStatus() != string(sunshine.PermissionDenied) && item.GetStatus() != string(sunshine.PermissionNotDetermined)) {
		return localservice.ErrPermissionActionUnavailable
	}

	client, err := stream.getSunshinePermissionClient()
	if err != nil {
		return err
	}

	actionCtx, cancel := context.WithTimeout(ctx, sunshinePermissionActionTimeout)
	defer cancel()

	active, err := stream.options.SunshineCapture.GetActiveProcess(actionCtx)
	if err != nil || !stream.permissionState.active.IsSameInstance(active) {
		return localservice.ErrPermissionActionUnavailable
	}

	return client.RequestPermission(actionCtx, id)
}

func (stream *hostStream) querySunshinePermissions(ctx context.Context) *desklinkv1.GetSunshinePermissionStatusResponse {
	state := stream.permissionState
	if state == nil {
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_NOT_INSTALLED)
	}

	if state.isStopping || state.isStopPending || state.context == nil || state.context.Err() != nil {
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNAVAILABLE)
	}

	queryCtx, cancel := context.WithTimeout(ctx, sunshinePermissionQueryTimeout)
	defer cancel()

	if err := stream.options.SunshineCapture.CheckConsole(queryCtx); err != nil {
		if errors.Is(err, macdeploy.ErrNoConsoleUser) {
			return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_NO_GUI_SESSION)
		}

		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNAVAILABLE)
	}

	isAllowed, disableRevision := stream.getRemoteControlState()
	if !isAllowed {
		switch {
		case state.checkDisableRevision != disableRevision:
			return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_IDLE)
		case state.isExpired || (!state.expiresAt.IsZero() && !time.Now().Before(state.expiresAt)):
			return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_EXPIRED)
		case state.expiresAt.IsZero():
			return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_IDLE)
		}
	}

	if !stream.hasRunningSunshine() {
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNAVAILABLE)
	}

	active, err := stream.options.SunshineCapture.GetActiveProcess(queryCtx)
	if err != nil {
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNAVAILABLE)
	}

	client, err := stream.getSunshinePermissionClient()
	if err != nil {
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNAVAILABLE)
	}

	permissions, err := client.GetPermissions(queryCtx)
	switch {
	case errors.Is(err, sunshine.ErrPermissionAPIUnsupported):
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNSUPPORTED_API)
	case err != nil:
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNAVAILABLE)
	}

	verifiedActive, err := stream.options.SunshineCapture.GetActiveProcess(queryCtx)
	if err != nil || !active.IsSameInstance(verifiedActive) {
		return permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_CHECKING)
	}

	return stream.buildSunshinePermissionStatus(verifiedActive, permissions, time.Now())
}

func (stream *hostStream) buildSunshinePermissionStatus(active macdeploy.ProcessIdentity, permissions sunshine.PermissionsResponse, now time.Time) *desklinkv1.GetSunshinePermissionStatusResponse {
	state := stream.permissionState

	if !state.active.IsSameInstance(active) {
		wasReady := state.wasHostReady && !state.hadMissingScreen
		state.active = active
		state.hadMissingScreen = false
		state.readyAfter = now.Add(sunshineGenerationSettleTime)

		if wasReady {
			state.readyAfter = now
		}
	}

	screen := permissions.ScreenRecording
	if screen != nil && screen.IsRequired && screen.IsVerifiable &&
		(screen.Status == sunshine.PermissionDenied || screen.Status == sunshine.PermissionNotDetermined) {
		state.hadMissingScreen = true
	}

	response := permissionCheckResponse(desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_CHECKING)
	response.ScreenRecording = buildSunshinePermissionEntry(screen)
	response.Input = buildSunshinePermissionEntry(permissions.Input)
	response.SignatureIdentity = stream.options.SunshineSignature

	if !state.expiresAt.IsZero() {
		response.ExpiresAtUnixMs = state.expiresAt.UnixMilli()
	}

	if permissionIsSatisfied(screen) && permissionIsSatisfied(permissions.Input) {
		response.IsRestartRequired = state.hadMissingScreen
		response.IsHostReady = !response.IsRestartRequired && !now.Before(state.readyAfter)

		if response.IsHostReady {
			response.CheckStatus = desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_READY
		}
	}

	return response
}

// hasMissingRequiredPermission 判断是否有必需且可验证的权限仍为未授权或尚未申请。
// 运行中的 Sunshine 不会读到之后在系统设置中授予的权限，需要重启后由新进程复查。
func hasMissingRequiredPermission(response *desklinkv1.GetSunshinePermissionStatusResponse) bool {
	for _, item := range []*desklinkv1.SunshinePermissionStatus{response.GetScreenRecording(), response.GetInput()} {
		if item == nil || !item.GetIsRequired() || !item.GetIsVerifiable() {
			continue
		}

		if item.GetStatus() == string(sunshine.PermissionDenied) || item.GetStatus() == string(sunshine.PermissionNotDetermined) {
			return true
		}
	}

	return false
}

func permissionCheckResponse(status desklinkv1.SunshinePermissionCheckStatus) *desklinkv1.GetSunshinePermissionStatusResponse {
	return &desklinkv1.GetSunshinePermissionStatusResponse{CheckStatus: status}
}

func buildSunshinePermissionEntry(entry *sunshine.PermissionResponse) *desklinkv1.SunshinePermissionStatus {
	if entry == nil {
		return nil
	}

	return &desklinkv1.SunshinePermissionStatus{
		Status:        string(entry.Status),
		IsRequired:    entry.IsRequired,
		IsVerifiable:  entry.IsVerifiable,
		IsRequestable: entry.IsRequestable,
	}
}

func permissionIsSatisfied(entry *sunshine.PermissionResponse) bool {
	return entry != nil && (!entry.IsRequired || (entry.IsVerifiable && entry.Status == sunshine.PermissionGranted))
}

func (stream *hostStream) getSunshinePermissionClient() (sunshinePermissionClient, error) {
	client, err := stream.newSunshineClient()
	if err != nil {
		return nil, err
	}

	permissionClient, isSupported := client.(sunshinePermissionClient)
	if !isSupported {
		return nil, sunshine.ErrPermissionAPIUnsupported
	}

	return permissionClient, nil
}

func (stream *hostStream) hasRunningSunshine() bool {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.isRunning && stream.instance != nil
}

// runSunshinePermissionMonitor 跟踪主控台切换、申请结果与临时检查期限。
func (stream *hostStream) runSunshinePermissionMonitor(ctx context.Context) {
	ticker := time.NewTicker(sunshinePermissionPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stream.reconcileForwarding(ctx)
		}
	}
}

func (stream *hostStream) reconcileMacSunshine(ctx context.Context) {
	state := stream.permissionState
	if state.context == nil || state.context.Err() != nil || state.isStopping || ctx.Err() != nil {
		return
	}

	isAllowed, disableRevision := stream.getRemoteControlState()

	if isAllowed || state.checkDisableRevision != disableRevision {
		state.expiresAt = time.Time{}
		state.isExpired = false
		state.checkDisableRevision = disableRevision
	} else if !state.expiresAt.IsZero() && !time.Now().Before(state.expiresAt) {
		state.expiresAt = time.Time{}
		state.isExpired = true
	}

	if (!isAllowed && state.expiresAt.IsZero()) || stream.options.SunshineCapture.CheckConsole(ctx) != nil {
		if err := stream.stopPermissionInstance(ctx); err != nil {
			stream.logger.Warn("停止 Sunshine 用户会话失败", "error", err)
		}

		return
	}

	if state.isStopPending {
		if err := stream.stopPermissionInstance(ctx); err != nil {
			return
		}
	}

	if stream.hasRunningSunshine() {
		if _, err := stream.options.SunshineCapture.GetActiveProcess(ctx); errors.Is(err, macdeploy.ErrSunshineProcessMissing) {
			if err := stream.stopPermissionInstance(ctx); err != nil {
				return
			}
		}
	}

	stream.resumeSunshine(ctx)
	permission := stream.querySunshinePermissions(ctx)
	if isAllowed && state.wasHostReady && isPermissionQueryFailed(permission) && stream.isWithinQueryFailureGrace() {
		return
	}

	if !isAllowed || !permission.GetIsHostReady() {
		if isAllowed && state.wasHostReady {
			stream.logger.Warn("Sunshine 被控条件不满足，关闭被控准入并结束当前会话", "checkStatus", permission.GetCheckStatus().String())
		}

		state.queryFailedSince = time.Time{}
		stream.closeSunshineAdmission()

		return
	}

	state.queryFailedSince = time.Time{}

	if !state.wasHostReady && !stream.prepareSunshineAdmission(ctx) {
		return
	}

	state.wasHostReady = true
	stream.reconcileLANAPILocked(state.context)
	stream.startSunshineForwarding(state.context)
}

// isPermissionQueryFailed 判断本次权限检查是否因读取失败而没有拿到权限数据，权限被拒绝等明确结果不算。
func isPermissionQueryFailed(permission *desklinkv1.GetSunshinePermissionStatusResponse) bool {
	switch permission.GetCheckStatus() {
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_UNAVAILABLE:
		return true
	case desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_CHECKING:
		return permission.GetScreenRecording() == nil && permission.GetInput() == nil
	default:
		return false
	}
}

// isWithinQueryFailureGrace 记录连续查询失败的起点，返回是否仍在容忍时长内，首次失败记录一条告警。
func (stream *hostStream) isWithinQueryFailureGrace() bool {
	state := stream.permissionState
	now := time.Now()

	if state.queryFailedSince.IsZero() {
		state.queryFailedSince = now
		stream.logger.Warn("读取 Sunshine 权限状态失败，暂时保持当前被控状态", "grace", sunshinePermissionQueryFailureGrace)
	}

	return now.Sub(state.queryFailedSince) < sunshinePermissionQueryFailureGrace
}

func (stream *hostStream) prepareSunshineAdmission(ctx context.Context) bool {
	stream.mutex.Lock()
	instance := stream.instance
	stream.mutex.Unlock()

	if instance == nil || !stream.revokeLeftoverPairings(ctx, instance) {
		return false
	}

	return stream.isRemoteControlAllowed() && stream.querySunshinePermissions(ctx).GetIsHostReady()
}

func (stream *hostStream) closeSunshineAdmission() {
	stream.stopForwarding()
	stream.stopLANForwarding()
	stream.stopLANAPI()

	if stream.permissionState.wasHostReady {
		stream.permissionState.wasHostReady = false
		stream.endActiveSessionForDisabled()
	}
}

func (stream *hostStream) stopPermissionInstance(ctx context.Context) error {
	state := stream.permissionState
	stream.closeSunshineAdmission()

	stream.mutex.Lock()
	instance := stream.instance
	stream.mutex.Unlock()

	if instance == nil {
		if state.isStopPending || state.isStopping {
			if err := stream.options.SunshineServiceControl.Stop(ctx); err != nil {
				return err
			}

			state.isStopPending = false
		}

		return nil
	}

	stopCtx, cancel := context.WithTimeout(ctx, sunshineStopTimeout)
	defer cancel()

	state.isStopPending = true

	err := instance.Stop(stopCtx)
	if errors.Is(err, sunshine.ErrNotRunning) {
		err = stream.options.SunshineServiceControl.Stop(stopCtx)
	}

	if err != nil {
		return err
	}

	state.isStopPending = false
	state.active = macdeploy.ProcessIdentity{}
	state.hadMissingScreen = false

	stream.mutex.Lock()
	stream.suspended = instance
	stream.instance = nil
	stream.isRunning = false
	stream.mutex.Unlock()

	return nil
}

// canAcceptSunshineSession 校验当前主控台与就绪代次仍然对应。
func (stream *hostStream) canAcceptSunshineSession(ctx context.Context) bool {
	if stream.permissionState == nil {
		return !stream.options.IsInstalledMacOS
	}

	if !stream.reconcileMutex.TryLock() {
		return false
	}

	defer stream.reconcileMutex.Unlock()

	state := stream.permissionState
	if !state.wasHostReady || state.isStopping || !stream.isRemoteControlAllowed() {
		return false
	}

	checkCtx, cancel := context.WithTimeout(ctx, sunshinePermissionQueryTimeout)
	defer cancel()

	return stream.querySunshinePermissions(checkCtx).GetIsHostReady()
}
