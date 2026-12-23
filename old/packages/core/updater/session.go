// 查询本机是否有进行中的会话，决定更新安装是否推迟
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"sync"
)

// SessionProbe 查询本机当前是否有会话，本机是控制端或被控端都算。
type SessionProbe interface {
	HasActiveSession(ctx context.Context) (bool, error)
}

// SessionProbeFunc 把函数适配为 SessionProbe。
type SessionProbeFunc func(ctx context.Context) (bool, error)

// HasActiveSession 调用函数本身。
func (probe SessionProbeFunc) HasActiveSession(ctx context.Context) (bool, error) {
	return probe(ctx)
}

// SessionCounter 记录本机作为控制端的会话数，控制端连接建立时 Begin，结束时调用返回的函数。
type SessionCounter struct {
	mutex sync.Mutex
	count int
}

// Begin 登记一个会话开始，返回的结束函数重复调用只生效一次。
func (counter *SessionCounter) Begin() func() {
	counter.mutex.Lock()
	counter.count++
	counter.mutex.Unlock()

	var once sync.Once

	return func() {
		once.Do(func() {
			counter.mutex.Lock()
			counter.count--
			counter.mutex.Unlock()
		})
	}
}

// HasActiveSession 判断是否还有未结束的会话。
func (counter *SessionCounter) HasActiveSession(_ context.Context) (bool, error) {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()

	return counter.count > 0, nil
}

// AnyProbe 组合多个探测，任意一个报告有会话即为有会话，全部出错才返回错误。
type AnyProbe []SessionProbe

// HasActiveSession 依次查询各探测，遇到有会话立即返回 true。
func (probes AnyProbe) HasActiveSession(ctx context.Context) (bool, error) {
	var firstErr error
	failedCount := 0

	for _, probe := range probes {
		isActive, err := probe.HasActiveSession(ctx)
		if err != nil {
			failedCount++

			if firstErr == nil {
				firstErr = err
			}

			continue
		}

		if isActive {
			return true, nil
		}
	}

	if len(probes) > 0 && failedCount == len(probes) {
		return false, firstErr
	}

	return false, nil
}
