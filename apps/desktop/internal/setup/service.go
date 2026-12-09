// 桌面应用 macOS 部署与权限服务，向 Wails 前端暴露绑定方法
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/version"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// reauthStateDirName 是用户配置目录下保存权限状态的目录名。
const reauthStateDirName = "DeskLink"

// reauthStateFileName 是权限状态文件名。
const reauthStateFileName = "permission-state.json"

// Service 是 Wails 绑定服务，全部外部依赖可注入，绑定名为 setup.Service.<方法>。
type Service struct {
	Layout                     macdeploy.Layout
	Runner                     macdeploy.CommandRunner
	NewPermissionsClient       func() (PermissionsClient, error)
	ReauthStore                ReauthStore
	BundlePathResolver         BundlePathResolver
	GOOS                       string
	GetVersion                 func() string
	GetRuntimeState            func(context.Context) (string, error)
	ReadRuntimeRecoveryMessage func(context.Context) string

	deployLock sync.Mutex
	reauthLock sync.Mutex
}

// NewService 创建使用真实系统实现的服务。
func NewService() *Service {
	layout, err := macdeploy.NewLayout("")
	if err != nil {
		panic(fmt.Sprintf("创建系统根部署布局失败: %v", err))
	}

	return &Service{
		Layout:               layout,
		Runner:               macdeploy.ExecRunner{},
		NewPermissionsClient: newSunshinePermissionsClient,
		ReauthStore:          NewFileReauthStore(resolveReauthStatePath()),
		BundlePathResolver:   ExecutableBundleResolver{},
		GOOS:                 runtime.GOOS,
		GetVersion:           version.Get,
		GetRuntimeState:      func(ctx context.Context) (string, error) { return getDeployRuntimeState(ctx, layout) },
	}
}

func getDeployRuntimeState(ctx context.Context, layout macdeploy.Layout) (string, error) {
	repository := localapi.RuntimeRepository{Directory: layout.DataDir(), RequireSystemOwner: true}
	discovery, err := repository.ReadRuntimeDiscovery()
	if err != nil {
		return "", err
	}

	callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	response, err := localapi.NewRuntimeClient(discovery).GetRuntimeStatus(callCtx, connect.NewRequest(&desklinkv1.GetRuntimeStatusRequest{}))
	if err != nil {
		return "", err
	}

	return response.Msg.GetState(), nil
}

// GetDeployStatus 查询后台服务的部署状态。
func (service *Service) GetDeployStatus(ctx context.Context) (DeployStatusResponse, error) {
	return service.queryDeployStatus(ctx)
}

// GetRuntimeRecoveryStatus 只读取最近一次明确打开的失败原因。
func (service *Service) GetRuntimeRecoveryStatus(ctx context.Context) RuntimeRecoveryResponse {
	if service.ReadRuntimeRecoveryMessage == nil {
		return RuntimeRecoveryResponse{}
	}

	return RuntimeRecoveryResponse{Message: service.ReadRuntimeRecoveryMessage(ctx)}
}

// Deploy 在需要时通过管理员授权安装后台服务，核验实际运行状态后返回。
func (service *Service) Deploy(ctx context.Context) (DeployStatusResponse, error) {
	return service.runDeploy(ctx)
}

// GetPermissionStatus 读取 Sunshine 当前权限及是否需要重新授权。
func (service *Service) GetPermissionStatus(ctx context.Context) (PermissionStatusResponse, error) {
	return service.queryPermissionStatus(ctx)
}

// UpdatePermissionCheck 开始或取消本地检查，或请求重新启动 Sunshine。
func (service *Service) UpdatePermissionCheck(ctx context.Context, request UpdatePermissionCheckRequest) error {
	return service.updatePermissionCheck(ctx, request)
}

// OpenPermissionSettings 让实际采集进程发起原生权限请求。
func (service *Service) OpenPermissionSettings(ctx context.Context, request OpenPermissionSettingsRequest) error {
	return service.openSettings(ctx, request)
}

// AcknowledgeReauth 记录用户已知晓重新授权提示，之后不再重复提示。
func (service *Service) AcknowledgeReauth(ctx context.Context) error {
	return service.recordReauthAcknowledged(ctx)
}

// resolveReauthStatePath 获取当前用户的权限状态文件路径，取不到用户配置目录时退回临时目录。
func resolveReauthStatePath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = os.TempDir()
	}

	return filepath.Join(configDir, reauthStateDirName, reauthStateFileName)
}
