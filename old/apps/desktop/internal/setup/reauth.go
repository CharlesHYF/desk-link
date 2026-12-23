// 保存每用户权限状态并判定更新后是否需要重新授权
// 创建日期：2026-12-04
// 修改日期：2026-12-09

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

// ReauthState 是上次检测到的 Sunshine 签名身份与授权情况。
type ReauthState struct {
	SignatureIdentity string `json:"signatureIdentity"`
	WasAllGranted     bool   `json:"wasAllGranted"`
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

// Load 读取 Sunshine 权限状态，旧版 DeskLink 自身状态不作为授权基线。
func (store *FileReauthStore) Load() (ReauthState, bool, error) {
	content, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return ReauthState{}, false, nil
	}

	if err != nil {
		return ReauthState{}, false, fmt.Errorf("读取权限状态文件 %s 失败: %w", store.path, err)
	}

	var state ReauthState
	if json.Unmarshal(content, &state) != nil || state.SignatureIdentity == "" {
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
func (service *Service) judgeReauth(identity string, response PermissionStatusResponse) (bool, error) {
	if !hasKnownPermissions(identity, response) {
		return false, nil
	}

	service.reauthLock.Lock()
	defer service.reauthLock.Unlock()

	isAllGranted := permissionIsSatisfied(response.ScreenRecording) && permissionIsSatisfied(response.Input)

	state, isFound, err := service.ReauthStore.Load()
	if err != nil {
		return false, err
	}

	if !isFound {
		return false, service.ReauthStore.Save(ReauthState{SignatureIdentity: identity, WasAllGranted: isAllGranted})
	}

	if isAllGranted {
		if state.SignatureIdentity == identity && state.WasAllGranted {
			return false, nil
		}

		return false, service.ReauthStore.Save(ReauthState{SignatureIdentity: identity, WasAllGranted: true})
	}

	return state.SignatureIdentity != identity && state.WasAllGranted, nil
}

// recordReauthAcknowledged 仅使用已确认的 Sunshine 状态更新当前授权基线。
func (service *Service) recordReauthAcknowledged(ctx context.Context) error {
	if service.GOOS != "darwin" {
		return nil
	}

	state := service.getSunshinePermissions(ctx)
	identity := state.GetSignatureIdentity()
	response := buildPermissionResponse(state)

	if !hasKnownPermissions(identity, response) {
		return nil
	}

	service.reauthLock.Lock()
	defer service.reauthLock.Unlock()

	return service.ReauthStore.Save(ReauthState{
		SignatureIdentity: identity,
		WasAllGranted:     permissionIsSatisfied(response.ScreenRecording) && permissionIsSatisfied(response.Input),
	})
}

func hasKnownPermissions(identity string, response PermissionStatusResponse) bool {
	return identity != "" &&
		response.ScreenRecording.Status != PermissionUnknown &&
		response.Input.Status != PermissionUnknown
}
