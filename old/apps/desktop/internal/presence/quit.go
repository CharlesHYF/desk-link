// 协调桌面明确退出的异步停止、核验与重试
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package presence

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// QuitOptions 定义桌面关闭与后台停止的依赖。
type QuitOptions struct {
	OnBegin      func()
	CloseDesktop func(context.Context) error
	StopCore     func(context.Context) error
	OnFailed     func(error)
	OnStopped    func()
}

type quitPhase int

const (
	quitRunning quitPhase = iota
	quitStopping
	quitFailed
	quitClosing
	desktopStopTimeout = 8 * time.Second
	quitTimeout        = 45 * time.Second
)

// QuitCoordinator 在后台停止自有资源，只在核验成功时允许原生退出。
type QuitCoordinator struct {
	mutex            sync.Mutex
	options          QuitOptions
	phase            quitPhase
	isDesktopStopped bool
	isCoreStopped    bool
}

// NewQuitCoordinator 创建退出协调器，不改变当前运行状态。
func NewQuitCoordinator(options QuitOptions) *QuitCoordinator {
	return &QuitCoordinator{options: options}
}

// RequestQuit 开始或重试退出，同一时间只执行一次。
func (coordinator *QuitCoordinator) RequestQuit() {
	coordinator.mutex.Lock()
	defer coordinator.mutex.Unlock()

	if coordinator.phase == quitStopping || coordinator.phase == quitClosing {
		return
	}

	coordinator.phase = quitStopping
	if coordinator.options.OnBegin != nil {
		coordinator.options.OnBegin()
	}

	go coordinator.stop()
}

// CanClose 核验正常退出是否已获得最终关闭许可。
func (coordinator *QuitCoordinator) CanClose() bool {
	coordinator.mutex.Lock()
	defer coordinator.mutex.Unlock()

	return coordinator.phase == quitClosing
}

// CanRestore 核验本桌面实例是否仍允许发起业务恢复。
func (coordinator *QuitCoordinator) CanRestore() bool {
	coordinator.mutex.Lock()
	defer coordinator.mutex.Unlock()

	return coordinator.phase == quitRunning
}

// HasFailed 返回当前尝试是否已经结束并等待重试。
func (coordinator *QuitCoordinator) HasFailed() bool {
	coordinator.mutex.Lock()
	defer coordinator.mutex.Unlock()

	return coordinator.phase == quitFailed
}

func (coordinator *QuitCoordinator) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), quitTimeout)
	defer cancel()

	var stopDesktopErr error
	if !coordinator.isDesktopStopped {
		desktopCtx, cancelDesktop := context.WithTimeout(ctx, desktopStopTimeout)
		stopDesktopErr = coordinator.options.CloseDesktop(desktopCtx)
		cancelDesktop()

		if stopDesktopErr == nil {
			coordinator.isDesktopStopped = true
		} else {
			stopDesktopErr = fmt.Errorf("停止桌面资源失败: %w", stopDesktopErr)
		}
	}

	var stopCoreErr error
	if !coordinator.isCoreStopped {
		stopCoreErr = coordinator.options.StopCore(ctx)

		if stopCoreErr == nil {
			coordinator.isCoreStopped = true
		} else {
			stopCoreErr = fmt.Errorf("停止后台服务失败: %w", stopCoreErr)
		}
	}

	if stopErr := errors.Join(stopDesktopErr, stopCoreErr); stopErr != nil {
		coordinator.mutex.Lock()
		coordinator.phase = quitFailed
		coordinator.mutex.Unlock()
		coordinator.options.OnFailed(stopErr)

		return
	}

	coordinator.mutex.Lock()
	coordinator.phase = quitClosing
	coordinator.mutex.Unlock()
	coordinator.options.OnStopped()
}
