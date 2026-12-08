// 暴露给桌面界面的设置读取、保存与文件接收目录选择
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package settings

import (
	"errors"
	"fmt"
)

// DirectoryChooser 打开系统目录选择框，用户取消时返回空串，真实实现由 Wails 对话框提供。
type DirectoryChooser interface {
	ChooseDirectory(title string, defaultDirectory string) (string, error)
}

// ErrDirectoryChooserUnavailable 表示没有可用的系统目录选择框。
var ErrDirectoryChooserUnavailable = errors.New("目录选择框不可用")

// chooseDirectoryTitle 是目录选择框的标题。
const chooseDirectoryTitle = "选择文件接收目录"

// SettingsResponse 是返回给界面的全部设置。
type SettingsResponse struct {
	IsOpenWindowAtLogin bool   `json:"isOpenWindowAtLogin"`
	IsCloseToTray       bool   `json:"isCloseToTray"`
	Language            string `json:"language"`
	IsPrivacyAutoOn     bool   `json:"isPrivacyAutoOn"`
	FileReceiveDir      string `json:"fileReceiveDir"`
}

// SettingsSaveRequest 是界面提交的全量设置。
type SettingsSaveRequest struct {
	IsOpenWindowAtLogin bool   `json:"isOpenWindowAtLogin"`
	IsCloseToTray       bool   `json:"isCloseToTray"`
	Language            string `json:"language"`
	IsPrivacyAutoOn     bool   `json:"isPrivacyAutoOn"`
	FileReceiveDir      string `json:"fileReceiveDir"`
}

// SettingsService 是暴露给界面的 Wails 服务，方法名与 JSON 字段名是界面的调用契约，不得改名。
type SettingsService struct {
	store   *Store
	chooser DirectoryChooser
}

// NewSettingsService 创建设置服务，chooser 为空时 ChooseFileReceiveDir 返回错误。
func NewSettingsService(store *Store, chooser DirectoryChooser) *SettingsService {
	return &SettingsService{
		store:   store,
		chooser: chooser,
	}
}

// GetSettings 获取当前全部设置。
func (service *SettingsService) GetSettings() (SettingsResponse, error) {
	return buildSettingsResponse(service.store.Get()), nil
}

// SaveSettings 保存全量设置，语言或文件接收目录不合法时返回中文错误且不写文件。
func (service *SettingsService) SaveSettings(request SettingsSaveRequest) (SettingsResponse, error) {
	next := Settings(request)

	if err := service.store.Save(next); err != nil {
		return SettingsResponse{}, err
	}

	return buildSettingsResponse(service.store.Get()), nil
}

// ChooseFileReceiveDir 打开系统目录选择框并返回所选目录，用户取消返回空串，不保存设置。
func (service *SettingsService) ChooseFileReceiveDir() (string, error) {
	if service.chooser == nil {
		return "", ErrDirectoryChooserUnavailable
	}

	directory, err := service.chooser.ChooseDirectory(chooseDirectoryTitle, service.store.Get().FileReceiveDir)

	if err != nil {
		return "", fmt.Errorf("打开目录选择框失败: %w", err)
	}

	return directory, nil
}

// buildSettingsResponse 把存储的设置组装为界面结构。
func buildSettingsResponse(current Settings) SettingsResponse {
	return SettingsResponse(current)
}
