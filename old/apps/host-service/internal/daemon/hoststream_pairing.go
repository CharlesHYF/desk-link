// 被控端会话配对记录器，记录每个会话提交 PIN 后 Sunshine 新增的配对，供会话结束时按配对编号取消
// 创建日期：2026-12-07
// 修改日期：2026-12-11

package daemon

import (
	"context"
	"log/slog"
	"strings"
	"sync"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
)

// sessionPairingRecord 是单个会话的配对记录。
type sessionPairingRecord struct {
	// baselineUUIDs 是首次提交 PIN 前 Sunshine 已有的配对编号，nil 表示读取失败。
	baselineUUIDs map[string]struct{}
	// pairedUUIDs 是提交 PIN 后新增的配对编号。
	pairedUUIDs []string
	// baselineCertificates 是基线配对编号到证书 DER 的对应，状态文件不可读时为 nil。
	baselineCertificates map[string]string
	// reusedUUIDs 是不属于本会话的编号：沿用基线证书身份的新编号与已取消的重复记录。
	reusedUUIDs []string
}

// sessionPairingTracker 包装配对提交器，在提交 PIN 前后对比 Sunshine 的已配对列表以获得本会话新增的配对编号。
type sessionPairingTracker struct {
	logger *slog.Logger
	inner  remoteapi.PairingSubmitter
	stream *hostStream

	mutex   sync.Mutex
	records map[string]*sessionPairingRecord
	// carried 是被同设备重连替换的旧连接码会话遗留的配对编号，按新会话编号保存，新会话结束时一并取消。
	carried map[string][]string
}

var _ remoteapi.PairingSubmitter = (*sessionPairingTracker)(nil)

// newSessionPairingTracker 创建记录器，提交 PIN 的实际工作交给 inner。
func newSessionPairingTracker(logger *slog.Logger, stream *hostStream, inner remoteapi.PairingSubmitter) *sessionPairingTracker {
	return &sessionPairingTracker{
		logger:  logger,
		inner:   inner,
		stream:  stream,
		records: make(map[string]*sessionPairingRecord),
		carried: make(map[string][]string),
	}
}

func (tracker *sessionPairingTracker) RecordExistingPairings(ctx context.Context, sessionID string) {
	tracker.inner.RecordExistingPairings(ctx, sessionID)
}

// SubmitPairingPin 首次提交前记录已有配对，提交成功后记录新增的配对编号。
func (tracker *sessionPairingTracker) SubmitPairingPin(ctx context.Context, sessionID string, pin string, clientName string, clientUniqueID string) error {
	tracker.captureBaseline(ctx, sessionID)

	if err := tracker.inner.SubmitPairingPin(ctx, sessionID, pin, clientName, clientUniqueID); err != nil {
		return err
	}

	tracker.reconcileIdentities(ctx, sessionID)
	tracker.recordNewPairings(ctx, sessionID, "")

	return nil
}

// captureBaseline 记录该会话提交 PIN 前 Sunshine 已有的配对编号，同一会话重复提交时保留首次记录。
func (tracker *sessionPairingTracker) captureBaseline(ctx context.Context, sessionID string) {
	tracker.mutex.Lock()
	_, isRecorded := tracker.records[sessionID]
	tracker.mutex.Unlock()

	if isRecorded {
		return
	}

	record := &sessionPairingRecord{}
	pairedClients, err := tracker.listPairedClients(ctx)

	if err != nil {
		tracker.logger.Warn("提交配对 PIN 前查询已配对客户端失败，会话结束时无法取消配对", "sessionID", sessionID, "error", err)
	} else {
		record.baselineUUIDs = buildPairedUUIDSet(pairedClients)
	}

	identities, err := readPairedIdentities(tracker.stream.currentInstance())

	if err == nil {
		record.baselineCertificates = buildCertificateIndex(identities)
	}

	tracker.mutex.Lock()
	tracker.records[sessionID] = record
	tracker.mutex.Unlock()
}

// reconcileIdentities 在提交 PIN 成功后取消同一证书的重复记录，并把沿用基线证书身份的新编号标记为不属于本会话。
// 同一客户端再次配对时，旧版 Sunshine 追加新记录，新版 Sunshine 用新编号替换旧记录，两种情况都不能当作本会话新增的授权。
func (tracker *sessionPairingTracker) reconcileIdentities(ctx context.Context, sessionID string) {
	tracker.mutex.Lock()
	record := tracker.records[sessionID]
	tracker.mutex.Unlock()

	if record == nil || record.baselineUUIDs == nil {
		return
	}

	instance := tracker.stream.currentInstance()
	removedUUIDs := tracker.stream.removeDuplicateIdentities(ctx, instance, record.baselineUUIDs)
	identities, err := readPairedIdentities(instance)

	tracker.mutex.Lock()
	defer tracker.mutex.Unlock()

	record.reusedUUIDs = append(record.reusedUUIDs, removedUUIDs...)

	if err != nil || record.baselineCertificates == nil {
		return
	}

	for _, identity := range identities {
		_, isBaseline := record.baselineUUIDs[identity.UUID]

		if isBaseline || len(identity.CertificateDER) == 0 {
			continue
		}

		replacedUUID := findUUIDByCertificate(record.baselineCertificates, string(identity.CertificateDER))

		if replacedUUID == "" {
			continue
		}

		record.reusedUUIDs = append(record.reusedUUIDs, identity.UUID)
		tracker.replaceRecordedUUIDLocked(replacedUUID, identity.UUID)
	}
}

// replaceRecordedUUIDLocked 把其他会话与待取消记录中的旧编号换成沿用同一证书的新编号，调用方须持有 mutex。
func (tracker *sessionPairingTracker) replaceRecordedUUIDLocked(replacedUUID string, replacementUUID string) {
	for _, record := range tracker.records {
		replaceUUIDInList(record.pairedUUIDs, replacedUUID, replacementUUID)
	}

	for _, carriedUUIDs := range tracker.carried {
		replaceUUIDInList(carriedUUIDs, replacedUUID, replacementUUID)
	}

	revocations := tracker.stream.revocations

	if revocations == nil || !containsUUID(revocations.List(), replacedUUID) {
		return
	}

	if err := revocations.Add(replacementUUID); err != nil {
		tracker.logger.Warn("更新待取消配对记录失败", "error", err)

		return
	}

	if err := revocations.Remove(replacedUUID); err != nil {
		tracker.logger.Warn("删除待取消配对记录失败", "error", err)
	}
}

// recordNewPairings 把基线之后新增的配对编号记入该会话，clientName 非空时只记录名称相同的配对。
func (tracker *sessionPairingTracker) recordNewPairings(ctx context.Context, sessionID string, clientName string) {
	tracker.mutex.Lock()
	record := tracker.records[sessionID]
	tracker.mutex.Unlock()

	if record == nil || record.baselineUUIDs == nil {
		return
	}

	pairedClients, err := tracker.listPairedClients(ctx)

	if err != nil {
		tracker.logger.Warn("提交配对 PIN 后查询已配对客户端失败", "sessionID", sessionID, "error", err)

		return
	}

	tracker.mutex.Lock()
	tracker.appendNewPairings(record, pairedClients, clientName)
	recordedUUIDs := append([]string(nil), record.pairedUUIDs...)
	tracker.mutex.Unlock()

	tracker.saveRevocablePairings(sessionID, recordedUUIDs)
}

// saveRevocablePairings 把连接码与固定密码会话新增的配对编号写入待取消记录，服务异常退出后下次启动仍能取消。
// 同账号会话的配对需要保留，不写入记录。
func (tracker *sessionPairingTracker) saveRevocablePairings(sessionID string, pairedUUIDs []string) {
	if len(pairedUUIDs) == 0 || !tracker.stream.isRevocableSession(sessionID) {
		return
	}

	if err := tracker.stream.revocations.Add(pairedUUIDs...); err != nil {
		tracker.logger.Warn("保存待取消配对记录失败，服务异常退出后可能残留配对", "sessionID", sessionID, "error", err)
	}
}

// appendNewPairings 把不在基线也未记录过的配对编号追加到记录，调用方须持有 mutex。
func (tracker *sessionPairingTracker) appendNewPairings(record *sessionPairingRecord, pairedClients []sunshine.PairedClient, clientName string) {
	for _, pairedClient := range pairedClients {
		if pairedClient.UUID == "" {
			continue
		}

		_, isExisting := record.baselineUUIDs[pairedClient.UUID]

		if isExisting {
			continue
		}

		if clientName != "" && strings.TrimSpace(pairedClient.Name) != clientName {
			continue
		}

		if containsUUID(record.pairedUUIDs, pairedClient.UUID) {
			continue
		}

		if containsUUID(record.reusedUUIDs, pairedClient.UUID) {
			continue
		}

		record.pairedUUIDs = append(record.pairedUUIDs, pairedClient.UUID)
	}
}

// takeSessionPairings 移除并返回该会话需要取消的配对编号，第一个返回值为本会话新增的配对，第二个为旧会话遗留的配对。
// 会话结束时再查询一次列表，补记提交 PIN 时 Sunshine 尚未写入的同名新增配对。
func (tracker *sessionPairingTracker) takeSessionPairings(ctx context.Context, endedSessionID string, clientName string) ([]string, []string) {
	tracker.mutex.Lock()
	record := tracker.records[endedSessionID]
	carriedUUIDs := tracker.carried[endedSessionID]
	delete(tracker.records, endedSessionID)
	delete(tracker.carried, endedSessionID)
	tracker.mutex.Unlock()

	if record == nil {
		return nil, carriedUUIDs
	}

	if record.baselineUUIDs == nil {
		tracker.logger.Warn("缺少提交配对 PIN 前的已配对客户端记录，无法取消配对", "sessionID", endedSessionID)

		return nil, carriedUUIDs
	}

	pairedClients, err := tracker.listPairedClients(ctx)

	if err != nil {
		tracker.logger.Warn("查询已配对客户端失败，只取消已记录的配对", "sessionID", endedSessionID, "error", err)

		return record.pairedUUIDs, carriedUUIDs
	}

	tracker.appendNewPairings(record, pairedClients, clientName)

	return record.pairedUUIDs, carriedUUIDs
}

// transferSessionPairings 在同设备重连替换旧会话时，把旧连接码会话新增的配对并入新会话，旧会话不再有结束回调。
// 旧会话是同账号会话时只清理记录，同账号配对需要保留。
func (tracker *sessionPairingTracker) transferSessionPairings(ctx context.Context, replacedSession session.Session, openedSessionID string) {
	pairedUUIDs, carriedUUIDs := tracker.takeSessionPairings(ctx, replacedSession.ID, strings.TrimSpace(replacedSession.ClientName))

	if !replacedSession.IsPairingRevocable {
		return
	}

	transferredUUIDs := append(carriedUUIDs, pairedUUIDs...)

	if len(transferredUUIDs) == 0 {
		return
	}

	tracker.mutex.Lock()
	defer tracker.mutex.Unlock()

	for _, transferredUUID := range transferredUUIDs {
		if containsUUID(tracker.carried[openedSessionID], transferredUUID) {
			continue
		}

		tracker.carried[openedSessionID] = append(tracker.carried[openedSessionID], transferredUUID)
	}
}

// listPairedClients 查询 Sunshine 当前的已配对客户端。
func (tracker *sessionPairingTracker) listPairedClients(ctx context.Context) ([]sunshine.PairedClient, error) {
	client, err := tracker.stream.newSunshineClient()

	if err != nil {
		return nil, err
	}

	return client.ListClients(ctx)
}

// buildPairedUUIDSet 汇总已配对客户端的非空编号。
func buildPairedUUIDSet(pairedClients []sunshine.PairedClient) map[string]struct{} {
	pairedUUIDs := make(map[string]struct{}, len(pairedClients))

	for _, pairedClient := range pairedClients {
		if pairedClient.UUID == "" {
			continue
		}

		pairedUUIDs[pairedClient.UUID] = struct{}{}
	}

	return pairedUUIDs
}

// containsUUID 判断列表里是否已有该编号。
func containsUUID(uuids []string, target string) bool {
	for _, uuid := range uuids {
		if uuid == target {
			return true
		}
	}

	return false
}

// findUUIDByCertificate 返回证书相同的编号，没有时返回空字符串。
func findUUIDByCertificate(certificates map[string]string, certificateDER string) string {
	for uuid, storedDER := range certificates {
		if storedDER == certificateDER {
			return uuid
		}
	}

	return ""
}

// replaceUUIDInList 把列表中的旧编号原位替换为新编号。
func replaceUUIDInList(uuids []string, replacedUUID string, replacementUUID string) {
	for index, uuid := range uuids {
		if uuid == replacedUUID {
			uuids[index] = replacementUUID
		}
	}
}
