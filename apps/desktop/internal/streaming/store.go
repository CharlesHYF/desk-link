// 保存默认档位与每台设备的画质设置到用户配置目录的 quality.json
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package streaming

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
)

// storeVersion 是 quality.json 的格式版本。
const storeVersion = 1

// storeDirName 与 storeFileName 组成配置路径 <用户配置目录>/DeskLink/quality.json。
const (
	storeDirName  = "DeskLink"
	storeFileName = "quality.json"
)

// corruptSuffix 是损坏文件备份的后缀。
const corruptSuffix = ".corrupt"

// ErrUnsupportedPreset 表示档位不是 hd、balanced、smooth 之一。
var ErrUnsupportedPreset = errors.New("不支持的档位")

// CustomSetting 是自定义档位的参数。
type CustomSetting struct {
	Width       uint32  `json:"width"`
	Height      uint32  `json:"height"`
	FPS         uint32  `json:"fps"`
	BitrateMbps float64 `json:"bitrateMbps"`
	Codec       string  `json:"codec"`
	IsHDR       bool    `json:"isHdr"`
}

// DeviceSetting 是一台设备保存的画质设置，Preset 为空表示跟随默认档位。
type DeviceSetting struct {
	Preset    string         `json:"preset,omitempty"`
	DisplayID string         `json:"displayId"`
	Custom    *CustomSetting `json:"custom,omitempty"`
}

// storeFile 是 quality.json 的内容。
type storeFile struct {
	Version       int                      `json:"version"`
	DefaultPreset string                   `json:"defaultPreset"`
	Devices       map[string]DeviceSetting `json:"devices"`
}

// Store 读写 quality.json，写入先写临时文件再重命名，方法可并发调用。
type Store struct {
	path   string
	logger *slog.Logger
	mutex  sync.Mutex
	loaded *storeFile
}

// NewStore 创建存储，path 为空时使用 <用户配置目录>/DeskLink/quality.json。
func NewStore(path string, logger *slog.Logger) (*Store, error) {
	if path == "" {
		configDir, err := os.UserConfigDir()

		if err != nil {
			return nil, fmt.Errorf("获取用户配置目录失败: %w", err)
		}

		path = filepath.Join(configDir, storeDirName, storeFileName)
	}

	if logger == nil {
		logger = slog.Default()
	}

	return &Store{path: path, logger: logger}, nil
}

// IsSupportedPreset 判断档位是否是 hd、balanced、smooth 之一。
func IsSupportedPreset(preset string) bool {
	switch quality.Preset(preset) {
	case quality.PresetHD, quality.PresetBalanced, quality.PresetSmooth:
		return true
	default:
		return false
	}
}

// GetDefaultPreset 返回默认档位，没有保存时为均衡。
func (store *Store) GetDefaultPreset() string {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return store.loadLocked().DefaultPreset
}

// SetDefaultPreset 保存默认档位，档位不合法返回 ErrUnsupportedPreset。
func (store *Store) SetDefaultPreset(preset string) error {
	if !IsSupportedPreset(preset) {
		return ErrUnsupportedPreset
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	content := store.loadLocked()
	content.DefaultPreset = preset

	return store.writeLocked(content)
}

// GetDevice 返回设备保存的设置，没有保存档位时返回当前默认档位。
func (store *Store) GetDevice(deviceID string) DeviceSetting {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	content := store.loadLocked()
	setting := content.Devices[deviceID]

	if setting.Preset == "" {
		setting.Preset = content.DefaultPreset
	}

	return setting
}

// SetDeviceDisplay 只记住设备选中的显示器，不改动该设备的档位，没有单独保存档位的设备继续跟随默认档位。
func (store *Store) SetDeviceDisplay(deviceID string, displayID string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	content := store.loadLocked()
	setting := content.Devices[deviceID]
	setting.DisplayID = displayID
	content.Devices[deviceID] = setting

	return store.writeLocked(content)
}

// SaveDevice 保存设备设置，只改这一台设备。
func (store *Store) SaveDevice(deviceID string, setting DeviceSetting) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	content := store.loadLocked()
	content.Devices[deviceID] = setting

	return store.writeLocked(content)
}

// loadLocked 读取并缓存文件内容，文件不存在用默认值，损坏时备份为 .corrupt 并用默认值，调用方必须持有 mutex。
func (store *Store) loadLocked() *storeFile {
	if store.loaded != nil {
		return store.loaded
	}

	store.loaded = store.readFile()

	return store.loaded
}

// readFile 读取 quality.json，任何失败都返回默认内容。
func (store *Store) readFile() *storeFile {
	content, err := os.ReadFile(store.path)

	if errors.Is(err, os.ErrNotExist) {
		return buildDefaultStoreFile()
	}

	if err != nil {
		store.logger.Error("读取画质设置失败，使用默认值", "path", store.path, "error", err)

		return buildDefaultStoreFile()
	}

	parsed := storeFile{}

	if err := json.Unmarshal(content, &parsed); err != nil {
		store.backupCorruptFile(err)

		return buildDefaultStoreFile()
	}

	return normalizeStoreFile(parsed)
}

// backupCorruptFile 把损坏的文件重命名为 .corrupt 备份并记录日志。
func (store *Store) backupCorruptFile(parseError error) {
	backupPath := store.path + corruptSuffix
	store.logger.Error("画质设置文件损坏，已备份并使用默认值", "path", store.path, "backup", backupPath, "error", parseError)

	if err := os.Rename(store.path, backupPath); err != nil {
		store.logger.Error("备份损坏的画质设置文件失败", "path", store.path, "error", err)
	}
}

// writeLocked 写入临时文件后重命名覆盖，调用方必须持有 mutex。
func (store *Store) writeLocked(content *storeFile) error {
	encoded, err := json.MarshalIndent(content, "", "  ")

	if err != nil {
		return fmt.Errorf("编码画质设置失败: %w", err)
	}

	directory := filepath.Dir(store.path)

	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("创建画质设置目录失败: %w", err)
	}

	temporary, err := os.CreateTemp(directory, storeFileName+".*.tmp")

	if err != nil {
		return fmt.Errorf("创建画质设置临时文件失败: %w", err)
	}

	temporaryPath := temporary.Name()

	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("写入画质设置临时文件失败: %w", err)
	}

	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("关闭画质设置临时文件失败: %w", err)
	}

	if err := os.Rename(temporaryPath, store.path); err != nil {
		_ = os.Remove(temporaryPath)

		return fmt.Errorf("替换画质设置文件失败: %w", err)
	}

	return nil
}

// buildDefaultStoreFile 返回默认内容，默认档位为均衡。
func buildDefaultStoreFile() *storeFile {
	return &storeFile{
		Version:       storeVersion,
		DefaultPreset: string(quality.PresetBalanced),
		Devices:       map[string]DeviceSetting{},
	}
}

// normalizeStoreFile 把缺失或非法的默认档位与设备表补成默认值。
func normalizeStoreFile(content storeFile) *storeFile {
	content.Version = storeVersion

	if !IsSupportedPreset(content.DefaultPreset) {
		content.DefaultPreset = string(quality.PresetBalanced)
	}

	if content.Devices == nil {
		content.Devices = map[string]DeviceSetting{}
	}

	return &content
}
