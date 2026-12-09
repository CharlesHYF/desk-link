// 被控端连接码管理器，维护临时码、固定密码、输错锁定与本机确认
// 创建日期：2026-12-07
// 修改日期：2026-12-09

// Package connectcode 实现未登录场景下的临时连接码与固定密码校验。
package connectcode

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// SettingsFileName 是数据目录下保存固定密码哈希与确认开关的文件名。
const SettingsFileName = "connect-code.json"

// settingsFileMode 是设置文件权限，仅服务账号可读写。
const settingsFileMode = 0o600

// 防暴力尝试参数：同一来源连续输错 5 次锁定 5 分钟，全局 1 小时内累计输错 20 次暂停全部连接码连接。
const (
	maxSourceFailures = 5
	sourceLockPeriod  = 5 * time.Minute
	maxGlobalFailures = 20
	globalFailWindow  = time.Hour
)

// temporaryCodeDigits 是临时连接码的位数。
const temporaryCodeDigits = 6

// maxConcurrentVerifies 是同时进行 argon2id 核验的上限，限制并发输错时的内存占用。
const maxConcurrentVerifies = 2

// DefaultConfirmTimeout 是本机确认的默认等待时间，超时按拒绝处理。
const DefaultConfirmTimeout = 30 * time.Second

// storedSettings 是设置文件的内容。
type storedSettings struct {
	PasswordHash      string `json:"password_hash"`
	IsConfirmDisabled bool   `json:"is_confirm_disabled"`
	// IsLANConnectDisabled 取反保存，旧文件没有该字段时默认允许局域网连接码连接。
	IsLANConnectDisabled bool `json:"is_lan_connect_disabled"`
}

// Options 是管理器的构造参数。
type Options struct {
	// SettingsPath 为空时只在内存中保存。
	SettingsPath string
	// ConfirmTimeout 小于等于 0 时取默认 30 秒。
	ConfirmTimeout time.Duration
	// Now 为空时使用系统时钟，测试用于模拟时间流逝。
	Now func() time.Time
}

// Info 是界面展示的连接码状态。
type Info struct {
	TemporaryCode       string
	HasFixedPassword    bool
	IsConfirmRequired   bool
	IsSuspended         bool
	IsLANConnectAllowed bool
}

// ConfirmEvent 是本机确认请求的状态事件，IsResolved 为 true 表示请求已结束，界面应关闭弹窗。
// IsStateChanged 为 true 表示临时码或暂停状态已变化，界面应重新读取连接码状态，其余字段为空。
type ConfirmEvent struct {
	RequestID      string
	SourceHost     string
	ExpiresAt      time.Time
	IsResolved     bool
	IsStateChanged bool
}

// pendingConfirm 是等待本机用户响应的连接请求。
type pendingConfirm struct {
	event       ConfirmEvent
	decision    chan bool
	isResponded bool
}

// sourceRecord 是单个来源的输错记录。
type sourceRecord struct {
	failureCount int
	inFlight     int
	lockedUntil  time.Time
}

// Manager 实现 remoteapi.CredentialVerifier，并向本地接口提供设置与确认操作。
type Manager struct {
	settingsPath   string
	confirmTimeout time.Duration
	now            func() time.Time

	mu                sync.Mutex
	temporaryCode     string
	passwordHash      string
	isConfirmDisabled bool
	isLANDisabled     bool
	isSuspended       bool
	sources           map[string]*sourceRecord
	globalFailures    []time.Time
	pending           *pendingConfirm
	subscribers       map[chan ConfirmEvent]struct{}
	verifySlots       chan struct{}
}

// NewManager 创建管理器并读取设置文件，文件内容损坏时返回错误，不静默清除固定密码。
func NewManager(options Options) (*Manager, error) {
	manager := &Manager{
		settingsPath:   options.SettingsPath,
		confirmTimeout: options.ConfirmTimeout,
		now:            options.Now,
		sources:        make(map[string]*sourceRecord),
		subscribers:    make(map[chan ConfirmEvent]struct{}),
		verifySlots:    make(chan struct{}, maxConcurrentVerifies),
	}

	if manager.confirmTimeout <= 0 {
		manager.confirmTimeout = DefaultConfirmTimeout
	}

	if manager.now == nil {
		manager.now = time.Now
	}

	if err := manager.loadSettings(); err != nil {
		return nil, err
	}

	code, err := generateTemporaryCode()

	if err != nil {
		return nil, err
	}

	manager.temporaryCode = code

	return manager, nil
}

// GetInfo 返回当前连接码状态。
func (manager *Manager) GetInfo() Info {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	return Info{
		TemporaryCode:       manager.temporaryCode,
		HasFixedPassword:    manager.passwordHash != "",
		IsConfirmRequired:   !manager.isConfirmDisabled,
		IsSuspended:         manager.isSuspended,
		IsLANConnectAllowed: !manager.isLANDisabled,
	}
}

// IsLANConnectAllowed 返回是否允许局域网连接码连接，默认允许。
func (manager *Manager) IsLANConnectAllowed() bool {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	return !manager.isLANDisabled
}

// SetLANConnectAllowed 保存是否允许局域网连接码连接，保存失败时保持原值。
func (manager *Manager) SetLANConnectAllowed(isAllowed bool) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	previous := manager.isLANDisabled
	manager.isLANDisabled = !isAllowed

	if err := manager.saveSettingsLocked(); err != nil {
		manager.isLANDisabled = previous

		return err
	}

	return nil
}

// RefreshCode 生成新的临时码并返回。
func (manager *Manager) RefreshCode() (string, error) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	return manager.refreshCodeLocked()
}

// SetFixedPassword 校验并保存固定密码，已建立的会话不受影响。
func (manager *Manager) SetFixedPassword(password string) error {
	if err := validatePassword(password); err != nil {
		return err
	}

	hash, err := hashPassword(password)

	if err != nil {
		return err
	}

	manager.mu.Lock()
	defer manager.mu.Unlock()

	previous := manager.passwordHash
	manager.passwordHash = hash

	if err := manager.saveSettingsLocked(); err != nil {
		manager.passwordHash = previous

		return err
	}

	return nil
}

// ClearFixedPassword 清除固定密码。
func (manager *Manager) ClearFixedPassword() error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	previous := manager.passwordHash
	manager.passwordHash = ""

	if err := manager.saveSettingsLocked(); err != nil {
		manager.passwordHash = previous

		return err
	}

	return nil
}

// SetConfirmRequired 设置临时码连接是否需要本机确认。
func (manager *Manager) SetConfirmRequired(isRequired bool) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	previous := manager.isConfirmDisabled
	manager.isConfirmDisabled = !isRequired

	if err := manager.saveSettingsLocked(); err != nil {
		manager.isConfirmDisabled = previous

		return err
	}

	return nil
}

// Resume 由设备主人手动恢复被暂停的连接码连接，并清空全部输错记录。
func (manager *Manager) Resume() {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	manager.isSuspended = false
	manager.globalFailures = nil
	manager.sources = make(map[string]*sourceRecord)
	manager.broadcastLocked(ConfirmEvent{IsStateChanged: true})
}

// VerifyCredential 依次检查暂停与来源锁定、核验凭据；凭据匹配后先调用 checkConnectable，临时码在需要时再等待本机确认。
// 临时码不在这里更换，会话建立成功后由调用方调用 CompleteConnection。
func (manager *Manager) VerifyCredential(ctx context.Context, method desklinkv1.AuthMethod, credential string, remoteAddr string, checkConnectable func() error) error {
	sourceHost := parseHost(remoteAddr)

	if err := manager.reserveAttempt(sourceHost); err != nil {
		return err
	}

	isMatched, isConfirmNeeded, err := manager.matchCredential(ctx, method, credential)

	if err != nil {
		manager.releaseAttempt(sourceHost)

		return err
	}

	if !isMatched {
		return manager.recordFailure(sourceHost)
	}

	manager.recordSuccess(sourceHost)

	if checkConnectable != nil {
		if err := checkConnectable(); err != nil {
			return err
		}
	}

	if method == desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE && isConfirmNeeded {
		return manager.waitConfirm(ctx, sourceHost)
	}

	return nil
}

// CompleteConnection 在会话建立成功后调用，临时码连接据此更换临时码，固定密码连接不处理。
func (manager *Manager) CompleteConnection(method desklinkv1.AuthMethod) error {
	if method != desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE {
		return nil
	}

	_, err := manager.RefreshCode()

	return err
}

// WatchRequests 先推送当前等待中的确认请求，之后推送新请求与请求结束事件，ctx 取消后关闭通道。
func (manager *Manager) WatchRequests(ctx context.Context) <-chan ConfirmEvent {
	events := make(chan ConfirmEvent, 8)

	manager.mu.Lock()
	manager.subscribers[events] = struct{}{}

	if manager.pending != nil {
		events <- manager.pending.event
	}

	manager.mu.Unlock()

	go func() {
		<-ctx.Done()

		manager.mu.Lock()
		delete(manager.subscribers, events)
		manager.mu.Unlock()
		close(events)
	}()

	return events
}

// IsRequestPending 核验请求仍待答复且未过期。
func (manager *Manager) IsRequestPending(requestID string) bool {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	return manager.isRequestPendingLocked(requestID)
}

// RespondRequest 记录本机用户的决定，请求已结束或过期时返回 ErrUnknownRequest。
func (manager *Manager) RespondRequest(requestID string, isAllowed bool) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	if !manager.isRequestPendingLocked(requestID) {
		return ErrUnknownRequest
	}

	manager.pending.isResponded = true
	manager.pending.decision <- isAllowed

	return nil
}

// isRequestPendingLocked 使用持锁状态核验尚可接受答复的请求。
func (manager *Manager) isRequestPendingLocked(requestID string) bool {
	return manager.pending != nil && manager.pending.event.RequestID == requestID &&
		!manager.pending.isResponded && manager.pending.event.ExpiresAt.After(manager.now())
}

// reserveAttempt 检查连接码连接是否被暂停、来源是否被锁定，并为本次核验预占一个尝试名额。
// 已输错次数加上正在核验的次数达到上限时拒绝，避免同一来源并发输错绕过锁定。
func (manager *Manager) reserveAttempt(sourceHost string) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	if manager.isSuspended {
		return newSuspendedError()
	}

	record := manager.sources[sourceHost]
	now := manager.now()

	if record == nil {
		record = &sourceRecord{}
		manager.sources[sourceHost] = record
	}

	if now.Before(record.lockedUntil) {
		return newLockedError(ceilMinutes(record.lockedUntil.Sub(now)))
	}

	if record.failureCount+record.inFlight >= maxSourceFailures {
		return newLockedError(ceilMinutes(sourceLockPeriod))
	}

	record.inFlight++

	return nil
}

// releaseAttempt 归还预占的尝试名额，不计入输错也不清零。
func (manager *Manager) releaseAttempt(sourceHost string) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	record := manager.sources[sourceHost]

	if record == nil {
		return
	}

	if record.inFlight > 0 {
		record.inFlight--
	}

	manager.dropIdleRecordLocked(sourceHost, record)
}

// recordSuccess 在来源输对后归还名额并清零它的连续输错次数。
func (manager *Manager) recordSuccess(sourceHost string) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	record := manager.sources[sourceHost]

	if record == nil {
		return
	}

	if record.inFlight > 0 {
		record.inFlight--
	}

	record.failureCount = 0
	manager.dropIdleRecordLocked(sourceHost, record)
}

// dropIdleRecordLocked 删除没有输错记录、没有核验中请求且未锁定的来源记录，调用方必须已持有 mu。
func (manager *Manager) dropIdleRecordLocked(sourceHost string, record *sourceRecord) {
	if record.failureCount == 0 && record.inFlight == 0 && !manager.now().Before(record.lockedUntil) {
		delete(manager.sources, sourceHost)
	}
}

// matchCredential 在锁外做 argon2id 核验，返回是否匹配以及该次连接是否需要本机确认；等待核验名额时 ctx 取消则返回错误。
func (manager *Manager) matchCredential(ctx context.Context, method desklinkv1.AuthMethod, credential string) (bool, bool, error) {
	manager.mu.Lock()
	temporaryCode := manager.temporaryCode
	passwordHash := manager.passwordHash
	isConfirmNeeded := !manager.isConfirmDisabled
	manager.mu.Unlock()

	switch method {
	case desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE:
		isMatched := subtle.ConstantTimeCompare([]byte(credential), []byte(temporaryCode)) == 1

		return isMatched, isConfirmNeeded, nil
	case desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD:
		if passwordHash == "" {
			return false, false, nil
		}

		select {
		case manager.verifySlots <- struct{}{}:
		case <-ctx.Done():
			return false, false, ctx.Err()
		}

		defer func() { <-manager.verifySlots }()

		return verifyPassword(credential, passwordHash), false, nil
	default:
		return false, false, nil
	}
}

// recordFailure 归还预占名额并记录一次输错，达到来源上限时锁定，达到全局上限时暂停并刷新临时码，返回对应错误。
func (manager *Manager) recordFailure(sourceHost string) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	now := manager.now()
	record := manager.sources[sourceHost]

	if record == nil {
		record = &sourceRecord{}
		manager.sources[sourceHost] = record
	}

	if record.inFlight > 0 {
		record.inFlight--
	}

	if manager.isSuspended {
		return newSuspendedError()
	}

	record.failureCount++
	manager.globalFailures = append(manager.globalFailures, now)
	manager.dropExpiredGlobalFailures(now)

	if len(manager.globalFailures) >= maxGlobalFailures {
		manager.isSuspended = true
		manager.globalFailures = nil

		if _, err := manager.refreshCodeLocked(); err != nil {
			return err
		}

		return newSuspendedError()
	}

	if record.failureCount >= maxSourceFailures {
		record.failureCount = 0
		record.lockedUntil = now.Add(sourceLockPeriod)

		return newLockedError(ceilMinutes(sourceLockPeriod))
	}

	return newRejectedError(maxSourceFailures - record.failureCount)
}

// dropExpiredGlobalFailures 丢弃超出统计窗口的全局输错记录。
func (manager *Manager) dropExpiredGlobalFailures(now time.Time) {
	kept := manager.globalFailures[:0]

	for _, failedAt := range manager.globalFailures {
		if now.Sub(failedAt) < globalFailWindow {
			kept = append(kept, failedAt)
		}
	}

	manager.globalFailures = kept
}

// waitConfirm 向界面推送确认请求并等待本机用户响应，超时按拒绝处理；同一时刻只处理一个请求。
func (manager *Manager) waitConfirm(ctx context.Context, sourceHost string) error {
	requestID, err := generateRequestID()

	if err != nil {
		return err
	}

	request := &pendingConfirm{
		event: ConfirmEvent{
			RequestID:  requestID,
			SourceHost: sourceHost,
			ExpiresAt:  manager.now().Add(manager.confirmTimeout),
		},
		decision: make(chan bool, 1),
	}

	manager.mu.Lock()

	if manager.pending != nil {
		manager.mu.Unlock()

		return newDeniedError("对方正在处理另一个连接请求，请稍后再试")
	}

	manager.pending = request
	manager.broadcastLocked(request.event)
	manager.mu.Unlock()

	defer manager.finishConfirm(request)

	timer := time.NewTimer(manager.confirmTimeout)
	defer timer.Stop()

	select {
	case isAllowed := <-request.decision:
		if !isAllowed {
			return newDeniedError("对方拒绝了连接请求")
		}

		return nil
	case <-timer.C:
		return newTimeoutError()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// finishConfirm 清除等待中的请求并通知界面关闭弹窗。
func (manager *Manager) finishConfirm(request *pendingConfirm) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	manager.pending = nil
	resolved := request.event
	resolved.IsResolved = true
	manager.broadcastLocked(resolved)
}

// broadcastLocked 向全部订阅者推送事件，订阅者通道已满时丢弃，避免阻塞校验流程。
func (manager *Manager) broadcastLocked(event ConfirmEvent) {
	for subscriber := range manager.subscribers {
		select {
		case subscriber <- event:
		default:
		}
	}
}

// refreshCodeLocked 生成新的临时码并通知界面重新读取状态，调用方必须已持有 mu。
func (manager *Manager) refreshCodeLocked() (string, error) {
	code, err := generateTemporaryCode()

	if err != nil {
		return "", err
	}

	manager.temporaryCode = code
	manager.broadcastLocked(ConfirmEvent{IsStateChanged: true})

	return code, nil
}

// loadSettings 读取设置文件，文件不存在时使用默认值。
func (manager *Manager) loadSettings() error {
	if manager.settingsPath == "" {
		return nil
	}

	content, err := os.ReadFile(manager.settingsPath)

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("读取连接码设置失败: %w", err)
	}

	var settings storedSettings

	if err := json.Unmarshal(content, &settings); err != nil {
		return fmt.Errorf("连接码设置文件损坏: %w", err)
	}

	manager.passwordHash = settings.PasswordHash
	manager.isConfirmDisabled = settings.IsConfirmDisabled
	manager.isLANDisabled = settings.IsLANConnectDisabled

	return nil
}

// saveSettingsLocked 保存设置文件，调用方必须已持有 mu。
func (manager *Manager) saveSettingsLocked() error {
	if manager.settingsPath == "" {
		return nil
	}

	content, err := json.Marshal(storedSettings{
		PasswordHash:         manager.passwordHash,
		IsConfirmDisabled:    manager.isConfirmDisabled,
		IsLANConnectDisabled: manager.isLANDisabled,
	})

	if err != nil {
		return fmt.Errorf("编码连接码设置失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(manager.settingsPath), 0o700); err != nil {
		return fmt.Errorf("创建连接码设置目录失败: %w", err)
	}

	if err := os.WriteFile(manager.settingsPath, content, settingsFileMode); err != nil {
		return fmt.Errorf("保存连接码设置失败: %w", err)
	}

	return nil
}

// generateTemporaryCode 用密码学随机数生成 6 位数字码。
func generateTemporaryCode() (string, error) {
	limit := big.NewInt(1000000)
	number, err := rand.Int(rand.Reader, limit)

	if err != nil {
		return "", fmt.Errorf("生成临时连接码失败: %w", err)
	}

	return fmt.Sprintf("%0*d", temporaryCodeDigits, number.Int64()), nil
}

// generateRequestID 生成确认请求编号。
func generateRequestID() (string, error) {
	buffer := make([]byte, 8)

	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("生成确认请求编号失败: %w", err)
	}

	return hex.EncodeToString(buffer), nil
}

// parseHost 从 host:port 形式的来源地址取出主机部分，无法解析时原样返回。
func parseHost(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)

	if err != nil {
		return remoteAddr
	}

	return host
}

// ceilMinutes 把时长向上取整为分钟数，至少为 1。
func ceilMinutes(duration time.Duration) int {
	minutes := int((duration + time.Minute - 1) / time.Minute)

	if minutes < 1 {
		return 1
	}

	return minutes
}
