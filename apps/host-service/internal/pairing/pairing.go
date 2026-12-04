// 被控端串行自动配对提交器，向本机 Sunshine 提交控制端生成的 PIN
// 创建日期：2026-12-05
// 修改日期：2026-12-05

// Package pairing 把控制端的 PIN 与客户端名串行提交给本机 Sunshine。
package pairing

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

// SubmitPairingPin 在配对锁内等待 Sunshine 出现待配对请求并提交 PIN。
// 排队等锁只受 ctx 约束，拿到锁后才开始超时计时。
func (submitter *Submitter) SubmitPairingPin(ctx context.Context, pin string, clientName string) error {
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

	pairingID, err := submitter.pollPendingPairing(ctx, pairCtx, client)
	if err != nil {
		return err
	}

	// 先记录再提交，提交失败的请求下一次也不再被选中。
	submitter.recordSubmitted(pairingID)

	err = client.SubmitPin(pairCtx, sunshine.SubmitPinRequest{
		PairingID: pairingID,
		PIN:       pin,
		Name:      name,
	})
	if err != nil {
		return submitter.buildSubmitError(ctx, pairCtx, err)
	}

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

// pollPendingPairing 按间隔查询待配对请求，返回列表中最后一个未提交过的 pairing_id。
// 查询出错时继续重试，直到出现请求、超时或调用方取消。
func (submitter *Submitter) pollPendingPairing(ctx context.Context, pairCtx context.Context, client SunshineClient) (string, error) {
	var lastListErr error

	for {
		pairings, err := client.ListPendingPairings(pairCtx)
		if err != nil {
			lastListErr = err
		} else {
			pairingID := submitter.pickPairingID(pairings)
			if pairingID != "" {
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

// pickPairingID 取列表中最后一个未提交过的 pairing_id，没有时返回空串。
func (submitter *Submitter) pickPairingID(pairings []sunshine.PendingPairing) string {
	for index := len(pairings) - 1; index >= 0; index-- {
		pairingID := pairings[index].PairingID
		if pairingID == "" {
			continue
		}

		_, isSubmitted := submitter.submittedSet[pairingID]
		if isSubmitted {
			continue
		}

		return pairingID
	}

	return ""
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

// buildSubmitError 组装提交失败的错误，超时内未完成按 ErrPairingTimeout 处理，其余包装原错误。
func (submitter *Submitter) buildSubmitError(ctx context.Context, pairCtx context.Context, submitErr error) error {
	if ctx.Err() == nil && errors.Is(pairCtx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %s 内提交 PIN 未完成: %w", ErrPairingTimeout, submitter.timeout, submitErr)
	}

	return fmt.Errorf("提交 PIN 失败: %w", submitErr)
}
