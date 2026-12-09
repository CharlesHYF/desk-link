// 已安装后台服务的启动、激活认证与安装维护分派
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/winservice"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	runtimeMacActivationProbeTimeout = 250 * time.Millisecond
	runtimeWindowsActivationTimeout  = 2 * time.Second
	runtimeActivationAuthTimeout     = 10 * time.Second
	runtimeHTTPTimeout               = 2 * time.Second
	runtimeMacMaintenanceTimeout     = 90 * time.Second
)

// RunDefault 按已验证的系统来源选择业务启动、轻量认证或安装维护。
func RunDefault(ctx context.Context, logger *slog.Logger) error {
	launchReason, isWindowsService := winservice.GetLaunchReason(ctx)
	isMacService, err := isInstalledMacCore()
	if err != nil {
		return err
	}

	if !isWindowsService && !isMacService {
		return runDefaultBusiness(ctx, logger, nil, nil)
	}

	dataDir, err := getDataDir()
	if err != nil {
		return err
	}

	repository := localapi.RuntimeRepository{
		Directory:          dataDir,
		ResultAccess:       getLocalAPIAccess(),
		RequireSystemOwner: true,
	}
	intent, intentErr := repository.ReadIntent()
	bootSession, bootErr := runtimeBootSession()
	if intentErr != nil || bootErr != nil {
		logger.Warn("无法读取后台运行意图或启动代次", "error", errors.Join(intentErr, bootErr))
	}

	isAutomatic := bootErr == nil && shouldLaunchBusiness(isMacService, launchReason, bootSession, intent, intentErr)
	if isAutomatic {
		if isMacService {
			if err := verifyMacRuntimeBundle(); err != nil {
				logger.Warn("应用包不可用，后台改为安装维护", "error", err)

				return runMacRuntimeMaintenance(ctx)
			}
		}

		if err := repository.SaveIntent(localapi.RuntimeIntent{BootSession: bootSession, DesiredState: localapi.RuntimeActiveIntent}); err != nil {
			return fmt.Errorf("保存系统启动意图失败: %w", err)
		}

		controller, err := newRuntimeController(repository, bootSession, localapi.RuntimeStarting, nil)
		if err != nil {
			return err
		}

		return runDefaultBusiness(ctx, logger, controller, nil)
	}

	activation, err := localapi.OpenRuntimeActivation()
	if err != nil {
		logger.Warn("后台激活入口不可用", "error", err)

		if isMacService {
			return runMacRuntimeMaintenance(ctx)
		}

		return nil
	}

	defer func() { _ = activation.Close() }()

	hasActivation, err := waitForRuntimeActivation(ctx, activation, isMacService)
	if err != nil {
		return err
	}

	if !hasActivation {
		return nil
	}

	state, previousStop := getRuntimeAuthenticationState(repository, bootSession, intent, intentErr)
	controller, err := newRuntimeController(repository, bootSession, state, previousStop)
	if err != nil {
		return err
	}

	if isMacService {
		controller.verifyStart = verifyMacRuntimeStart
	}

	control, err := startRuntimeControlServer(controller)
	if err != nil {
		return err
	}

	authErr := control.waitForAuthentication(ctx, controller)
	if controller.canContinueAfterAuthentication(authErr) {
		return runDefaultBusiness(ctx, logger, controller, control)
	}

	if operation, _ := controller.currentStop(); operation != nil {
		if authErr != nil {
			controller.recordListenerError(authErr)
		}

		return stopResidualRuntime(ctx, logger, controller, control.stop)
	}

	return errors.Join(authErr, control.stop(context.Background()))
}

func isInstalledMacCore() (bool, error) {
	if runtime.GOOS != "darwin" || os.Getenv(DataDirEnv) != "" {
		return false, nil
	}

	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return false, err
	}

	executable, err := os.Executable()
	if err != nil {
		return false, err
	}

	return executable == layout.HelperBinary(), nil
}

func shouldLaunchBusiness(isMacService bool, reason winservice.LaunchReason, bootSession string, intent localapi.RuntimeIntent, intentErr error) bool {
	if bootSession == "" {
		return false
	}

	if isMacService {
		return intentErr == nil && (intent.BootSession != bootSession || intent.DesiredState == localapi.RuntimeActiveIntent)
	}

	switch reason {
	case winservice.LaunchAuto, winservice.LaunchDelayedAuto, winservice.LaunchDemand:
		return true
	case winservice.LaunchRestartOnFailure:
		return intentErr == nil && intent.BootSession == bootSession && intent.DesiredState == localapi.RuntimeActiveIntent
	default:
		return false
	}
}

func getRuntimeAuthenticationState(repository localapi.RuntimeRepository, bootSession string, intent localapi.RuntimeIntent, intentErr error) (string, *desklinkv1.RuntimeStopIdentity) {
	if intentErr != nil || intent.BootSession != bootSession || intent.DesiredState != localapi.RuntimeStoppedIntent {
		return localapi.RuntimeWaiting, nil
	}

	result, err := repository.ReadStopResult()
	if err == nil && localapi.MatchesRuntimeStop(result.Operation, intent.StopOperation) && result.Result == localapi.RuntimeStopSucceeded {
		return localapi.RuntimeWaiting, nil
	}

	return localapi.RuntimeRetryOnly, intent.StopOperation
}

func runDefaultBusiness(ctx context.Context, logger *slog.Logger, controller *runtimeController, control *runtimeControlServer) error {
	if controller != nil && control == nil {
		started, err := startRuntimeControlServer(controller)
		if err != nil {
			return err
		}

		control = started
	}

	options, err := DefaultOptions()
	if err != nil {
		configErr := fmt.Errorf("解析 desk-link 运行配置失败: %w", err)
		if control == nil {
			return configErr
		}

		if controller.beginRuntimeExit() {
			return stopResidualRuntime(ctx, logger, controller, control.stop)
		}

		return errors.Join(configErr, control.stop(context.Background()))
	}

	options.runtime = controller
	options.runtimeControl = control
	if controller != nil {
		options.stopInstalledSunshine = stopInstalledRuntimeSunshine
	}

	return Run(ctx, logger, options)
}

func waitForRuntimeActivation(ctx context.Context, activation localapi.RuntimeActivation, isMacService bool) (bool, error) {
	timeout := runtimeWindowsActivationTimeout
	if isMacService {
		timeout = runtimeMacActivationProbeTimeout
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	err := activation.Wait(probeCtx)
	cancel()

	if err == nil {
		return true, nil
	}

	if ctx.Err() != nil {
		return false, nil
	}

	if !isMacService {
		return false, nil
	}

	maintenanceCtx, stopMaintenance := context.WithTimeout(ctx, runtimeMacMaintenanceTimeout)
	defer stopMaintenance()

	type outcome struct {
		isActivation bool
		err          error
	}

	activities := make(chan outcome, 2)
	go func() {
		activities <- outcome{isActivation: true, err: activation.Wait(maintenanceCtx)}
	}()
	go func() {
		activities <- outcome{err: runMacRuntimeMaintenance(maintenanceCtx)}
	}()

	result := <-activities
	stopMaintenance()
	other := <-activities
	if (result.isActivation && result.err == nil) || (other.isActivation && other.err == nil) {
		return true, nil
	}

	if result.isActivation {
		return false, other.err
	}

	return false, result.err
}
