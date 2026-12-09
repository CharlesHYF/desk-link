// 按日志完整内容复用脱敏结果并限制并发计算占用
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package diagnostics

import (
	"context"
	"crypto/sha256"
	"strings"
	"sync"

	"github.com/CharlesHYF/desk-link/packages/core/redact"
)

type logRedactionKey struct {
	digest [sha256.Size]byte
	length int
}

type logRedactionCache struct {
	maxEntries    int
	maxBytes      int
	maxEntryBytes int
	maxPending    int
	redactText    func(string) string

	mutex             sync.Mutex
	cachedRedactions  map[logRedactionKey]string
	insertionOrder    []logRedactionKey
	retainedBytes     int
	pendingRedactions map[logRedactionKey]chan struct{}
	capacityChanged   chan struct{}
}

const (
	logRedactionEntryLimit   = 16
	logRedactionByteLimit    = 16 << 20
	logRedactionEntryMaxSize = 2 << 20
	logRedactionPendingLimit = 4
)

func newLogRedactionCache() *logRedactionCache {
	return &logRedactionCache{
		maxEntries:        logRedactionEntryLimit,
		maxBytes:          logRedactionByteLimit,
		maxEntryBytes:     logRedactionEntryMaxSize,
		maxPending:        logRedactionPendingLimit,
		redactText:        redact.RedactText,
		cachedRedactions:  make(map[logRedactionKey]string),
		pendingRedactions: make(map[logRedactionKey]chan struct{}),
		capacityChanged:   make(chan struct{}),
	}
}

// getRedactedLog 按完整字节查找结果，原文由当前请求持有。
func (cache *logRedactionCache) getRedactedLog(ctx context.Context, content []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if len(content) == 0 {
		return "", nil
	}

	if len(content) > cache.maxEntryBytes {
		return cache.calculateRedaction(ctx, content)
	}

	key := logRedactionKey{
		digest: sha256.Sum256(content),
		length: len(content),
	}

	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		cache.mutex.Lock()
		if output, isCached := cache.cachedRedactions[key]; isCached {
			cache.mutex.Unlock()

			return output, nil
		}

		done, isPending := cache.pendingRedactions[key]
		if !isPending && len(cache.pendingRedactions) < cache.maxPending {
			done = make(chan struct{})
			cache.pendingRedactions[key] = done
			cache.mutex.Unlock()

			return cache.calculatePendingRedaction(ctx, key, content, done)
		}

		if !isPending {
			done = cache.capacityChanged
		}

		cache.mutex.Unlock()

		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-done:
		}
	}
}

func (cache *logRedactionCache) calculateRedaction(ctx context.Context, content []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	output := cache.redactText(string(content))
	if err := ctx.Err(); err != nil {
		return "", err
	}

	return output, nil
}

// calculatePendingRedaction 在退出时释放计算名额，成功且未取消时才保存结果。
func (cache *logRedactionCache) calculatePendingRedaction(ctx context.Context, key logRedactionKey, content []byte, done chan struct{}) (string, error) {
	var output string
	hasResult := false
	defer func() {
		cache.mutex.Lock()
		defer cache.mutex.Unlock()

		if hasResult && ctx.Err() == nil {
			cache.retainRedaction(key, output)
		}

		delete(cache.pendingRedactions, key)
		close(done)
		close(cache.capacityChanged)
		cache.capacityChanged = make(chan struct{})
	}()

	output, err := cache.calculateRedaction(ctx, content)
	hasResult = err == nil

	return output, err
}

// retainRedaction 先淘汰最早保存的结果，再保存脱离原文内存的脱敏结果。
func (cache *logRedactionCache) retainRedaction(key logRedactionKey, output string) {
	if len(output) > cache.maxEntryBytes || len(output) > cache.maxBytes {
		return
	}

	for len(cache.cachedRedactions) >= cache.maxEntries || cache.retainedBytes+len(output) > cache.maxBytes {
		oldest := cache.insertionOrder[0]
		cache.insertionOrder = cache.insertionOrder[1:]
		cache.retainedBytes -= len(cache.cachedRedactions[oldest])
		delete(cache.cachedRedactions, oldest)
	}

	cache.cachedRedactions[key] = strings.Clone(output)
	cache.insertionOrder = append(cache.insertionOrder, key)
	cache.retainedBytes += len(output)
}
