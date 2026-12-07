// 被控端会话的创建、令牌校验、租约回收与结束，同一时刻只允许一个会话
// 创建日期：2026-12-04
// 修改日期：2026-12-07

// Package session 管理被控端的当前会话与会话令牌。
package session

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// DefaultLeaseDuration 是会话租约时间，控制端异常断开后超过该时间没有任何会话内调用即回收会话。
const DefaultLeaseDuration = 30 * time.Second

// randomIDByteLength 是会话编号的随机字节数。
const randomIDByteLength = 16

// tokenByteLength 是会话令牌的随机字节数，十六进制编码后为 64 个字符。
const tokenByteLength = 32

// ErrSessionActive 表示已经有一个会话在进行，新会话被拒绝。
var ErrSessionActive = errors.New("已有会话在进行")

// ErrSessionNotFound 表示要结束的会话不存在。
var ErrSessionNotFound = errors.New("会话不存在")

// Session 是一次被控会话。
type Session struct {
	ID         string
	Token      string
	ClientID   string
	ClientName string
	// PeerHost 是申请会话时的来源主机，同一设备重连时用它确认身份。
	PeerHost string
	// IsPairingRevocable 表示会话由连接码或固定密码建立，结束时应取消该控制端的配对。
	IsPairingRevocable bool
}

// Manager 保存当前会话，令牌只存在内存里，服务重启后全部失效。
type Manager struct {
	mu             sync.Mutex
	current        *Session
	currentEnded   chan struct{}
	lastSeenAt     time.Time
	leaseDuration  time.Duration
	now            func() time.Time
	endHandler     func(Session)
	replaceHandler func(replaced Session, opened Session)
}

// NewManager 创建没有会话的管理器，租约时间为 DefaultLeaseDuration。
func NewManager() *Manager {
	return NewManagerWithLease(DefaultLeaseDuration, time.Now)
}

// NewManagerWithLease 创建指定租约时间与时钟的管理器，测试用它控制时间。
func NewManagerWithLease(leaseDuration time.Duration, now func() time.Time) *Manager {
	return &Manager{
		leaseDuration: leaseDuration,
		now:           now,
	}
}

// GetLeaseDuration 返回会话租约时间。
func (manager *Manager) GetLeaseDuration() time.Duration {
	return manager.leaseDuration
}

// SetEndHandler 设置会话结束处理函数，End、租约过期回收各调用一次，同一设备重连替换旧会话不调用。
// 处理函数在锁外由触发结束的调用方同步执行，传 nil 取消。
func (manager *Manager) SetEndHandler(handler func(Session)) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	manager.endHandler = handler
}

// SetReplaceHandler 设置同一设备重连替换旧会话时的处理函数，参数为被替换的旧会话与新会话。
// 处理函数在锁外由 Open 的调用方同步执行，传 nil 取消。
func (manager *Manager) SetReplaceHandler(handler func(replaced Session, opened Session)) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	manager.replaceHandler = handler
}

// RunExpiryCheck 每隔 interval 回收一次已过租约的会话，阻塞到 ctx 取消，interval 小于等于 0 时直接返回。
func (manager *Manager) RunExpiryCheck(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			manager.GetActive()
		case <-ctx.Done():
			return
		}
	}
}

// Open 创建新会话。
// 已有会话时，同一 client_id 且来源主机相同视为同一设备重连并替换旧会话，否则返回 ErrSessionActive。
func (manager *Manager) Open(clientID string, clientName string, peerHost string) (Session, error) {
	var ended []Session
	var replaced *Session
	var opened Session

	defer func() {
		manager.notifyEnded(ended)
		manager.notifyReplaced(replaced, opened)
	}()

	manager.mu.Lock()
	defer manager.mu.Unlock()

	ended = manager.expireLocked(ended)

	if manager.current != nil && !isSameDevice(*manager.current, clientID, peerHost) {
		return Session{}, ErrSessionActive
	}

	sessionID, err := generateHex(randomIDByteLength)

	if err != nil {
		return Session{}, err
	}

	token, err := generateHex(tokenByteLength)

	if err != nil {
		return Session{}, err
	}

	if manager.current != nil {
		replacedSession := *manager.current
		replaced = &replacedSession
	}

	opened = Session{
		ID:         sessionID,
		Token:      token,
		ClientID:   clientID,
		ClientName: clientName,
		PeerHost:   peerHost,
	}
	manager.clearCurrentLocked()
	manager.current = &opened
	manager.currentEnded = make(chan struct{})
	manager.lastSeenAt = manager.now()

	return opened, nil
}

// MarkPairingRevocable 把当前会话标记为结束时取消配对，会话已不是当前会话时返回 false。
func (manager *Manager) MarkPairingRevocable(sessionID string) bool {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	if manager.current == nil || manager.current.ID != sessionID {
		return false
	}

	manager.current.IsPairingRevocable = true

	return true
}

// CheckOpenable 检查 Open 是否会成功，已有其他设备的会话时返回 ErrSessionActive，不创建会话。
func (manager *Manager) CheckOpenable(clientID string, peerHost string) error {
	var ended []Session

	defer func() {
		manager.notifyEnded(ended)
	}()

	manager.mu.Lock()
	defer manager.mu.Unlock()

	ended = manager.expireLocked(ended)

	if manager.current != nil && !isSameDevice(*manager.current, clientID, peerHost) {
		return ErrSessionActive
	}

	return nil
}

// ValidateToken 用常量时间比较校验令牌，通过时返回对应会话并续约，已过租约的会话先回收。
func (manager *Manager) ValidateToken(token string) (Session, bool) {
	var ended []Session

	defer func() {
		manager.notifyEnded(ended)
	}()

	manager.mu.Lock()
	defer manager.mu.Unlock()

	ended = manager.expireLocked(ended)

	if manager.current == nil || token == "" {
		return Session{}, false
	}

	if subtle.ConstantTimeCompare([]byte(token), []byte(manager.current.Token)) != 1 {
		return Session{}, false
	}

	manager.lastSeenAt = manager.now()

	return *manager.current, true
}

// GetActive 返回当前会话，没有会话或已过租约时第二个返回值为 false，不续约。
func (manager *Manager) GetActive() (Session, bool) {
	var ended []Session

	defer func() {
		manager.notifyEnded(ended)
	}()

	manager.mu.Lock()
	defer manager.mu.Unlock()

	ended = manager.expireLocked(ended)

	if manager.current == nil {
		return Session{}, false
	}

	return *manager.current, true
}

// End 结束指定会话并使令牌失效，编号与当前会话不符时返回 ErrSessionNotFound。
func (manager *Manager) End(sessionID string) error {
	var ended []Session

	defer func() {
		manager.notifyEnded(ended)
	}()

	manager.mu.Lock()
	defer manager.mu.Unlock()

	ended = manager.expireLocked(ended)

	if manager.current == nil || manager.current.ID != sessionID {
		return ErrSessionNotFound
	}

	ended = append(ended, *manager.current)
	manager.clearCurrentLocked()

	return nil
}

// WatchEnd 返回指定会话结束时关闭的通道，会话已结束或不是当前会话时返回已关闭的通道。
// 回收过期租约发生在下一次访问时，监听方需要定期调用 GetActive 触发回收。
func (manager *Manager) WatchEnd(sessionID string) <-chan struct{} {
	var endedSessions []Session

	defer func() {
		manager.notifyEnded(endedSessions)
	}()

	manager.mu.Lock()
	defer manager.mu.Unlock()

	endedSessions = manager.expireLocked(endedSessions)

	if manager.current != nil && manager.current.ID == sessionID {
		return manager.currentEnded
	}

	ended := make(chan struct{})
	close(ended)

	return ended
}

// expireLocked 回收已过租约的会话并把它追加到 ended 后返回，调用方必须持有锁。
func (manager *Manager) expireLocked(ended []Session) []Session {
	if manager.current == nil {
		return ended
	}

	if manager.now().Sub(manager.lastSeenAt) <= manager.leaseDuration {
		return ended
	}

	ended = append(ended, *manager.current)
	manager.clearCurrentLocked()

	return ended
}

// notifyEnded 在锁外对每个已结束的会话调用一次结束处理函数。
func (manager *Manager) notifyEnded(ended []Session) {
	if len(ended) == 0 {
		return
	}

	manager.mu.Lock()
	handler := manager.endHandler
	manager.mu.Unlock()

	if handler == nil {
		return
	}

	for _, endedSession := range ended {
		handler(endedSession)
	}
}

// notifyReplaced 在锁外对被替换的旧会话调用一次替换处理函数，没有被替换的会话时不调用。
func (manager *Manager) notifyReplaced(replaced *Session, opened Session) {
	if replaced == nil || opened.ID == "" {
		return
	}

	manager.mu.Lock()
	handler := manager.replaceHandler
	manager.mu.Unlock()

	if handler == nil {
		return
	}

	handler(*replaced, opened)
}

// clearCurrentLocked 清除当前会话并关闭结束通道，调用方必须持有锁。
func (manager *Manager) clearCurrentLocked() {
	if manager.current == nil {
		return
	}

	close(manager.currentEnded)
	manager.current = nil
	manager.currentEnded = nil
}

// isSameDevice 判断新申请是否来自当前会话的同一台设备。
func isSameDevice(current Session, clientID string, peerHost string) bool {
	return clientID != "" && peerHost != "" && current.ClientID == clientID && current.PeerHost == peerHost
}

// generateHex 生成指定字节数的随机十六进制串。
func generateHex(byteLength int) (string, error) {
	buffer := make([]byte, byteLength)

	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("生成随机标识失败: %w", err)
	}

	return hex.EncodeToString(buffer), nil
}
