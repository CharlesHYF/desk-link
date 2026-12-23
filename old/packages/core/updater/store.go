// 保存自动检查开关与待确认的安装记录
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Settings 是更新相关的用户设置，默认开启自动检查。
type Settings struct {
	IsAutoCheckEnabled bool
}

// PendingInstall 记录已经交给安装流程但还没确认结果的更新。
type PendingInstall struct {
	TargetVersion string
	StartedAt     time.Time
}

// Store 持久化更新设置与待确认的安装记录。
type Store interface {
	LoadSettings() (Settings, error)
	SaveSettings(settings Settings) error
	LoadPending() (PendingInstall, bool, error)
	SavePending(pending PendingInstall) error
	ClearPending() error
}

// storedState 是 update.json 的内容，开关存为"关闭"使文件缺失或缺字段时默认开启。
type storedState struct {
	IsAutoCheckDisabled bool           `json:"isAutoCheckDisabled"`
	Pending             *storedPending `json:"pending,omitempty"`
}

// storedPending 是 update.json 中待确认安装记录的格式。
type storedPending struct {
	TargetVersion string    `json:"targetVersion"`
	StartedAt     time.Time `json:"startedAt"`
}

// FileStore 把状态保存为单个 JSON 文件，文件不存在时按默认值处理。
type FileStore struct {
	path  string
	mutex sync.Mutex
}

// NewFileStore 创建文件存储，path 是 update.json 的完整路径。
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// LoadSettings 读取设置，文件不存在或损坏时返回默认设置，损坏时同时返回错误。
func (store *FileStore) LoadSettings() (Settings, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	state, err := store.readState()

	return Settings{IsAutoCheckEnabled: !state.IsAutoCheckDisabled}, err
}

// SaveSettings 保存设置并保留待确认记录。
func (store *FileStore) SaveSettings(settings Settings) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	state, _ := store.readState()
	state.IsAutoCheckDisabled = !settings.IsAutoCheckEnabled

	return store.writeState(state)
}

// LoadPending 读取待确认的安装记录，没有记录时第二个返回值为 false。
func (store *FileStore) LoadPending() (PendingInstall, bool, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	state, err := store.readState()
	if err != nil || state.Pending == nil {
		return PendingInstall{}, false, err
	}

	return PendingInstall{TargetVersion: state.Pending.TargetVersion, StartedAt: state.Pending.StartedAt}, true, nil
}

// SavePending 写入待确认的安装记录并保留设置。
func (store *FileStore) SavePending(pending PendingInstall) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	state, _ := store.readState()
	state.Pending = &storedPending{TargetVersion: pending.TargetVersion, StartedAt: pending.StartedAt}

	return store.writeState(state)
}

// ClearPending 清除待确认的安装记录并保留设置。
func (store *FileStore) ClearPending() error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	state, _ := store.readState()
	state.Pending = nil

	return store.writeState(state)
}

// readState 读取 JSON 文件，不存在返回零值，内容损坏返回零值与错误。
func (store *FileStore) readState() (storedState, error) {
	content, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return storedState{}, nil
	}

	if err != nil {
		return storedState{}, fmt.Errorf("读取更新状态文件 %s 失败: %w", store.path, err)
	}

	var state storedState
	if err := json.Unmarshal(content, &state); err != nil {
		return storedState{}, fmt.Errorf("更新状态文件 %s 已损坏: %w", store.path, err)
	}

	return state, nil
}

// writeState 先写临时文件再改名，避免写到一半时留下损坏文件。
func (store *FileStore) writeState(state storedState) error {
	content, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("序列化更新状态失败: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(store.path), 0o755); err != nil {
		return fmt.Errorf("创建更新状态目录失败: %w", err)
	}

	temporaryPath := store.path + ".tmp"
	if err := os.WriteFile(temporaryPath, content, 0o644); err != nil {
		return fmt.Errorf("写入更新状态文件失败: %w", err)
	}

	if err := os.Rename(temporaryPath, store.path); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("保存更新状态文件失败: %w", err)
	}

	return nil
}
