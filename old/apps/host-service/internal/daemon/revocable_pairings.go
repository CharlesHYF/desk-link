// 被控端待取消配对记录，持久化连接码与固定密码会话新增的配对编号
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// RevocablePairingsFileName 是数据目录下保存待取消配对编号的文件名。
const RevocablePairingsFileName = "revocable-pairings.json"

// revocablePairingsFileMode 是待取消配对文件的权限，只有所有者可读写。
const revocablePairingsFileMode = 0o600

// revocablePairingsDirMode 是待取消配对文件所在目录的权限。
const revocablePairingsDirMode = 0o700

// revocablePairingsRenameTimeout 是改名覆盖记录文件的最长重试时间，Windows 上其他进程打开文件时改名会暂时被拒绝。
const revocablePairingsRenameTimeout = 2 * time.Second

// revocablePairingsRenameInterval 是改名失败后再次尝试前的等待时间。
const revocablePairingsRenameInterval = 10 * time.Millisecond

// corruptFileSuffix 是损坏的待取消配对文件改名后保留的后缀。
const corruptFileSuffix = ".corrupt"

// storedRevocablePairings 是待取消配对文件的内容。
type storedRevocablePairings struct {
	UUIDs []string `json:"uuids"`
}

// revocablePairingStore 保存尚未取消的连接码会话配对编号，路径为空时只保存在内存。
type revocablePairingStore struct {
	logger *slog.Logger
	path   string

	mutex sync.Mutex
	uuids []string
}

// newRevocablePairingStore 创建记录并读取已有文件，文件损坏时备份后从空记录开始，不取消任何配对。
func newRevocablePairingStore(logger *slog.Logger, path string) *revocablePairingStore {
	store := &revocablePairingStore{
		logger: logger,
		path:   path,
	}

	store.loadFile()

	return store
}

// loadFile 读取记录文件，不存在时视为空记录，读取或解析失败时记录日志并把文件改名保留。
func (store *revocablePairingStore) loadFile() {
	if store.path == "" {
		return
	}

	content, err := os.ReadFile(store.path)

	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	if err != nil {
		store.logger.Error("读取待取消配对记录失败，残留的连接码配对不会被取消", "path", store.path, "error", err)
		store.backupCorruptFile()

		return
	}

	var stored storedRevocablePairings

	if err := json.Unmarshal(content, &stored); err != nil {
		store.logger.Error("待取消配对记录已损坏，残留的连接码配对不会被取消", "path", store.path, "error", err)
		store.backupCorruptFile()

		return
	}

	for _, storedUUID := range stored.UUIDs {
		if storedUUID == "" || containsUUID(store.uuids, storedUUID) {
			continue
		}

		store.uuids = append(store.uuids, storedUUID)
	}
}

// backupCorruptFile 把无法使用的记录文件改名保留，避免后续写入覆盖它，失败只记录日志。
func (store *revocablePairingStore) backupCorruptFile() {
	backupPath := store.path + corruptFileSuffix

	if err := os.Rename(store.path, backupPath); err != nil {
		store.logger.Warn("备份损坏的待取消配对记录失败", "path", store.path, "error", err)

		return
	}

	store.logger.Warn("已备份损坏的待取消配对记录", "backupPath", backupPath)
}

// List 返回当前待取消的配对编号。
func (store *revocablePairingStore) List() []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return append([]string(nil), store.uuids...)
}

// Add 记录待取消的配对编号并立即保存，已记录的编号跳过，保存失败时内存记录仍保留。
func (store *revocablePairingStore) Add(newUUIDs ...string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	isChanged := false

	for _, newUUID := range newUUIDs {
		if newUUID == "" || containsUUID(store.uuids, newUUID) {
			continue
		}

		store.uuids = append(store.uuids, newUUID)
		isChanged = true
	}

	if !isChanged {
		return nil
	}

	return store.saveLocked()
}

// Remove 删除已取消的配对编号，保存失败时保留记录供后续重试。
func (store *revocablePairingStore) Remove(removedUUID string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	remainingUUIDs := make([]string, 0, len(store.uuids))
	isChanged := false

	for _, storedUUID := range store.uuids {
		if storedUUID == removedUUID {
			isChanged = true

			continue
		}

		remainingUUIDs = append(remainingUUIDs, storedUUID)
	}

	if !isChanged {
		return nil
	}

	previousUUIDs := store.uuids
	store.uuids = remainingUUIDs

	if err := store.saveLocked(); err != nil {
		store.uuids = previousUUIDs

		return err
	}

	return nil
}

// saveLocked 先写同目录临时文件再改名，保证记录文件要么是旧内容要么是新内容，调用方必须持有 mutex。
func (store *revocablePairingStore) saveLocked() error {
	if store.path == "" {
		return nil
	}

	content, err := json.Marshal(storedRevocablePairings{UUIDs: store.uuids})

	if err != nil {
		return fmt.Errorf("编码待取消配对记录失败: %w", err)
	}

	directory := filepath.Dir(store.path)

	if err := os.MkdirAll(directory, revocablePairingsDirMode); err != nil {
		return fmt.Errorf("创建待取消配对记录目录失败: %w", err)
	}

	tempFile, err := os.CreateTemp(directory, filepath.Base(store.path)+".*.tmp")

	if err != nil {
		return fmt.Errorf("创建待取消配对临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	if err := writeAndCloseTempFile(tempFile, content); err != nil {
		_ = os.Remove(tempPath)

		return err
	}

	if err := os.Chmod(tempPath, revocablePairingsFileMode); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("设置待取消配对临时文件权限失败: %w", err)
	}

	if err := renameWithRetry(tempPath, store.path); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("保存待取消配对记录失败: %w", err)
	}

	return nil
}

// renameWithRetry 在限定时间内重试改名，跳过其他进程短暂打开目标文件导致的失败。
func renameWithRetry(sourcePath string, targetPath string) error {
	deadline := time.Now().Add(revocablePairingsRenameTimeout)

	for {
		err := os.Rename(sourcePath, targetPath)

		if err == nil || time.Now().After(deadline) {
			return err
		}

		time.Sleep(revocablePairingsRenameInterval)
	}
}

// writeAndCloseTempFile 写入内容并刷新到磁盘后关闭临时文件。
func writeAndCloseTempFile(tempFile *os.File, content []byte) error {
	if _, err := tempFile.Write(content); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("写入待取消配对临时文件失败: %w", err)
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("刷新待取消配对临时文件失败: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("关闭待取消配对临时文件失败: %w", err)
	}

	return nil
}
