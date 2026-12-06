// 保存每用户权限状态并判定更新后是否需要重新授权
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// reauthDirPermission 是权限状态目录的权限位。
const reauthDirPermission = 0o755

// reauthFilePermission 是权限状态文件的权限位。
const reauthFilePermission = 0o644

// ReauthState 是上次检测时记录的版本与授权情况。
type ReauthState struct {
	LastVersion   string `json:"lastVersion"`
	WasAllGranted bool   `json:"wasAllGranted"`
}

// ReauthStore 读写权限状态，Load 在无记录或记录损坏时返回 isFound 为 false。
type ReauthStore interface {
	Load() (state ReauthState, isFound bool, err error)
	Save(state ReauthState) error
}

// FileReauthStore 把权限状态保存为单个 JSON 文件。
type FileReauthStore struct {
	path string
}

// NewFileReauthStore 创建保存到指定路径的权限状态存储。
func NewFileReauthStore(path string) *FileReauthStore {
	return &FileReauthStore{path: path}
}

// Load 读取权限状态，文件不存在、损坏或缺少版本号都视为无记录。
func (store *FileReauthStore) Load() (ReauthState, bool, error) {
	content, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return ReauthState{}, false, nil
	}

	if err != nil {
		return ReauthState{}, false, fmt.Errorf("读取权限状态文件 %s 失败: %w", store.path, err)
	}

	var state ReauthState
	if json.Unmarshal(content, &state) != nil || state.LastVersion == "" {
		return ReauthState{}, false, nil
	}

	return state, true, nil
}

// Save 先写临时文件再重命名，避免写到一半留下损坏文件。
func (store *FileReauthStore) Save(state ReauthState) error {
	content, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("编码权限状态失败: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(store.path), reauthDirPermission)
	if err != nil {
		return fmt.Errorf("创建权限状态目录失败: %w", err)
	}

	partPath := store.path + ".part"
	err = os.WriteFile(partPath, content, reauthFilePermission)
	if err != nil {
		return fmt.Errorf("写入权限状态文件 %s 失败: %w", partPath, err)
	}

	err = os.Rename(partPath, store.path)
	if err != nil {
		return fmt.Errorf("替换权限状态文件 %s 失败: %w", store.path, err)
	}

	return nil
}

// judgeReauth 判定是否需要重新授权，并在需要时更新状态文件基线。
func (service *Service) judgeReauth(screenRecording string, accessibility string) (bool, error) {
	if screenRecording == PermissionNotRequired && accessibility == PermissionNotRequired {
		return false, nil
	}

	service.reauthLock.Lock()
	defer service.reauthLock.Unlock()

	currentVersion := service.GetVersion()
	isAllGranted := checkAllPermissionsSatisfied(screenRecording, accessibility)

	state, isFound, err := service.ReauthStore.Load()
	if err != nil {
		return false, err
	}

	if !isFound {
		return false, service.ReauthStore.Save(ReauthState{LastVersion: currentVersion, WasAllGranted: isAllGranted})
	}

	if isAllGranted {
		if state.LastVersion == currentVersion && state.WasAllGranted {
			return false, nil
		}

		return false, service.ReauthStore.Save(ReauthState{LastVersion: currentVersion, WasAllGranted: true})
	}

	return state.LastVersion != currentVersion && state.WasAllGranted, nil
}

// recordReauthAcknowledged 把当前版本与当前授权情况记为新的基线。
func (service *Service) recordReauthAcknowledged(_ context.Context) error {
	screenRecording := service.PermissionProbe.CheckScreenRecording()
	accessibility := service.PermissionProbe.CheckAccessibility()

	service.reauthLock.Lock()
	defer service.reauthLock.Unlock()

	state := ReauthState{
		LastVersion:   service.GetVersion(),
		WasAllGranted: checkAllPermissionsSatisfied(screenRecording, accessibility),
	}

	return service.ReauthStore.Save(state)
}
