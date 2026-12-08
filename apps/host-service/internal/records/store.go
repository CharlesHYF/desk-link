// 连接记录的本机文件存储，负责追加、结束、查询、清空与按时间和条数清理
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package records

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// storeFileVersion 是记录文件的格式版本。
const storeFileVersion = 1

// storeFileMode 是记录文件权限，与数据目录里的其他设置文件一致，仅服务账号可读写。
const storeFileMode = 0o600

// storeDirMode 是记录文件所在目录的权限。
const storeDirMode = 0o700

// corruptFileSuffix 是损坏的记录文件备份后缀。
const corruptFileSuffix = ".corrupt"

// recordIDByteLength 是记录编号的随机字节数。
const recordIDByteLength = 8

// renameTimeout 是改名覆盖记录文件的最长重试时间，Windows 上其他进程打开文件时改名会暂时被拒绝。
const renameTimeout = 2 * time.Second

// renameInterval 是改名失败后再次尝试前的等待时间。
const renameInterval = 10 * time.Millisecond

// ErrRecordNotFound 表示要结束的记录不存在，通常是记录已被清空或已超出保留范围。
var ErrRecordNotFound = errors.New("连接记录不存在")

// storedFile 是记录文件的内容。
type storedFile struct {
	Version int      `json:"version"`
	Records []Record `json:"records"`
}

// Options 是记录存储的构造参数。
type Options struct {
	// Path 为空时只在内存中保存。
	Path string
	// Now 为空时使用系统时钟，测试用它模拟时间流逝。
	Now func() time.Time
	// Logger 为空时丢弃日志。
	Logger *slog.Logger
}

// Store 保存连接记录，所有方法并发安全，每次写入整文件原子替换。
type Store struct {
	path   string
	now    func() time.Time
	logger *slog.Logger

	mutex   sync.Mutex
	records []Record
}

var _ Recorder = (*Store)(nil)

// New 创建记录存储并读取记录文件，加载时先清理过期与超量记录，再把残留的进行中记录按网络中断结束。
// 文件损坏时记录日志并备份为 .corrupt，从空列表开始，只有无法读取文件时才返回错误。
func New(options Options) (*Store, error) {
	store := &Store{
		path:   options.Path,
		now:    options.Now,
		logger: options.Logger,
	}

	if store.now == nil {
		store.now = time.Now
	}

	if store.logger == nil {
		store.logger = slog.New(slog.DiscardHandler)
	}

	if err := store.loadFile(); err != nil {
		return nil, err
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	isPruned := store.pruneLocked()
	isResolved := store.finishLeftoverLocked()

	if isPruned || isResolved {
		store.saveOrLogLocked()
	}

	return store, nil
}

// Append 追加一条记录并返回记录编号，保存失败时记录仍保留在内存里并返回错误。
// 成功连接的记录由调用方设置 IsInProgress，失败记录一律不是进行中。
func (store *Store) Append(record Record) (string, error) {
	recordID, err := generateRecordID()

	if err != nil {
		return "", err
	}

	record.RecordID = recordID

	if record.StartedAtUnixMs == 0 {
		record.StartedAtUnixMs = store.now().UnixMilli()
	}

	if record.Result != desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS {
		record.IsInProgress = false
		record.DurationMs = 0
		record.EndReason = desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_UNSPECIFIED
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.records = append(store.records, record)
	store.pruneLocked()

	if err := store.saveLocked(); err != nil {
		return recordID, err
	}

	return recordID, nil
}

// Finish 结束一条进行中的记录：填写时长与断开原因并清除进行中标记，已结束的记录保持原样。
func (store *Store) Finish(recordID string, endedAt time.Time, reason desklinkv1.ConnectionEndReason) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	for index := len(store.records) - 1; index >= 0; index-- {
		if store.records[index].RecordID != recordID {
			continue
		}

		if !store.records[index].IsInProgress {
			return nil
		}

		durationMs := endedAt.UnixMilli() - store.records[index].StartedAtUnixMs

		if durationMs < 0 {
			durationMs = 0
		}

		store.records[index].DurationMs = durationMs
		store.records[index].IsInProgress = false
		store.records[index].EndReason = reason

		return store.saveLocked()
	}

	return ErrRecordNotFound
}

// List 按开始时间倒序返回满足筛选条件的记录，limit 小于等于 0 表示返回全部。
func (store *Store) List(filter Filter, limit int) []Record {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	matched := make([]Record, 0, len(store.records))

	for index := len(store.records) - 1; index >= 0; index-- {
		if filter.matches(store.records[index]) {
			matched = append(matched, store.records[index])
		}
	}

	sort.SliceStable(matched, func(left int, right int) bool {
		return matched[left].StartedAtUnixMs > matched[right].StartedAtUnixMs
	})

	if limit > 0 && len(matched) > limit {
		matched = matched[:limit]
	}

	return matched
}

// Clear 清空全部记录，保存失败时内存里仍已清空并返回错误。
func (store *Store) Clear() error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.records = nil

	return store.saveLocked()
}

// HandleSessionEnd 在被控会话结束时补全对应记录的时长与断开原因，由 session.Manager 的结束处理函数调用，失败只记录日志。
func (store *Store) HandleSessionEnd(endedSession session.Session) {
	store.finishSessionRecord(endedSession, ConvertSessionEndReason(endedSession.EndReason))
}

// HandleSessionReplaced 在同一设备重连替换旧会话时结束旧会话的记录，断开原因为控制端断开，失败只记录日志。
func (store *Store) HandleSessionReplaced(replacedSession session.Session, _ session.Session) {
	store.finishSessionRecord(replacedSession, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED)
}

// finishSessionRecord 结束会话对应的记录，会话没有记录编号或记录已被清空时跳过。
func (store *Store) finishSessionRecord(endedSession session.Session, reason desklinkv1.ConnectionEndReason) {
	if endedSession.RecordID == "" {
		return
	}

	err := store.Finish(endedSession.RecordID, store.now(), reason)

	if err == nil || errors.Is(err, ErrRecordNotFound) {
		return
	}

	store.logger.Warn("保存连接记录失败", "sessionID", endedSession.ID, "error", err)
}

// loadFile 读取记录文件，文件不存在时从空列表开始，内容损坏时备份后从空列表开始。
func (store *Store) loadFile() error {
	if store.path == "" {
		return nil
	}

	content, err := os.ReadFile(store.path)

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("读取连接记录失败: %w", err)
	}

	var stored storedFile

	if err := json.Unmarshal(content, &stored); err != nil || stored.Version != storeFileVersion {
		store.logger.Error("连接记录文件已损坏，已备份并从空记录开始", "path", store.path, "error", err)
		store.backupCorruptFile()

		return nil
	}

	store.records = stored.Records

	return nil
}

// backupCorruptFile 把无法使用的记录文件改名保留，避免后续写入覆盖它，失败只记录日志。
func (store *Store) backupCorruptFile() {
	backupPath := store.path + corruptFileSuffix

	if err := os.Rename(store.path, backupPath); err != nil {
		store.logger.Warn("备份损坏的连接记录文件失败", "path", store.path, "error", err)

		return
	}

	store.logger.Warn("已备份损坏的连接记录文件", "backupPath", backupPath)
}

// pruneLocked 删除开始时间早于保留期限的记录，再只保留开始时间最新的 MaxRecordCount 条，返回是否有记录被删除，调用方必须持有 mutex。
func (store *Store) pruneLocked() bool {
	earliest := store.now().Add(-MaxRecordAge).UnixMilli()
	kept := make([]Record, 0, len(store.records))

	for _, record := range store.records {
		if record.StartedAtUnixMs < earliest {
			continue
		}

		kept = append(kept, record)
	}

	if len(kept) > MaxRecordCount {
		isOldestFirst := func(left int, right int) bool {
			return kept[left].StartedAtUnixMs < kept[right].StartedAtUnixMs
		}

		if !sort.SliceIsSorted(kept, isOldestFirst) {
			sort.SliceStable(kept, isOldestFirst)
		}

		kept = kept[len(kept)-MaxRecordCount:]
	}

	isPruned := len(kept) != len(store.records)
	store.records = kept

	return isPruned
}

// finishLeftoverLocked 把上次运行残留的进行中记录按网络中断结束，返回是否有记录被修改，调用方必须持有 mutex。
func (store *Store) finishLeftoverLocked() bool {
	isChanged := false

	for index := range store.records {
		if !store.records[index].IsInProgress {
			continue
		}

		store.records[index].IsInProgress = false
		store.records[index].EndReason = desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST
		isChanged = true
	}

	return isChanged
}

// saveOrLogLocked 保存记录文件，失败只记录日志，调用方必须持有 mutex。
func (store *Store) saveOrLogLocked() {
	if err := store.saveLocked(); err != nil {
		store.logger.Warn("保存连接记录失败", "error", err)
	}
}

// saveLocked 先写同目录临时文件再改名，保证记录文件要么是旧内容要么是新内容，调用方必须持有 mutex。
func (store *Store) saveLocked() error {
	if store.path == "" {
		return nil
	}

	records := store.records

	if records == nil {
		records = []Record{}
	}

	content, err := json.Marshal(storedFile{Version: storeFileVersion, Records: records})

	if err != nil {
		return fmt.Errorf("编码连接记录失败: %w", err)
	}

	directory := filepath.Dir(store.path)

	if err := os.MkdirAll(directory, storeDirMode); err != nil {
		return fmt.Errorf("创建连接记录目录失败: %w", err)
	}

	tempFile, err := os.CreateTemp(directory, filepath.Base(store.path)+".*.tmp")

	if err != nil {
		return fmt.Errorf("创建连接记录临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	if err := writeAndCloseTempFile(tempFile, content); err != nil {
		_ = os.Remove(tempPath)

		return err
	}

	if err := os.Chmod(tempPath, storeFileMode); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("设置连接记录临时文件权限失败: %w", err)
	}

	if err := renameWithRetry(tempPath, store.path); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("保存连接记录失败: %w", err)
	}

	return nil
}

// writeAndCloseTempFile 写入内容并落盘后关闭临时文件，任一步失败都返回错误。
func writeAndCloseTempFile(tempFile *os.File, content []byte) error {
	if _, err := tempFile.Write(content); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("写入连接记录临时文件失败: %w", err)
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("同步连接记录临时文件失败: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("关闭连接记录临时文件失败: %w", err)
	}

	return nil
}

// renameWithRetry 在限定时间内重试改名，跳过其他进程短暂打开目标文件导致的失败。
func renameWithRetry(sourcePath string, targetPath string) error {
	deadline := time.Now().Add(renameTimeout)

	for {
		err := os.Rename(sourcePath, targetPath)

		if err == nil || time.Now().After(deadline) {
			return err
		}

		time.Sleep(renameInterval)
	}
}

// generateRecordID 生成记录编号。
func generateRecordID() (string, error) {
	buffer := make([]byte, recordIDByteLength)

	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("生成连接记录编号失败: %w", err)
	}

	return hex.EncodeToString(buffer), nil
}
