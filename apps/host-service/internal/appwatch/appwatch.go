// 应用包监视的公共常量、时钟接口、事件信号源接口与应用包标识校验
// 创建日期：2026-12-04
// 修改日期：2026-12-05

// Package appwatch 监视 DeskLink.app 是否被用户删除，等待期满后确认删除并交给清理执行器。
package appwatch

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DeleteConfirmWait 是应用包消失后的等待期，覆盖用户误删后立即放回的时间。
	DeleteConfirmWait = 60 * time.Second

	// PollInterval 是事件通知之外的轮询兜底间隔。
	PollInterval = 10 * time.Second

	// bundleIdentifierKey 是 Info.plist 中应用标识的键名。
	bundleIdentifierKey = "CFBundleIdentifier"
)

// ErrPlistUnsupported 表示 Info.plist 存在但格式无法解析，例如二进制 plist。
var ErrPlistUnsupported = errors.New("应用包的 Info.plist 格式无法解析")

// Timer 是可停止的单次定时器，测试用假实现替换。
type Timer interface {
	// Channel 获取到期信号通道。
	Channel() <-chan time.Time
	// Stop 停止定时器。
	Stop()
}

// Clock 提供当前时间与定时器，测试用假时钟替换。
type Clock interface {
	Now() time.Time
	NewTimer(duration time.Duration) Timer
}

// SystemClock 是基于系统时间的 Clock。
type SystemClock struct{}

// Now 获取系统当前时间。
func (SystemClock) Now() time.Time {
	return time.Now()
}

// NewTimer 创建系统定时器。
func (SystemClock) NewTimer(duration time.Duration) Timer {
	return systemTimer{timer: time.NewTimer(duration)}
}

// systemTimer 把 time.Timer 适配为 Timer。
type systemTimer struct {
	timer *time.Timer
}

// Channel 获取到期信号通道。
func (systemTimer systemTimer) Channel() <-chan time.Time {
	return systemTimer.timer.C
}

// Stop 停止定时器。
func (systemTimer systemTimer) Stop() {
	systemTimer.timer.Stop()
}

// EventSource 在监视路径附近的文件系统发生变化时发出信号，信号只表示"需要重新检查"。
type EventSource interface {
	// Signals 获取变化信号通道，纯轮询的实现返回永不发送的通道。
	Signals() <-chan struct{}
	// Watch 切换监视的应用包路径，路径为空表示暂不监视。
	Watch(appPath string) error
	// Close 释放监视资源。
	Close() error
}

// pollOnlySource 是不产生任何信号的 EventSource，检查完全依赖 PollInterval 轮询。
type pollOnlySource struct{}

// Signals 返回永不发送的通道。
func (pollOnlySource) Signals() <-chan struct{} {
	return nil
}

// Watch 不做任何事。
func (pollOnlySource) Watch(string) error {
	return nil
}

// Close 不做任何事。
func (pollOnlySource) Close() error {
	return nil
}

// ReadBundleIdentifier 读取应用包 Contents/Info.plist 中的 CFBundleIdentifier。
// 文件不存在返回 os.ErrNotExist，格式无法解析返回 ErrPlistUnsupported。
func ReadBundleIdentifier(appPath string) (string, error) {
	infoPath := filepath.Join(appPath, "Contents", "Info.plist")

	content, err := os.ReadFile(infoPath)
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败: %w", infoPath, err)
	}

	identifier, err := parseBundleIdentifier(content)
	if err != nil {
		return "", fmt.Errorf("解析 %s: %w", infoPath, err)
	}

	return identifier, nil
}

// parseBundleIdentifier 从 XML 格式的 plist 内容中取出 CFBundleIdentifier 对应的字符串。
func parseBundleIdentifier(content []byte) (string, error) {
	decoder := xml.NewDecoder(strings.NewReader(string(content)))
	decoder.Strict = false

	isAfterKey := false

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("没有找到 %s: %w", bundleIdentifierKey, ErrPlistUnsupported)
		}

		if err != nil {
			return "", fmt.Errorf("读取 XML 失败 %w: %w", err, ErrPlistUnsupported)
		}

		start, isStart := token.(xml.StartElement)
		if !isStart {
			continue
		}

		if start.Name.Local == "key" {
			var keyName string

			err = decoder.DecodeElement(&keyName, &start)
			if err != nil {
				return "", fmt.Errorf("读取 key 失败 %w: %w", err, ErrPlistUnsupported)
			}

			isAfterKey = strings.TrimSpace(keyName) == bundleIdentifierKey

			continue
		}

		if !isAfterKey {
			continue
		}

		if start.Name.Local != "string" {
			isAfterKey = false

			continue
		}

		var identifier string

		err = decoder.DecodeElement(&identifier, &start)
		if err != nil {
			return "", fmt.Errorf("读取 string 失败 %w: %w", err, ErrPlistUnsupported)
		}

		return strings.TrimSpace(identifier), nil
	}
}

// hasTrashSegment 判断路径中是否有任一段为 .Trash 或 .Trashes。
func hasTrashSegment(path string) bool {
	segments := strings.Split(filepath.ToSlash(path), "/")
	for _, segment := range segments {
		if segment == ".Trash" || segment == ".Trashes" {
			return true
		}
	}

	return false
}
