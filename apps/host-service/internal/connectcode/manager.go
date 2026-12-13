// 被控端凭据管理器，维护设备 ID、临时验证码、固定密码、验证方式、挑战-响应核验、输错锁定与本机确认
// 创建日期：2026-12-07
// 修改日期：2026-12-12

// Package connectcode 实现未登录场景下按设备 ID 连接时的临时验证码与固定密码校验。
package connectcode

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// SettingsFileName 是数据目录下保存固定密码哈希、验证方式与确认开关的文件名。
const SettingsFileName = "connect-code.json"

// settingsFileMode 是设置文件权限，仅服务账号可读写。
const settingsFileMode = 0o600

// 防暴力尝试参数：同一来源连续 5 次锁 5 分钟、24 小时累计 10 次锁 30 分钟，全局 1 小时 20 次暂停。
const (
	maxConsecutiveFailures = 5
	consecutiveLockPeriod  = 5 * time.Minute
	maxTotalFailures       = 10
	totalLockPeriod        = 30 * time.Minute
	totalFailWindow        = 24 * time.Hour
	maxGlobalFailures      = 20
	globalFailWindow       = time.Hour
)

// 已失效验证码的保留规则：最近 3 个，各保留 10 分钟，用于提示验证码已过期。
const (
	maxRetiredCodes   = 3
	retiredCodePeriod = 10 * time.Minute
)

// 质询参数：60 秒有效，每个来源最多 4 个未使用的质询，全部来源合计最多 64 个。
const (
	challengeLifetime      = 60 * time.Second
	maxChallengesPerSource = 4
	maxChallengesTotal     = 64
	challengeIDBytes       = 16
	challengeNonceBytes    = 32
	challengeSaltBytes     = 16
)

// confirmRequestIDBytes 是本机确认请求编号的随机字节数。
const confirmRequestIDBytes = 8

// 设置文件里验证方式的文本取值。
const (
	verificationModeTemp    = "temporary_code"
	verificationModeFixed   = "fixed_password"
	verificationModeAnyText = "any"
)

// DefaultConfirmTimeout 是本机确认的默认等待时间，超时按拒绝处理。
const DefaultConfirmTimeout = 30 * time.Second

// storedSettings 是设置文件的内容。
type storedSettings struct {
	PasswordHash      string `json:"password_hash"`
	IsConfirmDisabled bool   `json:"is_confirm_disabled"`
	// IsLANConnectDisabled 取反保存，旧文件没有该字段时默认允许局域网连接码连接。
	IsLANConnectDisabled bool `json:"is_lan_connect_disabled"`
	// VerificationMode 为空表示旧版文件，读取时按是否有固定密码推导。
	VerificationMode string `json:"verification_mode,omitempty"`
}

// Options 是管理器的构造参数。
type Options struct {
	// SettingsPath 为空时只在内存中保存。
	SettingsPath string
	// DeviceCodePath 为空时每次创建管理器都生成新的设备 ID，只用于测试。
	DeviceCodePath string
	// ConfirmTimeout 小于等于 0 时取默认 30 秒。
	ConfirmTimeout time.Duration
	// Now 为空时使用系统时钟，测试用于模拟时间流逝。
	Now func() time.Time
}

// Info 是界面展示的凭据状态。
type Info struct {
	DeviceCode          string
	TemporaryCode       string
	VerificationMode    desklinkv1.VerificationMode
	HasFixedPassword    bool
	IsConfirmRequired   bool
	IsSuspended         bool
	IsLANConnectAllowed bool
}

// ConfirmEvent 是本机确认请求的状态事件，IsResolved 为 true 表示请求已结束，界面应关闭弹窗。
// IsStateChanged 为 true 表示验证码、验证方式或暂停状态已变化，界面应重新读取状态，其余字段为空。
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
	consecutiveFailures int
	totalFailures       int
	totalSince          time.Time
	inFlight            int
	lockedUntil         time.Time
}

// retiredCode 是刷新掉的验证码摘要及其保留截止时间。
type retiredCode struct {
	digest    [sha256.Size]byte
	expiresAt time.Time
}

// challengeRecord 是一个未使用的质询及其来源。
type challengeRecord struct {
	challenge  remoteapi.AuthChallenge
	sourceHost string
	clientID   string
	expiresAt  time.Time
}

// credentialSnapshot 是核验时在锁内读取的凭据状态。
type credentialSnapshot struct {
	deviceCode      string
	mode            desklinkv1.VerificationMode
	codeDigest      [sha256.Size]byte
	retiredDigests  [][sha256.Size]byte
	passwordKey     []byte
	isConfirmNeeded bool
}

// Manager 实现 remoteapi.CredentialVerifier，并向本地接口提供设置与确认操作。
type Manager struct {
	settingsPath   string
	confirmTimeout time.Duration
	now            func() time.Time
	deviceCode     string

	mu                sync.Mutex
	temporaryCode     string
	codeDigest        [sha256.Size]byte
	retiredCodes      []retiredCode
	passwordHash      string
	mode              desklinkv1.VerificationMode
	isConfirmDisabled bool
	isLANDisabled     bool
	isSuspended       bool
	sources           map[string]*sourceRecord
	globalFailures    []time.Time
	challenges        map[string]*challengeRecord
	pending           *pendingConfirm
	subscribers       map[chan ConfirmEvent]struct{}
}

var _ remoteapi.CredentialVerifier = (*Manager)(nil)

// NewManager 创建管理器，读取设备 ID 与设置文件；设置文件损坏时返回错误，不静默清除固定密码。
func NewManager(options Options) (*Manager, error) {
	manager := &Manager{
		settingsPath:   options.SettingsPath,
		confirmTimeout: options.ConfirmTimeout,
		now:            options.Now,
		mode:           desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE,
		sources:        make(map[string]*sourceRecord),
		challenges:     make(map[string]*challengeRecord),
		subscribers:    make(map[chan ConfirmEvent]struct{}),
	}

	if manager.confirmTimeout <= 0 {
		manager.confirmTimeout = DefaultConfirmTimeout
	}

	if manager.now == nil {
		manager.now = time.Now
	}

	deviceCode, err := loadDeviceCode(options.DeviceCodePath)

	if err != nil {
		return nil, err
	}

	manager.deviceCode = deviceCode

	if err := manager.loadSettings(); err != nil {
		return nil, err
	}

	code, err := generateVerificationCode()

	if err != nil {
		return nil, err
	}

	manager.setCodeLocked(code)

	return manager, nil
}

// loadDeviceCode 按路径读取或生成设备 ID，路径为空时只生成不保存。
func loadDeviceCode(path string) (string, error) {
	if path == "" {
		return generateDeviceCodeFrom(rand.Reader)
	}

	return LoadOrCreateDeviceCode(path)
}

// GetDeviceCode 返回本机 9 位设备 ID。
func (manager *Manager) GetDeviceCode() string {
	return manager.deviceCode
}

// GetInfo 返回当前凭据状态。
func (manager *Manager) GetInfo() Info {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	return Info{
		DeviceCode:          manager.deviceCode,
		TemporaryCode:       manager.temporaryCode,
		VerificationMode:    manager.mode,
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

// RefreshCode 生成新的临时验证码并返回，旧验证码的摘要保留 10 分钟用于提示已过期。
func (manager *Manager) RefreshCode() (string, error) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	return manager.refreshCodeLocked()
}

// SetFixedPassword 校验并保存固定密码，已建立的会话与验证方式不受影响。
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

// ClearFixedPassword 清除固定密码，并把验证方式改回仅使用临时验证码。
func (manager *Manager) ClearFixedPassword() error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	previousHash := manager.passwordHash
	previousMode := manager.mode
	manager.passwordHash = ""
	manager.mode = desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE

	if err := manager.saveSettingsLocked(); err != nil {
		manager.passwordHash = previousHash
		manager.mode = previousMode

		return err
	}

	if previousMode != manager.mode {
		manager.broadcastLocked(ConfirmEvent{IsStateChanged: true})
	}

	return nil
}

// SetVerificationMode 保存验证方式，没有固定密码时只能选仅使用临时验证码。
func (manager *Manager) SetVerificationMode(mode desklinkv1.VerificationMode) error {
	if !isKnownMode(mode) {
		return ErrInvalidVerificationMode
	}

	manager.mu.Lock()
	defer manager.mu.Unlock()

	if isPasswordAllowed(mode) && manager.passwordHash == "" {
		return ErrPasswordRequired
	}

	previous := manager.mode
	manager.mode = mode

	if err := manager.saveSettingsLocked(); err != nil {
		manager.mode = previous

		return err
	}

	manager.broadcastLocked(ConfirmEvent{IsStateChanged: true})

	return nil
}

// SetConfirmRequired 设置临时验证码连接是否需要本机确认。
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

// Resume 由设备主人手动恢复被暂停的验证码连接，并清空全部输错记录。
func (manager *Manager) Resume() {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	manager.isSuspended = false
	manager.globalFailures = nil
	manager.sources = make(map[string]*sourceRecord)
	manager.broadcastLocked(ConfirmEvent{IsStateChanged: true})
}

// CreateChallenge 为来源创建一次性质询，暂停、来源锁定或未使用的质询过多时返回错误。
func (manager *Manager) CreateChallenge(remoteAddr string, clientID string) (remoteapi.AuthChallenge, error) {
	sourceHost := parseHost(remoteAddr)
	challengeID, err := readRandomBytes(challengeIDBytes)

	if err != nil {
		return remoteapi.AuthChallenge{}, err
	}

	nonce, err := readRandomBytes(challengeNonceBytes)

	if err != nil {
		return remoteapi.AuthChallenge{}, err
	}

	salt, err := readRandomBytes(challengeSaltBytes)

	if err != nil {
		return remoteapi.AuthChallenge{}, err
	}

	manager.mu.Lock()
	defer manager.mu.Unlock()

	now := manager.now()

	if err := manager.checkSourceLocked(sourceHost, now); err != nil {
		return remoteapi.AuthChallenge{}, err
	}

	manager.dropExpiredChallengesLocked(now)

	if len(manager.challenges) >= maxChallengesTotal || manager.countSourceChallengesLocked(sourceHost) >= maxChallengesPerSource {
		return remoteapi.AuthChallenge{}, newChallengeBusyError()
	}

	challenge := remoteapi.AuthChallenge{
		ChallengeID:    hex.EncodeToString(challengeID),
		Nonce:          nonce,
		Salt:           salt,
		HostDeviceCode: manager.deviceCode,
		Mode:           manager.mode,
		ExpiresIn:      challengeLifetime,
	}

	if parsed, isParsed := parsePasswordHash(manager.passwordHash); isParsed && isPasswordAllowed(manager.mode) {
		params := parsed.params
		challenge.PasswordKDF = &params
	}

	manager.challenges[challenge.ChallengeID] = &challengeRecord{
		challenge:  challenge,
		sourceHost: sourceHost,
		clientID:   clientID,
		expiresAt:  now.Add(challengeLifetime),
	}

	return challenge, nil
}

// VerifyCredential 依次检查暂停与来源锁定、取出质询、按验证方式核验校验值；匹配后调用 checkConnectable，临时验证码在需要时再等待本机确认。
func (manager *Manager) VerifyCredential(ctx context.Context, request remoteapi.CredentialRequest, checkConnectable func() error) (desklinkv1.AuthMethod, error) {
	unspecified := desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED
	sourceHost := parseHost(request.RemoteAddr)

	if err := manager.reserveAttempt(sourceHost); err != nil {
		return unspecified, err
	}

	challenge, snapshot, isFound := manager.takeChallenge(request.ChallengeID, sourceHost, request.ClientID)

	if !isFound {
		manager.releaseAttempt(sourceHost)

		return unspecified, newChallengeInvalidError()
	}

	transcript := authproof.Transcript{
		ChallengeID:    challenge.ChallengeID,
		Nonce:          challenge.Nonce,
		HostDeviceCode: snapshot.deviceCode,
		ClientID:       request.ClientID,
		ChannelBinding: request.ChannelBinding,
	}
	matched, isExpired := matchProofs(snapshot, challenge.Salt, transcript, request)

	if matched == unspecified {
		if isExpired {
			manager.releaseAttempt(sourceHost)

			return unspecified, newExpiredError()
		}

		return unspecified, manager.recordFailure(sourceHost)
	}

	manager.recordSuccess(sourceHost)

	if checkConnectable != nil {
		if err := checkConnectable(); err != nil {
			return unspecified, err
		}
	}

	if matched == desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE && snapshot.isConfirmNeeded {
		if err := manager.waitConfirm(ctx, sourceHost); err != nil {
			return unspecified, err
		}
	}

	return matched, nil
}

// matchProofs 按验证方式核验校验值，返回匹配的认证方式，以及临时验证码校验值是否与已失效的旧验证码匹配。
func matchProofs(snapshot credentialSnapshot, salt []byte, transcript authproof.Transcript, request remoteapi.CredentialRequest) (desklinkv1.AuthMethod, bool) {
	isExpired := false

	if isCodeAllowed(snapshot.mode) && len(request.CodeProof) > 0 {
		expected := authproof.ComputeCodeProof(snapshot.codeDigest, salt, transcript)

		if authproof.IsProofEqual(expected, request.CodeProof) {
			return desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, false
		}

		for _, retiredDigest := range snapshot.retiredDigests {
			retiredExpected := authproof.ComputeCodeProof(retiredDigest, salt, transcript)

			if authproof.IsProofEqual(retiredExpected, request.CodeProof) {
				isExpired = true
			}
		}
	}

	if isPasswordAllowed(snapshot.mode) && len(request.PasswordProof) > 0 && len(snapshot.passwordKey) > 0 {
		expected := authproof.ComputePasswordProof(snapshot.passwordKey, salt, transcript)

		if authproof.IsProofEqual(expected, request.PasswordProof) {
			return desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, false
		}
	}

	return desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED, isExpired
}

// takeChallenge 取出并删除质询，同时读取核验所需的凭据状态；质询不存在、过期、来源或客户端不符时第三个返回值为 false。
func (manager *Manager) takeChallenge(challengeID string, sourceHost string, clientID string) (remoteapi.AuthChallenge, credentialSnapshot, bool) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	now := manager.now()
	record, isFound := manager.challenges[challengeID]

	if !isFound {
		return remoteapi.AuthChallenge{}, credentialSnapshot{}, false
	}

	delete(manager.challenges, challengeID)

	if !now.Before(record.expiresAt) || record.sourceHost != sourceHost || record.clientID != clientID {
		return remoteapi.AuthChallenge{}, credentialSnapshot{}, false
	}

	snapshot := credentialSnapshot{
		deviceCode:      manager.deviceCode,
		mode:            manager.mode,
		codeDigest:      manager.codeDigest,
		isConfirmNeeded: !manager.isConfirmDisabled,
	}

	for _, retired := range manager.retiredCodes {
		if now.Before(retired.expiresAt) {
			snapshot.retiredDigests = append(snapshot.retiredDigests, retired.digest)
		}
	}

	if parsed, isParsed := parsePasswordHash(manager.passwordHash); isParsed {
		snapshot.passwordKey = parsed.key
	}

	return record.challenge, snapshot, true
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

// checkSourceLocked 检查是否暂停、来源是否被锁定或已达到输错上限，调用方必须已持有 mu。
func (manager *Manager) checkSourceLocked(sourceHost string, now time.Time) error {
	if manager.isSuspended {
		return newSuspendedError()
	}

	record := manager.sources[sourceHost]

	if record == nil {
		return nil
	}

	if now.Before(record.lockedUntil) {
		return newLockedError(ceilMinutes(record.lockedUntil.Sub(now)))
	}

	if record.getTotalFailures(now)+record.inFlight >= maxTotalFailures {
		return newLockedError(ceilMinutes(totalLockPeriod))
	}

	if record.consecutiveFailures+record.inFlight >= maxConsecutiveFailures {
		return newLockedError(ceilMinutes(consecutiveLockPeriod))
	}

	return nil
}

// reserveAttempt 检查暂停与来源锁定，并为本次核验预占一个尝试名额，避免同一来源并发输错绕过锁定。
func (manager *Manager) reserveAttempt(sourceHost string) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	if err := manager.checkSourceLocked(sourceHost, manager.now()); err != nil {
		return err
	}

	record := manager.sources[sourceHost]

	if record == nil {
		record = &sourceRecord{}
		manager.sources[sourceHost] = record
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

// recordSuccess 在来源输对后归还名额并清零连续输错次数，累计次数保留到统计窗口结束。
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

	record.consecutiveFailures = 0
	manager.dropIdleRecordLocked(sourceHost, record)
}

// dropIdleRecordLocked 删除没有输错记录、没有核验中请求且未锁定的来源记录，调用方必须已持有 mu。
func (manager *Manager) dropIdleRecordLocked(sourceHost string, record *sourceRecord) {
	now := manager.now()

	if record.consecutiveFailures == 0 && record.getTotalFailures(now) == 0 && record.inFlight == 0 && !now.Before(record.lockedUntil) {
		delete(manager.sources, sourceHost)
	}
}

// getTotalFailures 返回统计窗口内的累计输错次数，窗口已过时为 0。
func (record *sourceRecord) getTotalFailures(now time.Time) int {
	if record.totalFailures == 0 || now.Sub(record.totalSince) >= totalFailWindow {
		return 0
	}

	return record.totalFailures
}

// recordFailure 归还预占名额并记录一次输错，达到来源上限时锁定并刷新验证码，达到全局上限时暂停并刷新验证码，返回对应错误。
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

	if record.getTotalFailures(now) == 0 {
		record.totalFailures = 0
		record.totalSince = now
	}

	record.consecutiveFailures++
	record.totalFailures++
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

	lockPeriod := time.Duration(0)

	if record.totalFailures >= maxTotalFailures {
		lockPeriod = totalLockPeriod
	} else if record.consecutiveFailures >= maxConsecutiveFailures {
		lockPeriod = consecutiveLockPeriod
	}

	if lockPeriod > 0 {
		record.consecutiveFailures = 0

		if lockPeriod == totalLockPeriod {
			record.totalFailures = 0
		}

		record.lockedUntil = now.Add(lockPeriod)

		if _, err := manager.refreshCodeLocked(); err != nil {
			return err
		}

		return newLockedError(ceilMinutes(lockPeriod))
	}

	remaining := min(maxConsecutiveFailures-record.consecutiveFailures, maxTotalFailures-record.totalFailures)

	return newRejectedError(manager.mode, remaining)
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

// dropExpiredChallengesLocked 删除已过期的质询，调用方必须已持有 mu。
func (manager *Manager) dropExpiredChallengesLocked(now time.Time) {
	for challengeID, record := range manager.challenges {
		if !now.Before(record.expiresAt) {
			delete(manager.challenges, challengeID)
		}
	}
}

// countSourceChallengesLocked 统计来源未使用的质询数量，调用方必须已持有 mu。
func (manager *Manager) countSourceChallengesLocked(sourceHost string) int {
	count := 0

	for _, record := range manager.challenges {
		if record.sourceHost == sourceHost {
			count++
		}
	}

	return count
}

// waitConfirm 向界面推送确认请求并等待本机用户响应，超时按拒绝处理；同一时刻只处理一个请求。
func (manager *Manager) waitConfirm(ctx context.Context, sourceHost string) error {
	requestIDBytes, err := readRandomBytes(confirmRequestIDBytes)

	if err != nil {
		return err
	}

	request := &pendingConfirm{
		event: ConfirmEvent{
			RequestID:  hex.EncodeToString(requestIDBytes),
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

// refreshCodeLocked 生成新的临时验证码，把旧码摘要加入已失效列表并通知界面重新读取状态，调用方必须已持有 mu。
func (manager *Manager) refreshCodeLocked() (string, error) {
	code, err := generateVerificationCode()

	if err != nil {
		return "", err
	}

	now := manager.now()
	kept := make([]retiredCode, 0, maxRetiredCodes)

	for _, retired := range manager.retiredCodes {
		if now.Before(retired.expiresAt) {
			kept = append(kept, retired)
		}
	}

	kept = append(kept, retiredCode{digest: manager.codeDigest, expiresAt: now.Add(retiredCodePeriod)})

	if len(kept) > maxRetiredCodes {
		kept = kept[len(kept)-maxRetiredCodes:]
	}

	manager.retiredCodes = kept
	manager.setCodeLocked(code)
	manager.broadcastLocked(ConfirmEvent{IsStateChanged: true})

	return code, nil
}

// setCodeLocked 设置当前验证码与它的摘要，调用方必须已持有 mu 或处于构造阶段。
func (manager *Manager) setCodeLocked(code string) {
	manager.temporaryCode = code
	manager.codeDigest = authproof.DigestCode(code)
}

// loadSettings 读取设置文件，文件不存在时使用默认值；旧文件没有验证方式时，有固定密码按均可处理，否则仅使用临时验证码。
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
	manager.mode = parseStoredMode(settings.VerificationMode, settings.PasswordHash != "")

	return nil
}

// parseStoredMode 把设置文件里的验证方式转换为枚举，缺失或无效时按是否有固定密码迁移，需要固定密码但没有时退回仅临时验证码。
func parseStoredMode(stored string, hasPassword bool) desklinkv1.VerificationMode {
	mode := desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE

	switch stored {
	case verificationModeFixed:
		mode = desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD
	case verificationModeAnyText:
		mode = desklinkv1.VerificationMode_VERIFICATION_MODE_ANY
	case verificationModeTemp:
		mode = desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE
	default:
		if hasPassword {
			mode = desklinkv1.VerificationMode_VERIFICATION_MODE_ANY
		}
	}

	if isPasswordAllowed(mode) && !hasPassword {
		return desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE
	}

	return mode
}

// formatStoredMode 把验证方式转换为设置文件里的文本。
func formatStoredMode(mode desklinkv1.VerificationMode) string {
	switch mode {
	case desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD:
		return verificationModeFixed
	case desklinkv1.VerificationMode_VERIFICATION_MODE_ANY:
		return verificationModeAnyText
	default:
		return verificationModeTemp
	}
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
		VerificationMode:     formatStoredMode(manager.mode),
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

// isKnownMode 判断验证方式是否为三个有效取值之一。
func isKnownMode(mode desklinkv1.VerificationMode) bool {
	return mode == desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE ||
		mode == desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD ||
		mode == desklinkv1.VerificationMode_VERIFICATION_MODE_ANY
}

// isCodeAllowed 判断验证方式是否接受临时验证码。
func isCodeAllowed(mode desklinkv1.VerificationMode) bool {
	return mode == desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE || mode == desklinkv1.VerificationMode_VERIFICATION_MODE_ANY
}

// isPasswordAllowed 判断验证方式是否接受固定密码。
func isPasswordAllowed(mode desklinkv1.VerificationMode) bool {
	return mode == desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD || mode == desklinkv1.VerificationMode_VERIFICATION_MODE_ANY
}

// readRandomBytes 读取指定长度的密码学随机字节。
func readRandomBytes(size int) ([]byte, error) {
	buffer := make([]byte, size)

	if _, err := rand.Read(buffer); err != nil {
		return nil, fmt.Errorf("生成随机数失败: %w", err)
	}

	return buffer, nil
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
