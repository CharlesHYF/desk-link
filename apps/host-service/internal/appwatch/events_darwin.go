//go:build darwin

// macOS 平台基于 kqueue 的事件信号源，监视应用包及其父目录的变化
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package appwatch

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"

	"golang.org/x/sys/unix"
)

const (
	// wakeIdentifier 是用于唤醒事件循环的 EVFILT_USER 标识。
	wakeIdentifier = 1

	// vnodeNotes 是监视目录时关注的变化类型。
	vnodeNotes = unix.NOTE_WRITE | unix.NOTE_DELETE | unix.NOTE_RENAME
)

// kqueueSource 用 kqueue 监视应用包目录与它的父目录，父目录被删除后只靠轮询兜底。
type kqueueSource struct {
	logger    *slog.Logger
	kqueueFD  int
	signals   chan struct{}
	done      chan struct{}
	finished  chan struct{}
	mu        sync.Mutex
	watchedFD []int
	isClosed  bool
}

// newEventSource 创建 kqueue 信号源，kqueue 不可用时降级为纯轮询的信号源。
func newEventSource(logger *slog.Logger) EventSource {
	kqueueFD, err := unix.Kqueue()
	if err != nil {
		logger.Warn("创建 kqueue 失败，只使用轮询检查应用包", "error", err)

		return pollOnlySource{}
	}

	wakeChange := unix.Kevent_t{
		Ident:  wakeIdentifier,
		Filter: unix.EVFILT_USER,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
	}

	_, err = unix.Kevent(kqueueFD, []unix.Kevent_t{wakeChange}, nil, nil)
	if err != nil {
		_ = unix.Close(kqueueFD)

		logger.Warn("注册 kqueue 唤醒事件失败，只使用轮询检查应用包", "error", err)

		return pollOnlySource{}
	}

	source := &kqueueSource{
		logger:   logger,
		kqueueFD: kqueueFD,
		signals:  make(chan struct{}, 1),
		done:     make(chan struct{}),
		finished: make(chan struct{}),
	}

	go source.runLoop()

	return source
}

// Signals 获取变化信号通道，容量为 1，多次变化合并为一次信号。
func (source *kqueueSource) Signals() <-chan struct{} {
	return source.signals
}

// Watch 重新打开并监视应用包目录与它的父目录，路径不存在时跳过该路径。
func (source *kqueueSource) Watch(appPath string) error {
	source.mu.Lock()
	defer source.mu.Unlock()

	if source.isClosed {
		return errors.New("kqueue 信号源已关闭")
	}

	source.closeWatchedFDs()

	if appPath == "" {
		return nil
	}

	targets := []string{filepath.Dir(appPath), appPath}

	var firstErr error

	for _, target := range targets {
		err := source.watchPath(target)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}

// Close 停止事件循环并释放全部文件描述符，重复调用不报错。
func (source *kqueueSource) Close() error {
	source.mu.Lock()

	if source.isClosed {
		source.mu.Unlock()

		return nil
	}

	source.isClosed = true
	source.mu.Unlock()

	close(source.done)

	trigger := unix.Kevent_t{
		Ident:  wakeIdentifier,
		Filter: unix.EVFILT_USER,
		Fflags: unix.NOTE_TRIGGER,
	}

	_, err := unix.Kevent(source.kqueueFD, []unix.Kevent_t{trigger}, nil, nil)
	if err != nil {
		return fmt.Errorf("唤醒 kqueue 事件循环失败: %w", err)
	}

	<-source.finished

	source.mu.Lock()
	source.closeWatchedFDs()
	source.mu.Unlock()

	closeErr := unix.Close(source.kqueueFD)
	if closeErr != nil {
		return fmt.Errorf("关闭 kqueue 失败: %w", closeErr)
	}

	return nil
}

// watchPath 打开目标路径并注册 vnode 事件，路径不存在时只记录调试日志。
func (source *kqueueSource) watchPath(target string) error {
	fileDescriptor, err := unix.Open(target, unix.O_EVTONLY, 0)
	if errors.Is(err, unix.ENOENT) {
		source.logger.Debug("监视路径不存在，由轮询兜底", "path", target)

		return nil
	}

	if err != nil {
		return fmt.Errorf("打开监视路径 %s 失败: %w", target, err)
	}

	change := unix.Kevent_t{
		Ident:  uint64(fileDescriptor),
		Filter: unix.EVFILT_VNODE,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
		Fflags: vnodeNotes,
	}

	_, err = unix.Kevent(source.kqueueFD, []unix.Kevent_t{change}, nil, nil)
	if err != nil {
		_ = unix.Close(fileDescriptor)

		return fmt.Errorf("注册监视路径 %s 失败: %w", target, err)
	}

	source.watchedFD = append(source.watchedFD, fileDescriptor)

	return nil
}

// closeWatchedFDs 关闭当前监视的描述符，关闭后内核自动移除对应事件，调用方须持有 mu。
func (source *kqueueSource) closeWatchedFDs() {
	for _, fileDescriptor := range source.watchedFD {
		_ = unix.Close(fileDescriptor)
	}

	source.watchedFD = nil
}

// runLoop 阻塞读取 kqueue 事件并发出信号，收到唤醒事件且已关闭时退出。
func (source *kqueueSource) runLoop() {
	defer close(source.finished)

	events := make([]unix.Kevent_t, 8)

	for {
		count, err := unix.Kevent(source.kqueueFD, nil, events, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}

		if err != nil {
			source.logger.Warn("读取 kqueue 事件失败，事件监视停止，改由轮询兜底", "error", err)

			return
		}

		select {
		case <-source.done:
			return
		default:
		}

		hasVnodeEvent := false

		for index := 0; index < count; index++ {
			if events[index].Filter == unix.EVFILT_VNODE {
				hasVnodeEvent = true
			}
		}

		if !hasVnodeEvent {
			continue
		}

		select {
		case source.signals <- struct{}{}:
		default:
		}
	}
}
