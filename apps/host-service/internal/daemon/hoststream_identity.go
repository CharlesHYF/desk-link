// 被控端 Sunshine 配对身份整理：按证书取消同一客户端的重复配对记录
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package daemon

import (
	"context"
	"errors"

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
)

// errStateFileUnavailable 表示 Sunshine 实例没有可读的状态文件路径。
var errStateFileUnavailable = errors.New("没有可读的 Sunshine 状态文件路径")

// stateFileSource 是能提供 sunshine_state.json 路径的 Sunshine 实例。
type stateFileSource interface {
	GetStateFile() string
}

// readPairedIdentities 读取实例状态文件中的配对记录与证书。
func readPairedIdentities(instance SunshineInstance) ([]sunshine.PairedIdentity, error) {
	source, isSource := instance.(stateFileSource)

	if !isSource || source.GetStateFile() == "" {
		return nil, errStateFileUnavailable
	}

	return sunshine.ReadPairedIdentities(source.GetStateFile())
}

// currentInstance 返回运行中的 Sunshine 实例，没有运行时返回 nil。
func (stream *hostStream) currentInstance() SunshineInstance {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.instance
}

// removeDuplicateIdentities 经管理接口取消同一证书的重复配对记录，返回已取消的编号。
// Sunshine 遇到同一证书的多条启用记录会拒绝认证，经接口取消能同时更新内存、信任库与状态文件。
func (stream *hostStream) removeDuplicateIdentities(ctx context.Context, instance SunshineInstance, preferredUUIDs map[string]struct{}) []string {
	if instance == nil {
		return nil
	}

	identities, err := readPairedIdentities(instance)

	if err != nil {
		if !errors.Is(err, errStateFileUnavailable) {
			stream.logger.Warn("读取 Sunshine 配对记录失败，跳过重复证书检查", "error", err)
		}

		return nil
	}

	removedUUIDs := sunshine.PlanDuplicateRemoval(identities, preferredUUIDs)

	if len(removedUUIDs) == 0 {
		return nil
	}

	client, err := instance.NewClient()

	if err != nil {
		stream.logger.Warn("Sunshine 不可用，无法取消重复证书的配对记录", "error", err)

		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, revokePairingsTimeout)
	defer cancel()

	var unpairedUUIDs []string

	for _, removedUUID := range removedUUIDs {
		if err := client.UnpairClient(ctx, removedUUID); err != nil {
			stream.logger.Warn("取消重复证书的配对记录失败", "uuid", removedUUID, "error", err)

			continue
		}

		unpairedUUIDs = append(unpairedUUIDs, removedUUID)

		if stream.revocations != nil && containsUUID(stream.revocations.List(), removedUUID) {
			stream.removeRevocation(removedUUID)
		}
	}

	stream.logger.Info("已取消同一证书的重复配对记录", "count", len(unpairedUUIDs))
	stream.warnDisabledIdentities(identities, unpairedUUIDs)

	return unpairedUUIDs
}

// warnDisabledIdentities 在保留的记录是禁用记录时记录告警，该客户端需要在 Sunshine 中重新启用后才能连接。
func (stream *hostStream) warnDisabledIdentities(identities []sunshine.PairedIdentity, removedUUIDs []string) {
	for _, identity := range identities {
		if identity.IsEnabled || containsUUID(removedUUIDs, identity.UUID) {
			continue
		}

		stream.logger.Warn("该客户端证书的配对记录已被禁用，需要重新启用后才能连接", "uuid", identity.UUID)
	}
}

// buildCertificateIndex 按证书 DER 汇总配对编号，无法解析的证书不计入。
func buildCertificateIndex(identities []sunshine.PairedIdentity) map[string]string {
	index := make(map[string]string, len(identities))

	for _, identity := range identities {
		if len(identity.CertificateDER) == 0 || identity.UUID == "" {
			continue
		}

		index[identity.UUID] = string(identity.CertificateDER)
	}

	return index
}
