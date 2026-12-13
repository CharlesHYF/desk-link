// 控制端设备记录的 JSON 文件存储，保存各设备的配对状态、证书指纹与上次连接地址
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package connection

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// stateFileMode 是状态文件权限，只允许当前用户读写。
const stateFileMode = 0o600

// stateDirMode 是状态目录权限。
const stateDirMode = 0o700

// deviceRecord 是单台设备的持久化记录。
type deviceRecord struct {
	IsPaired bool `json:"is_paired"`
	// PeerFingerprint 是用户核对过的直连对端证书指纹，大写十六进制，为空表示尚未核对。
	PeerFingerprint string `json:"peer_fingerprint,omitempty"`
	// LastAddress 是按设备 ID 连接成功时对端的地址，用于区分设备 ID 不存在与对方离线。
	LastAddress string `json:"last_address,omitempty"`
}

// stateFile 是状态文件的 JSON 结构。
type stateFile struct {
	Devices map[string]deviceRecord `json:"devices"`
}

// deviceStore 以 JSON 文件保存设备记录，路径为空时只保存在内存中。
type deviceStore struct {
	path     string
	logger   *slog.Logger
	mutex    sync.Mutex
	isLoaded bool
	devices  map[string]deviceRecord
}

// newDeviceStore 创建存储，文件在第一次读写时才加载。
func newDeviceStore(path string, logger *slog.Logger) *deviceStore {
	return &deviceStore{
		path:    path,
		logger:  logger,
		devices: make(map[string]deviceRecord),
	}
}

// getRecord 返回设备记录，没有记录时返回零值。
func (store *deviceStore) getRecord(deviceID string) deviceRecord {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.loadLocked()

	return store.devices[deviceID]
}

// updateRecord 读取设备记录交给 mutate 修改后写回文件，写文件失败时内存中的修改仍保留。
func (store *deviceStore) updateRecord(deviceID string, mutate func(record *deviceRecord)) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.loadLocked()

	record := store.devices[deviceID]
	mutate(&record)
	store.devices[deviceID] = record

	return store.saveLocked()
}

// loadLocked 首次调用时读取状态文件，文件不存在按空处理，内容损坏时记录日志并按空处理。
func (store *deviceStore) loadLocked() {
	if store.isLoaded {
		return
	}

	store.isLoaded = true

	if store.path == "" {
		return
	}

	content, err := os.ReadFile(store.path)

	if errors.Is(err, os.ErrNotExist) {
		return
	}

	if err != nil {
		store.logger.Warn("读取设备记录失败，按空记录处理", "path", store.path, "error", err)

		return
	}

	var parsed stateFile

	if err := json.Unmarshal(content, &parsed); err != nil {
		store.logger.Warn("设备记录文件已损坏，按空记录处理", "path", store.path, "error", err)

		return
	}

	for deviceID, record := range parsed.Devices {
		store.devices[deviceID] = record
	}
}

// saveLocked 先写同目录临时文件再 rename 覆盖，避免中途失败留下半截文件。
func (store *deviceStore) saveLocked() error {
	if store.path == "" {
		return nil
	}

	content, err := json.Marshal(stateFile{Devices: store.devices})

	if err != nil {
		return fmt.Errorf("序列化设备记录失败: %w", err)
	}

	directory := filepath.Dir(store.path)

	if err := os.MkdirAll(directory, stateDirMode); err != nil {
		return fmt.Errorf("创建设备记录目录失败: %w", err)
	}

	tempFile, err := os.CreateTemp(directory, ".connection-state-*.tmp")

	if err != nil {
		return fmt.Errorf("创建设备记录临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	if err := writeStateTempFile(tempFile, content); err != nil {
		_ = os.Remove(tempPath)

		return err
	}

	if err := os.Rename(tempPath, store.path); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("替换设备记录文件失败: %w", err)
	}

	return nil
}

// writeStateTempFile 写入内容、设置权限、刷盘并关闭临时文件。
func writeStateTempFile(tempFile *os.File, content []byte) error {
	if _, err := tempFile.Write(content); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("写入设备记录临时文件失败: %w", err)
	}

	if err := tempFile.Chmod(stateFileMode); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("设置设备记录文件权限失败: %w", err)
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()

		return fmt.Errorf("刷新设备记录临时文件失败: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("关闭设备记录临时文件失败: %w", err)
	}

	return nil
}
