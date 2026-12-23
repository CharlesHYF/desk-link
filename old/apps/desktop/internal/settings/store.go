// 桌面端设置的读取、校验与原子保存，保存成功后通知变更订阅方
// 创建日期：2026-12-08
// 修改日期：2026-12-12

// Package settings 保存桌面应用的用户设置，并提供给界面与 Go 侧读取。
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// ConfigDirEnv 覆盖设置文件所在目录，测试与便携部署使用。
const ConfigDirEnv = "DESKLINK_DESKTOP_CONFIG_DIR"

// SupportedLanguage 是 1.0 唯一接受的界面语言。
const SupportedLanguage = "zh-CN"

// configDirName 与 settingsFileName 组成默认路径 <用户配置目录>/DeskLink/desktop-settings.json。
const (
	configDirName    = "DeskLink"
	settingsFileName = "desktop-settings.json"
)

// corruptSuffix 是损坏文件备份的后缀。
const corruptSuffix = ".corrupt"

// directoryMode 与 fileMode 是设置目录与文件的权限。
const (
	directoryMode = 0o700
	fileMode      = 0o600
)

// ErrUnsupportedLanguage 表示语言不是 zh-CN。
var ErrUnsupportedLanguage = errors.New("不支持的界面语言，1.0 仅支持 zh-CN")

// ErrFileReceiveDirNotAbsolute 表示文件接收目录不是绝对路径。
var ErrFileReceiveDirNotAbsolute = errors.New("文件接收目录必须是绝对路径")

// ErrFileReceiveDirNotFound 表示文件接收目录不存在或不是目录。
var ErrFileReceiveDirNotFound = errors.New("文件接收目录不存在，请选择一个已有的文件夹")

// Settings 是桌面端的全部用户设置，JSON 字段名是界面的调用契约。
type Settings struct {
	IsLaunchAtLogin bool   `json:"isLaunchAtLogin"`
	IsCloseToTray   bool   `json:"isCloseToTray"`
	Language        string `json:"language"`
	FileReceiveDir  string `json:"fileReceiveDir"`
}

// legacyLaunchSettings 读取开机自启字段与 2026-12-12 之前的开机打开窗口字段，用于迁移旧设置文件。
type legacyLaunchSettings struct {
	IsLaunchAtLogin     *bool `json:"isLaunchAtLogin"`
	IsOpenWindowAtLogin *bool `json:"isOpenWindowAtLogin"`
}

// StoreOptions 是 Store 的可注入依赖，字段为空时使用真实默认值。
type StoreOptions struct {
	Path                  string
	DefaultFileReceiveDir string
	Logger                *slog.Logger
}

// Store 读写 desktop-settings.json，写入先写临时文件再重命名，方法可并发调用。
type Store struct {
	path                  string
	defaultFileReceiveDir string
	logger                *slog.Logger
	mutex                 sync.Mutex
	current               Settings
	listeners             []func(Settings)
}

// NewStore 创建存储并读取设置文件，文件缺失使用默认值，损坏时备份为 .corrupt 后使用默认值。
func NewStore(options StoreOptions) (*Store, error) {
	if options.Path == "" {
		path, err := resolveSettingsPath()

		if err != nil {
			return nil, err
		}

		options.Path = path
	}

	if options.DefaultFileReceiveDir == "" {
		receiveDir, err := resolveDefaultFileReceiveDir()

		if err != nil {
			return nil, err
		}

		options.DefaultFileReceiveDir = receiveDir
	}

	if options.Logger == nil {
		options.Logger = slog.Default()
	}

	store := &Store{
		path:                  options.Path,
		defaultFileReceiveDir: options.DefaultFileReceiveDir,
		logger:                options.Logger,
	}
	store.current = store.loadSettings()

	return store, nil
}

// resolveSettingsPath 返回设置文件路径，环境变量 DESKLINK_DESKTOP_CONFIG_DIR 优先。
func resolveSettingsPath() (string, error) {
	if override := os.Getenv(ConfigDirEnv); override != "" {
		return filepath.Join(override, settingsFileName), nil
	}

	configDir, err := os.UserConfigDir()

	if err != nil {
		return "", fmt.Errorf("获取用户配置目录失败: %w", err)
	}

	return filepath.Join(configDir, configDirName, settingsFileName), nil
}

// resolveDefaultFileReceiveDir 返回默认文件接收目录，位于用户主目录的 Downloads 下的 DeskLink 子目录。
func resolveDefaultFileReceiveDir() (string, error) {
	homeDir, err := os.UserHomeDir()

	if err != nil {
		return "", fmt.Errorf("获取用户主目录失败: %w", err)
	}

	return filepath.Join(homeDir, "Downloads", configDirName), nil
}

// Get 返回当前设置的副本。
func (store *Store) Get() Settings {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return store.current
}

// OnChange 订阅设置保存成功事件，回调在保存的调用方 goroutine 中按订阅顺序执行一次。
func (store *Store) OnChange(listener func(Settings)) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.listeners = append(store.listeners, listener)
}

// Save 校验并保存全量设置，成功后通知订阅方，校验或写入失败时不改动文件与内存中的设置。
func (store *Store) Save(next Settings) error {
	if err := store.validate(next); err != nil {
		return err
	}

	store.mutex.Lock()

	if err := store.writeSettings(next); err != nil {
		store.mutex.Unlock()

		return err
	}

	store.current = next
	listeners := append([]func(Settings){}, store.listeners...)
	store.mutex.Unlock()

	for _, listener := range listeners {
		listener(next)
	}

	return nil
}

// GetDefaults 返回默认设置。
func (store *Store) GetDefaults() Settings {
	return Settings{
		IsLaunchAtLogin: false,
		IsCloseToTray:   true,
		Language:        SupportedLanguage,
		FileReceiveDir:  store.defaultFileReceiveDir,
	}
}

// validate 校验语言与文件接收目录，默认目录尚未创建时先创建，其他目录必须已存在。
func (store *Store) validate(candidate Settings) error {
	if candidate.Language != SupportedLanguage {
		return ErrUnsupportedLanguage
	}

	if !filepath.IsAbs(candidate.FileReceiveDir) {
		return ErrFileReceiveDirNotAbsolute
	}

	info, err := os.Stat(candidate.FileReceiveDir)

	if errors.Is(err, os.ErrNotExist) && filepath.Clean(candidate.FileReceiveDir) == filepath.Clean(store.defaultFileReceiveDir) {
		if mkdirErr := os.MkdirAll(candidate.FileReceiveDir, directoryMode); mkdirErr != nil {
			return fmt.Errorf("创建默认文件接收目录失败: %w", mkdirErr)
		}

		return nil
	}

	if err != nil || !info.IsDir() {
		return ErrFileReceiveDirNotFound
	}

	return nil
}

// loadSettings 读取设置文件，缺失、损坏或不可读时返回默认值，并保证语言取值合法。
func (store *Store) loadSettings() Settings {
	loaded := store.GetDefaults()
	content, err := os.ReadFile(store.path)

	if errors.Is(err, os.ErrNotExist) {
		return loaded
	}

	if err != nil {
		store.logger.Error("读取桌面设置失败，使用默认值", "path", store.path, "error", err)

		return store.GetDefaults()
	}

	if err := json.Unmarshal(content, &loaded); err != nil {
		store.backupCorruptFile(err)

		return store.GetDefaults()
	}

	if loaded.Language != SupportedLanguage || loaded.FileReceiveDir == "" {
		store.backupCorruptFile(errors.New("语言或文件接收目录取值无效"))

		return store.GetDefaults()
	}

	loaded.IsLaunchAtLogin = resolveLaunchAtLogin(content, loaded.IsLaunchAtLogin)

	return loaded
}

// resolveLaunchAtLogin 在文件没有开机自启字段时沿用旧的开机打开窗口字段，开启过打开窗口说明用户需要开机启动。
func resolveLaunchAtLogin(content []byte, current bool) bool {
	var legacy legacyLaunchSettings

	if err := json.Unmarshal(content, &legacy); err != nil {
		return current
	}

	if legacy.IsLaunchAtLogin != nil || legacy.IsOpenWindowAtLogin == nil {
		return current
	}

	return *legacy.IsOpenWindowAtLogin
}

// backupCorruptFile 把损坏的设置文件改名为 .corrupt 并记录日志，改名失败只记录日志。
func (store *Store) backupCorruptFile(cause error) {
	backupPath := store.path + corruptSuffix

	if err := os.Rename(store.path, backupPath); err != nil {
		store.logger.Error("备份损坏的桌面设置失败", "path", store.path, "error", err)
	}

	store.logger.Warn("桌面设置文件已损坏，已备份并使用默认值", "path", store.path, "backup", backupPath, "cause", cause)
}

// writeSettings 先写同目录临时文件再重命名为设置文件，调用方必须持有 mutex。
func (store *Store) writeSettings(next Settings) error {
	content, err := json.MarshalIndent(next, "", "  ")

	if err != nil {
		return fmt.Errorf("编码桌面设置失败: %w", err)
	}

	directory := filepath.Dir(store.path)

	if err := os.MkdirAll(directory, directoryMode); err != nil {
		return fmt.Errorf("创建桌面设置目录失败: %w", err)
	}

	tempFile, err := os.CreateTemp(directory, settingsFileName+".*.tmp")

	if err != nil {
		return fmt.Errorf("创建桌面设置临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	if _, err := tempFile.Write(content); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)

		return fmt.Errorf("写入桌面设置临时文件失败: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("关闭桌面设置临时文件失败: %w", err)
	}

	if err := os.Chmod(tempPath, fileMode); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("设置桌面设置文件权限失败: %w", err)
	}

	if err := os.Rename(tempPath, store.path); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("替换桌面设置文件失败: %w", err)
	}

	return nil
}
