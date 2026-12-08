// 桌面设置 Wails 服务的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeChooser 是返回固定结果的假目录选择框，并记录收到的默认目录。
type fakeChooser struct {
	directory        string
	err              error
	receivedDefaults []string
}

func (fake *fakeChooser) ChooseDirectory(title string, defaultDirectory string) (string, error) {
	fake.receivedDefaults = append(fake.receivedDefaults, defaultDirectory)

	return fake.directory, fake.err
}

func TestSettingsServiceGetAndSave(t *testing.T) {
	store, path, defaultDir := newTestStore(t)
	service := NewSettingsService(store, nil)

	response, err := service.GetSettings()
	require.NoError(t, err)
	assert.Equal(t, SettingsResponse{
		IsCloseToTray:  true,
		Language:       "zh-CN",
		FileReceiveDir: defaultDir,
	}, response)

	receiveDir := t.TempDir()
	saved, err := service.SaveSettings(SettingsSaveRequest{
		IsOpenWindowAtLogin: true,
		IsCloseToTray:       false,
		Language:            "zh-CN",
		IsPrivacyAutoOn:     true,
		FileReceiveDir:      receiveDir,
	})
	require.NoError(t, err)
	assert.Equal(t, SettingsResponse{
		IsOpenWindowAtLogin: true,
		Language:            "zh-CN",
		IsPrivacyAutoOn:     true,
		FileReceiveDir:      receiveDir,
	}, saved)
	assert.FileExists(t, path)
}

func TestSettingsServiceSaveRejectsInvalidRequest(t *testing.T) {
	store, path, _ := newTestStore(t)
	service := NewSettingsService(store, nil)

	_, err := service.SaveSettings(SettingsSaveRequest{
		Language:       "en",
		FileReceiveDir: t.TempDir(),
	})
	require.ErrorIs(t, err, ErrUnsupportedLanguage)

	_, err = service.SaveSettings(SettingsSaveRequest{
		Language:       "zh-CN",
		FileReceiveDir: filepath.Join(t.TempDir(), "missing"),
	})
	require.ErrorIs(t, err, ErrFileReceiveDirNotFound)

	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err), "校验失败不写文件")
}

func TestSettingsServiceChooseFileReceiveDir(t *testing.T) {
	store, _, defaultDir := newTestStore(t)
	chooser := &fakeChooser{directory: "/picked"}
	service := NewSettingsService(store, chooser)

	directory, err := service.ChooseFileReceiveDir()
	require.NoError(t, err)
	assert.Equal(t, "/picked", directory)
	assert.Equal(t, []string{defaultDir}, chooser.receivedDefaults)
	assert.Equal(t, defaultDir, store.Get().FileReceiveDir, "选择目录不直接保存设置")

	chooser.directory = ""
	directory, err = service.ChooseFileReceiveDir()
	require.NoError(t, err)
	assert.Empty(t, directory, "用户取消返回空串")
}

func TestSettingsServiceChooseFileReceiveDirErrors(t *testing.T) {
	store, _, _ := newTestStore(t)

	_, err := NewSettingsService(store, nil).ChooseFileReceiveDir()
	require.ErrorIs(t, err, ErrDirectoryChooserUnavailable)

	cause := errors.New("对话框崩溃")
	_, err = NewSettingsService(store, &fakeChooser{err: cause}).ChooseFileReceiveDir()
	require.ErrorIs(t, err, cause)
}
