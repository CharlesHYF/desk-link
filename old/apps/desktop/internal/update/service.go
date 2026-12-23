// 桌面应用自动更新服务，向 Wails 前端暴露检查、更新与自动检查开关
// 创建日期：2026-12-07
// 修改日期：2026-12-09

// Package update 把共享更新器接入桌面应用：本机会话探测、平台安装器选择与 Wails 绑定。
package update

import (
	"context"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/packages/core/updater"
)

// EventStatusChanged 是更新状态变化时推送给前端的事件名。
const EventStatusChanged = "update:status"

// Emitter 向前端推送事件，由 Wails 的事件管理器实现。
type Emitter interface {
	Emit(name string, data ...any) bool
}

// Service 是 Wails 绑定服务，绑定名为 update.Service.<方法>。
type Service struct {
	updater *updater.Updater
	emitter Emitter

	// Sessions 记录本机作为控制端的会话，控制端连接建立时 Begin，结束时调用返回的函数。
	Sessions *updater.SessionCounter
}

// NewService 用注入的更新器选项创建服务，选项里的 OnChange 由服务接管用于推送事件。
func NewService(options updater.Options, emitter Emitter, sessions *updater.SessionCounter) (*Service, error) {
	service := &Service{emitter: emitter, Sessions: sessions}

	options.OnChange = service.publishStatus

	core, err := updater.New(options)
	if err != nil {
		return nil, fmt.Errorf("创建更新器失败: %w", err)
	}

	service.updater = core

	return service, nil
}

// ServiceStartup 在应用启动时开始自动检查。
func (service *Service) ServiceStartup(_ context.Context, _ application.ServiceOptions) error {
	service.updater.Start()

	return nil
}

// ServiceShutdown 在应用退出时停止后台任务。
func (service *Service) ServiceShutdown() error {
	service.updater.Cancel()

	return nil
}

// PrepareQuit 取消更新后台任务并等待其退出。
func PrepareQuit(service *Service) {
	service.updater.Close()
}

// GetUpdateStatus 获取当前更新状态。
func (service *Service) GetUpdateStatus() updater.Status {
	return service.updater.GetStatus()
}

// CheckUpdate 立即检查一次更新，不受自动检查开关影响。
func (service *Service) CheckUpdate(ctx context.Context) (updater.Status, error) {
	return service.updater.CheckNow(ctx)
}

// StartUpdate 下载并安装已发现的新版本，会话进行中时下载后等待会话结束再安装。
func (service *Service) StartUpdate() error {
	return service.updater.StartUpdate()
}

// SetAutoCheck 设置是否每 24 小时自动检查更新。
func (service *Service) SetAutoCheck(isEnabled bool) error {
	return service.updater.SetAutoCheck(isEnabled)
}

// publishStatus 把状态快照推送给前端，没有事件接收方时忽略。
func (service *Service) publishStatus(status updater.Status) {
	if service.emitter == nil {
		return
	}

	service.emitter.Emit(EventStatusChanged, status)
}
