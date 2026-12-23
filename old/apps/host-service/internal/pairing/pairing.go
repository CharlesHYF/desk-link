// 被控端串行自动配对提交器，向本机 Sunshine 提交控制端生成的 PIN
// 创建日期：2026-12-05
// 修改日期：2026-12-11

// Package pairing 把控制端的 PIN 与客户端名串行提交给本机 Sunshine。
package pairing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
)

// defaultTimeout 是单次配对从拿到锁开始的超时。
const defaultTimeout = 30 * time.Second

// defaultPollInterval 是轮询待配对请求的间隔。
const defaultPollInterval = 500 * time.Millisecond

// maxSubmittedCount 是内存中保留的已提交 pairing_id 数量上限。
const maxSubmittedCount = 64

// pinLength 是 Sunshine 要求的 PIN 位数。
const pinLength = 4

// baselineQueryTimeout 是申请会话时查询已有待配对请求的超时，Sunshine 无响应时不能拖住 RequestSession。
const baselineQueryTimeout = 2 * time.Second

// ErrPairingTimeout 表示在超时内没有出现待配对请求或提交没有完成。
var ErrPairingTimeout = errors.New("等待配对超时")

// ErrSunshineUnavailable 表示当前无法获取可用的 Sunshine 客户端。
var ErrSunshineUnavailable = errors.New("本机 Sunshine 不可用")

// ErrInvalidPairingRequest 表示 PIN 不是 4 位数字或客户端名为空。
var ErrInvalidPairingRequest = errors.New("配对参数不合法")

// SunshineClient 是配对用到的 Sunshine 接口，由 sunshine.Client 实现。
type SunshineClient interface {
	ListPendingPairings(ctx context.Context) ([]sunshine.PendingPairing, error)
	SubmitPin(ctx context.Context, request sunshine.SubmitPinRequest) error
}

// ClientSource 在每次配对时获取当前 Sunshine 客户端，Sunshine 重启后端口会变所以不缓存。
type ClientSource func() (SunshineClient, error)

// Options 是提交器的可调参数，零值取默认。
type Options struct {
	// Timeout 是拿到锁后的配对超时，0 取 30 秒。
	Timeout time.Duration
	// PollInterval 是轮询待配对请求的间隔，0 取 500 毫秒。
	PollInterval time.Duration
}

// Submitter 串行提交配对 PIN，实现 remoteapi.PairingSubmitter。
type Submitter struct {
	source       ClientSource
	timeout      time.Duration
	pollInterval time.Duration
	// lock 容量为 1，持有期间独占配对流程，也保护下面两个已提交记录。
	lock           chan struct{}
	submittedOrder []string
	submittedSet   map[string]struct{}
	// baselineLock 只保护下面两个基线字段，不占用配对锁，申请会话不等待正在进行的配对。
	baselineLock sync.Mutex
	// baselineSessionID 是最近一次记录基线的会话，baselineIDs 为 nil 表示该会话基线缺失。
	baselineSessionID string
	baselineIDs       map[string]struct{}
}

// NewSubmitter 创建提交器，Options 中小于等于 0 的字段取默认值。
func NewSubmitter(source ClientSource, options Options) *Submitter {
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	pollInterval := options.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}

	return &Submitter{
		source:       source,
		timeout:      timeout,
		pollInterval: pollInterval,
		lock:         make(chan struct{}, 1),
		submittedSet: make(map[string]struct{}),
	}
}

// RecordExistingPairings 在申请会话时记录 Sunshine 里已有的 pairing_id 作为该会话的基线。
// 获取客户端或查询失败时该会话基线缺失，只记录日志，不向调用方返回错误。
func (submitter *Submitter) RecordExistingPairings(ctx context.Context, sessionID string) {
	client, err := submitter.getClient()
	if err != nil {
		submitter.saveBaseline(sessionID, nil)
		slog.Warn("获取 Sunshine 客户端失败，该会话基线缺失", "session_id", sessionID, "error", err)

		return
	}

	queryCtx, cancel := context.WithTimeout(ctx, baselineQueryTimeout)
	defer cancel()

	pairings, err := client.ListPendingPairings(queryCtx)
	if err != nil {
		submitter.saveBaseline(sessionID, nil)
		slog.Warn("查询已有待配对请求失败，该会话基线缺失", "session_id", sessionID, "error", err)

		return
	}

	submitter.saveBaseline(sessionID, buildPairingIDSet(pairings))
}

// SubmitPairingPin 在配对锁内等待该会话之后新出现的待配对请求并提交 PIN。
// 排队等锁只受 ctx 约束，拿到锁后才开始超时计时。
func (submitter *Submitter) SubmitPairingPin(ctx context.Context, sessionID string, pin string, clientName string, clientUniqueID string) error {
	name, err := validateRequest(pin, clientName)
	if err != nil {
		return err
	}

	err = submitter.acquireLock(ctx)
	if err != nil {
		return err
	}
	defer submitter.releaseLock()

	pairCtx, cancel := context.WithTimeout(ctx, submitter.timeout)
	defer cancel()

	client, err := submitter.getClient()
	if err != nil {
		return err
	}

	baseline := submitter.getBaseline(sessionID)

	pairingID, err := submitter.pollPendingPairing(ctx, pairCtx, client, baseline, sessionID, strings.TrimSpace(clientUniqueID))
	if err != nil {
		return err
	}

	// 先记录再提交，提交失败的请求下一次也不再被选中。
	submitter.recordSubmitted(pairingID)

	submitStartedAt := time.Now()
	slog.Info("开始提交配对 PIN", "session_id", sessionID, "pairing_id", pairingID)

	err = client.SubmitPin(pairCtx, sunshine.SubmitPinRequest{
		PairingID: pairingID,
		PIN:       pin,
		Name:      name,
	})
	if err != nil {
		submitErr := submitter.buildSubmitError(ctx, pairCtx, err)
		slog.Warn("提交配对 PIN 失败", "session_id", sessionID, "pairing_id", pairingID, "duration", time.Since(submitStartedAt), "result", classifySubmitError(ctx, submitErr), "error", err)

		return submitErr
	}

	slog.Info("配对 PIN 已被 Sunshine 接受", "session_id", sessionID, "pairing_id", pairingID, "duration", time.Since(submitStartedAt))

	submitter.clearBaseline(sessionID)

	return nil
}

// validateRequest 校验 PIN 为 4 位数字、客户端名去空白后非空，返回去空白后的客户端名。
func validateRequest(pin string, clientName string) (string, error) {
	if len(pin) != pinLength {
		return "", fmt.Errorf("%w: PIN 必须是 %d 位数字", ErrInvalidPairingRequest, pinLength)
	}

	for _, digit := range pin {
		if digit < '0' || digit > '9' {
			return "", fmt.Errorf("%w: PIN 必须是 %d 位数字", ErrInvalidPairingRequest, pinLength)
		}
	}

	name := strings.TrimSpace(clientName)
	if name == "" {
		return "", fmt.Errorf("%w: 客户端名不能为空", ErrInvalidPairingRequest)
	}

	return name, nil
}

// acquireLock 等待配对锁，ctx 取消时返回 ctx.Err() 且不占锁。
func (submitter *Submitter) acquireLock(ctx context.Context) error {
	// 锁空闲且 ctx 已取消时 select 可能随机选中锁，先单独检查。
	if ctx.Err() != nil {
		return ctx.Err()
	}

	select {
	case submitter.lock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// releaseLock 释放配对锁。
func (submitter *Submitter) releaseLock() {
	<-submitter.lock
}

// getClient 获取当前 Sunshine 客户端，失败时包装 ErrSunshineUnavailable。
func (submitter *Submitter) getClient() (SunshineClient, error) {
	if submitter.source == nil {
		return nil, fmt.Errorf("%w: 未配置客户端来源", ErrSunshineUnavailable)
	}

	client, err := submitter.source()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSunshineUnavailable, err)
	}

	if client == nil {
		return nil, fmt.Errorf("%w: 客户端为空", ErrSunshineUnavailable)
	}

	return client, nil
}

// pollPendingPairing 按间隔查询待配对请求，返回基线之后新出现、未提交过且属于该控制端的 pairing_id。
// baseline 为 nil 表示基线缺失，此时把第一次成功查询的结果作为基线，查询出错时继续重试。
func (submitter *Submitter) pollPendingPairing(ctx context.Context, pairCtx context.Context, client SunshineClient, baseline map[string]struct{}, sessionID string, clientUniqueID string) (string, error) {
	var lastListErr error

	for {
		pairings, err := client.ListPendingPairings(pairCtx)
		switch {
		case err != nil:
			// 配对超时取消正在进行的查询时，保留此前真实的查询错误，不被取消错误覆盖。
			if pairCtx.Err() == nil || lastListErr == nil {
				lastListErr = err
			}
		case baseline == nil:
			baseline = buildPairingIDSet(pairings)
		default:
			pairingID, rule := submitter.pickPairingID(pairings, baseline, clientUniqueID)
			if pairingID != "" {
				logPairingSelection(sessionID, clientUniqueID, pairingID, rule, pairings)

				return pairingID, nil
			}
		}

		select {
		case <-pairCtx.Done():
			return "", submitter.buildPollError(ctx, lastListErr)
		case <-time.After(submitter.pollInterval):
		}
	}
}

// selectionRuleUniqueID 表示按 Moonlight uniqueid 选中了该控制端自己的待配对请求。
const selectionRuleUniqueID = "unique_id"

// selectionRuleNoServerUniqueID 表示 Sunshine 待配对请求不带 unique_id，只能取最后一个新请求。
const selectionRuleNoServerUniqueID = "latest_without_server_unique_id"

// selectionRuleNoClientUniqueID 表示控制端没有提供 uniqueid，只能取最后一个新请求。
const selectionRuleNoClientUniqueID = "latest_without_client_unique_id"

// pickPairingID 在基线之后新出现且未提交过的请求中选出该控制端的 pairing_id，没有时返回空串。
// 请求带 unique_id 时只选与 clientUniqueID 相同的最后一个，不回退到其他客户端的请求；双方任一缺少 uniqueid 时取最后一个。
func (submitter *Submitter) pickPairingID(pairings []sunshine.PendingPairing, baseline map[string]struct{}, clientUniqueID string) (string, string) {
	var latestPairingID string
	var matchedPairingID string
	hasServerUniqueID := false

	for _, pending := range pairings {
		if !submitter.isCandidate(pending.PairingID, baseline) {
			continue
		}

		latestPairingID = pending.PairingID

		if pending.UniqueID == "" {
			continue
		}

		hasServerUniqueID = true

		if clientUniqueID != "" && strings.EqualFold(pending.UniqueID, clientUniqueID) {
			matchedPairingID = pending.PairingID
		}
	}

	if latestPairingID == "" {
		return "", ""
	}

	if clientUniqueID == "" {
		return latestPairingID, selectionRuleNoClientUniqueID
	}

	if !hasServerUniqueID {
		return latestPairingID, selectionRuleNoServerUniqueID
	}

	if matchedPairingID == "" {
		return "", ""
	}

	return matchedPairingID, selectionRuleUniqueID
}

// isCandidate 判断 pairing_id 非空、不在基线中且本进程未提交过。
func (submitter *Submitter) isCandidate(pairingID string, baseline map[string]struct{}) bool {
	if pairingID == "" {
		return false
	}

	_, isExisting := baseline[pairingID]
	if isExisting {
		return false
	}

	_, isSubmitted := submitter.submittedSet[pairingID]

	return !isSubmitted
}

// logPairingSelection 记录选中的待配对请求、选择规则与全部候选的 pairing_id/unique_id/地址，不记录 PIN。
func logPairingSelection(sessionID string, clientUniqueID string, pairingID string, rule string, pairings []sunshine.PendingPairing) {
	candidates := make([]string, 0, len(pairings))

	for _, pending := range pairings {
		candidates = append(candidates, pending.PairingID+"/"+pending.UniqueID+"/"+pending.Address)
	}

	attributes := []any{
		"session_id", sessionID,
		"client_unique_id", clientUniqueID,
		"selected_pairing_id", pairingID,
		"rule", rule,
		"candidates", strings.Join(candidates, ","),
	}

	switch rule {
	case selectionRuleNoClientUniqueID:
		slog.Warn("控制端没有提供 Moonlight uniqueid，按最后一个新请求提交 PIN", attributes...)
	case selectionRuleNoServerUniqueID:
		slog.Warn("Sunshine 待配对请求没有 unique_id，按最后一个新请求提交 PIN", attributes...)
	default:
		slog.Info("按 Moonlight uniqueid 选中待配对请求", attributes...)
	}
}

// buildPairingIDSet 汇总列表中非空的 pairing_id，列表为空时返回空集合而不是 nil。
func buildPairingIDSet(pairings []sunshine.PendingPairing) map[string]struct{} {
	pairingIDs := make(map[string]struct{}, len(pairings))

	for _, pending := range pairings {
		if pending.PairingID == "" {
			continue
		}

		pairingIDs[pending.PairingID] = struct{}{}
	}

	return pairingIDs
}

// saveBaseline 保存该会话的基线并覆盖旧会话的基线，baselineIDs 传 nil 表示基线缺失。
func (submitter *Submitter) saveBaseline(sessionID string, baselineIDs map[string]struct{}) {
	submitter.baselineLock.Lock()
	defer submitter.baselineLock.Unlock()

	submitter.baselineSessionID = sessionID
	submitter.baselineIDs = baselineIDs
}

// getBaseline 读取该会话的基线，会话不匹配或基线缺失时返回 nil。
func (submitter *Submitter) getBaseline(sessionID string) map[string]struct{} {
	submitter.baselineLock.Lock()
	defer submitter.baselineLock.Unlock()

	if submitter.baselineSessionID != sessionID {
		return nil
	}

	return submitter.baselineIDs
}

// clearBaseline 清除该会话的基线，保存的是其他会话的基线时保持不变。
func (submitter *Submitter) clearBaseline(sessionID string) {
	submitter.baselineLock.Lock()
	defer submitter.baselineLock.Unlock()

	if submitter.baselineSessionID != sessionID {
		return
	}

	submitter.baselineSessionID = ""
	submitter.baselineIDs = nil
}

// recordSubmitted 记录已提交的 pairing_id，超过上限时丢弃最早的一个。
func (submitter *Submitter) recordSubmitted(pairingID string) {
	_, isSubmitted := submitter.submittedSet[pairingID]
	if isSubmitted {
		return
	}

	submitter.submittedOrder = append(submitter.submittedOrder, pairingID)
	submitter.submittedSet[pairingID] = struct{}{}

	if len(submitter.submittedOrder) > maxSubmittedCount {
		oldest := submitter.submittedOrder[0]
		submitter.submittedOrder = submitter.submittedOrder[1:]
		delete(submitter.submittedSet, oldest)
	}
}

// buildPollError 组装轮询结束的错误，调用方取消返回取消原因，否则返回超时并附带最后一次查询错误。
func (submitter *Submitter) buildPollError(ctx context.Context, lastListErr error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("等待待配对请求被取消: %w", ctx.Err())
	}

	if lastListErr != nil {
		return fmt.Errorf("%w: %s 内没有出现待配对请求，最后一次查询失败: %w", ErrPairingTimeout, submitter.timeout, lastListErr)
	}

	return fmt.Errorf("%w: %s 内没有出现待配对请求", ErrPairingTimeout, submitter.timeout)
}

// classifySubmitError 把提交失败归类为日志用的结果名：控制端取消、等待超时、Sunshine 拒绝或其他错误。
func classifySubmitError(ctx context.Context, submitErr error) string {
	if ctx.Err() != nil {
		return "canceled"
	}

	if errors.Is(submitErr, ErrPairingTimeout) {
		return "timeout"
	}

	if errors.Is(submitErr, sunshine.ErrAPIRejected) {
		return "rejected"
	}

	return "error"
}

// buildSubmitError 组装提交失败的错误，超时内未完成按 ErrPairingTimeout 处理，其余包装原错误。
func (submitter *Submitter) buildSubmitError(ctx context.Context, pairCtx context.Context, submitErr error) error {
	if ctx.Err() == nil && errors.Is(pairCtx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %s 内提交 PIN 未完成: %w", ErrPairingTimeout, submitter.timeout, submitErr)
	}

	return fmt.Errorf("提交 PIN 失败: %w", submitErr)
}
