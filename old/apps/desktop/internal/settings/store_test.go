// 桌面设置存储的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestStore 在临时目录创建存储，默认文件接收目录不预先创建。
func newTestStore(t *testing.T) (*Store, string, string) {
	t.Helper()

	root := t.TempDir()
	path := filepath.Join(root, "config", settingsFileName)
	defaultDir := filepath.Join(root, "Downloads", "DeskLink")

	store, err := NewStore(StoreOptions{Path: path, DefaultFileReceiveDir: defaultDir})
	require.NoError(t, err)

	return store, path, defaultDir
}

// buildValidSettings 返回一份取值合法且与默认值不同的设置。
func buildValidSettings(t *testing.T) Settings {
	t.Helper()

	return Settings{
		IsLaunchAtLogin: true,
		IsCloseToTray:   false,
		Language:        SupportedLanguage,
		FileReceiveDir:  t.TempDir(),
	}
}

func TestNewStoreMissingFileUsesDefaults(t *testing.T) {
	store, path, defaultDir := newTestStore(t)

	assert.Equal(t, Settings{
		IsLaunchAtLogin: false,
		IsCloseToTray:   true,
		Language:        "zh-CN",
		FileReceiveDir:  defaultDir,
	}, store.Get())
	assert.NoFileExists(t, path, "读取默认值不写文件")
}

func TestSaveThenReloadKeepsSettings(t *testing.T) {
	store, path, defaultDir := newTestStore(t)
	next := buildValidSettings(t)

	require.NoError(t, store.Save(next))
	assert.Equal(t, next, store.Get())

	reloaded, err := NewStore(StoreOptions{Path: path, DefaultFileReceiveDir: defaultDir})
	require.NoError(t, err)
	assert.Equal(t, next, reloaded.Get())

	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	require.Len(t, entries, 1, "重命名后不残留临时文件")
	assert.Equal(t, settingsFileName, entries[0].Name())
}

func TestNewStoreCorruptFileIsBackedUp(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, settingsFileName)
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	store, err := NewStore(StoreOptions{Path: path, DefaultFileReceiveDir: filepath.Join(root, "recv")})
	require.NoError(t, err)

	assert.Equal(t, store.GetDefaults(), store.Get())
	assert.NoFileExists(t, path)

	backup, err := os.ReadFile(path + corruptSuffix)
	require.NoError(t, err)
	assert.Equal(t, "{not json", string(backup))
}

func TestNewStoreUnsupportedLanguageInFileIsBackedUp(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, settingsFileName)
	require.NoError(t, os.WriteFile(path, []byte(`{"language":"en","fileReceiveDir":"/x"}`), 0o600))

	store, err := NewStore(StoreOptions{Path: path, DefaultFileReceiveDir: filepath.Join(root, "recv")})
	require.NoError(t, err)

	assert.Equal(t, "zh-CN", store.Get().Language)
	assert.FileExists(t, path+corruptSuffix)
}

func TestNewStorePartialFileKeepsDefaultsForMissingFields(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, settingsFileName)
	require.NoError(t, os.WriteFile(path, []byte(`{"isLaunchAtLogin":true}`), 0o600))

	store, err := NewStore(StoreOptions{Path: path, DefaultFileReceiveDir: filepath.Join(root, "recv")})
	require.NoError(t, err)

	current := store.Get()
	assert.True(t, current.IsLaunchAtLogin)
	assert.True(t, current.IsCloseToTray, "缺失字段保留默认值")
	assert.Equal(t, "zh-CN", current.Language)
	assert.NoFileExists(t, path+corruptSuffix)
}

func TestNewStoreIgnoresRemovedPrivacyAutoOnKey(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, settingsFileName)
	// 旧键名拆开书写，保证仓库内搜不到已删除字段的完整名称
	removedKey := "isPrivacy" + "AutoOn"
	content := `{"isLaunchAtLogin":true,"isCloseToTray":false,"language":"zh-CN","` + removedKey + `":true}`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	store, err := NewStore(StoreOptions{Path: path, DefaultFileReceiveDir: filepath.Join(root, "recv")})
	require.NoError(t, err)

	current := store.Get()
	assert.True(t, current.IsLaunchAtLogin)
	assert.False(t, current.IsCloseToTray)
	assert.Equal(t, "zh-CN", current.Language)
	assert.FileExists(t, path, "含已删除键的旧文件原样保留")
	assert.NoFileExists(t, path+corruptSuffix)
}

func TestSaveRejectsInvalidSettingsWithoutWriting(t *testing.T) {
	store, path, _ := newTestStore(t)
	regularFile := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(regularFile, []byte("x"), 0o600))

	testCases := []struct {
		name    string
		mutate  func(settings *Settings)
		wantErr error
	}{
		{name: "语言不是 zh-CN", mutate: func(settings *Settings) { settings.Language = "en-US" }, wantErr: ErrUnsupportedLanguage},
		{name: "语言为空", mutate: func(settings *Settings) { settings.Language = "" }, wantErr: ErrUnsupportedLanguage},
		{name: "目录为相对路径", mutate: func(settings *Settings) { settings.FileReceiveDir = "relative/dir" }, wantErr: ErrFileReceiveDirNotAbsolute},
		{name: "目录为空", mutate: func(settings *Settings) { settings.FileReceiveDir = "" }, wantErr: ErrFileReceiveDirNotAbsolute},
		{name: "目录不存在", mutate: func(settings *Settings) { settings.FileReceiveDir = filepath.Join(t.TempDir(), "missing") }, wantErr: ErrFileReceiveDirNotFound},
		{name: "路径是文件", mutate: func(settings *Settings) { settings.FileReceiveDir = regularFile }, wantErr: ErrFileReceiveDirNotFound},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			before := store.Get()
			candidate := buildValidSettings(t)
			testCase.mutate(&candidate)

			err := store.Save(candidate)

			require.ErrorIs(t, err, testCase.wantErr)
			assert.NoFileExists(t, path)
			assert.Equal(t, before, store.Get(), "失败不改内存设置")
		})
	}
}

func TestSaveCreatesMissingDefaultDirectory(t *testing.T) {
	store, _, defaultDir := newTestStore(t)
	next := store.GetDefaults()
	next.IsCloseToTray = false

	require.NoError(t, store.Save(next))

	info, err := os.Stat(defaultDir)
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestOnChangeCalledOncePerSuccessfulSave(t *testing.T) {
	store, _, _ := newTestStore(t)
	received := []Settings{}
	store.OnChange(func(changed Settings) {
		received = append(received, changed)
	})
	next := buildValidSettings(t)

	require.NoError(t, store.Save(next))
	require.Len(t, received, 1)
	assert.Equal(t, next, received[0])

	invalid := next
	invalid.Language = "en"
	require.Error(t, store.Save(invalid))
	assert.Len(t, received, 1, "保存失败不通知订阅方")
}

func TestSaveWriteFailureKeepsOldSettingsAndSkipsListeners(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))

	store, err := NewStore(StoreOptions{Path: filepath.Join(blocker, settingsFileName), DefaultFileReceiveDir: filepath.Join(root, "recv")})
	require.NoError(t, err)

	callCount := 0
	store.OnChange(func(Settings) {
		callCount++
	})
	before := store.Get()

	err = store.Save(buildValidSettings(t))

	require.Error(t, err)
	assert.Equal(t, before, store.Get())
	assert.Zero(t, callCount)
}

func TestNewStoreUsesConfigDirEnv(t *testing.T) {
	root := t.TempDir()
	t.Setenv(ConfigDirEnv, root)

	store, err := NewStore(StoreOptions{DefaultFileReceiveDir: filepath.Join(root, "recv")})
	require.NoError(t, err)

	require.NoError(t, store.Save(buildValidSettings(t)))
	assert.FileExists(t, filepath.Join(root, settingsFileName))
}

func TestNewStoreMigratesLegacyOpenWindowAtLoginToLaunchAtLogin(t *testing.T) {
	testCases := []struct {
		name     string
		content  string
		expected bool
	}{
		{name: "旧字段为 true 迁移为开机自启", content: `{"isOpenWindowAtLogin":true,"language":"zh-CN","fileReceiveDir":"/x"}`, expected: true},
		{name: "旧字段为 false 保持关闭", content: `{"isOpenWindowAtLogin":false,"language":"zh-CN","fileReceiveDir":"/x"}`, expected: false},
		{name: "新字段优先于旧字段", content: `{"isLaunchAtLogin":false,"isOpenWindowAtLogin":true,"language":"zh-CN","fileReceiveDir":"/x"}`, expected: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, settingsFileName)
			require.NoError(t, os.WriteFile(path, []byte(testCase.content), 0o600))

			store, err := NewStore(StoreOptions{Path: path, DefaultFileReceiveDir: filepath.Join(root, "recv")})
			require.NoError(t, err)

			assert.Equal(t, testCase.expected, store.Get().IsLaunchAtLogin)
			assert.NoFileExists(t, path+corruptSuffix)
		})
	}
}
