// 桌面应用 macOS 部署与权限服务，向 Wails 前端暴露绑定方法
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package setup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

// reauthStateDirName 是用户配置目录下保存权限状态的目录名。
const reauthStateDirName = "DeskLink"

// reauthStateFileName 是权限状态文件名。
const reauthStateFileName = "permission-state.json"

// Service 是 Wails 绑定服务，全部外部依赖可注入，绑定名为 setup.Service.<方法>。
type Service struct {
	Layout             macdeploy.Layout
	Runner             macdeploy.CommandRunner
	PermissionProbe    PermissionProbe
	ReauthStore        ReauthStore
	BundlePathResolver BundlePathResolver
	GOOS               string
	GetVersion         func() string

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
		Layout:             layout,
		Runner:             macdeploy.ExecRunner{},
		PermissionProbe:    newSystemPermissionProbe(),
		ReauthStore:        NewFileReauthStore(resolveReauthStatePath()),
		BundlePathResolver: ExecutableBundleResolver{},
		GOOS:               runtime.GOOS,
		GetVersion:         version.Get,
	}
}

// GetDeployStatus 查询后台服务的部署状态。
func (service *Service) GetDeployStatus(ctx context.Context) (DeployStatusResponse, error) {
	return service.queryDeployStatus(ctx)
}

// Deploy 弹出管理员授权并部署后台服务，成功后返回重新查询的状态。
func (service *Service) Deploy(ctx context.Context) (DeployStatusResponse, error) {
	return service.runDeploy(ctx)
}

// GetPermissionStatus 检测屏幕录制与辅助功能权限，并判定更新后是否需要重新授权。
func (service *Service) GetPermissionStatus(ctx context.Context) (PermissionStatusResponse, error) {
	return service.queryPermissionStatus(ctx)
}

// OpenPermissionSettings 打开系统设置中对应的权限页。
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
