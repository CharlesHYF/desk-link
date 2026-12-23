// 登录项 plist 与 Run 值的写入、幂等与跳过规则测试
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package presence

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRunStore 是内存版 Run 键，记录写入次数。
type fakeRunStore struct {
	values   map[string]string
	setCount int
	getErr   error
	setErr   error
}

func newFakeRunStore() *fakeRunStore {
	return &fakeRunStore{values: map[string]string{}}
}

func (store *fakeRunStore) GetRunValue(name string) (string, bool, error) {
	if store.getErr != nil {
		return "", false, store.getErr
	}

	value, isFound := store.values[name]

	return value, isFound, nil
}

func (store *fakeRunStore) SetRunValue(name string, value string) error {
	if store.setErr != nil {
		return store.setErr
	}

	store.setCount++
	store.values[name] = value

	return nil
}

func (store *fakeRunStore) DeleteRunValue(name string) error {
	if store.setErr != nil {
		return store.setErr
	}

	delete(store.values, name)

	return nil
}

// recordingRegistrar 记录 Register 调用的可执行文件路径与 Unregister 调用次数。
type recordingRegistrar struct {
	paths           []string
	unregisterCount int
	err             error
}

func (registrar *recordingRegistrar) Register(executablePath string) error {
	registrar.paths = append(registrar.paths, executablePath)

	return registrar.err
}

func (registrar *recordingRegistrar) Unregister() error {
	registrar.unregisterCount++

	return registrar.err
}

const testExecutablePath = "/Applications/DeskLink.app/Contents/MacOS/desklink"

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestLaunchAgentRegistrarWritesPlistWithBackgroundArg(t *testing.T) {
	homeDir := t.TempDir()
	registrar := LaunchAgentRegistrar{HomeDir: homeDir}

	require.NoError(t, registrar.Register(testExecutablePath))

	plistPath := filepath.Join(homeDir, "Library", "LaunchAgents", "com.desklink.desktop.plist")
	content, err := os.ReadFile(plistPath)
	require.NoError(t, err)
	text := string(content)
	assert.Contains(t, text, "<string>com.desklink.desktop</string>")
	assert.Contains(t, text, "<string>"+testExecutablePath+"</string>")
	assert.Contains(t, text, "<string>--background</string>")
	assert.Contains(t, text, "<key>RunAtLoad</key>")
}

func TestLaunchAgentRegistrarIsIdempotent(t *testing.T) {
	homeDir := t.TempDir()
	registrar := LaunchAgentRegistrar{HomeDir: homeDir}
	require.NoError(t, registrar.Register(testExecutablePath))
	plistPath := GetLaunchAgentPath(homeDir)

	firstInfo, err := os.Stat(plistPath)
	require.NoError(t, err)
	backdated := firstInfo.ModTime().Add(-time.Hour)
	require.NoError(t, os.Chtimes(plistPath, backdated, backdated))
	backdatedInfo, err := os.Stat(plistPath)
	require.NoError(t, err)

	require.NoError(t, registrar.Register(testExecutablePath))

	secondInfo, err := os.Stat(plistPath)
	require.NoError(t, err)
	assert.Equal(t, backdatedInfo.ModTime(), secondInfo.ModTime())
}

func TestLaunchAgentRegistrarRewritesWhenExecutablePathChanged(t *testing.T) {
	homeDir := t.TempDir()
	registrar := LaunchAgentRegistrar{HomeDir: homeDir}
	require.NoError(t, registrar.Register(testExecutablePath))

	require.NoError(t, registrar.Register("/Users/alice/Applications/DeskLink.app/Contents/MacOS/desklink"))

	content, err := os.ReadFile(GetLaunchAgentPath(homeDir))
	require.NoError(t, err)
	assert.Contains(t, string(content), "/Users/alice/Applications/DeskLink.app")
	assert.NotContains(t, string(content), "<string>"+testExecutablePath+"</string>")
}

func TestLaunchAgentRegistrarEscapesXMLInPath(t *testing.T) {
	homeDir := t.TempDir()
	registrar := LaunchAgentRegistrar{HomeDir: homeDir}

	require.NoError(t, registrar.Register("/Apps/A&B <x>/desklink"))

	content, err := os.ReadFile(GetLaunchAgentPath(homeDir))
	require.NoError(t, err)
	assert.Contains(t, string(content), "/Apps/A&amp;B &lt;x&gt;/desklink")
}

func TestLaunchAgentRegistrarRejectsEmptyExecutablePath(t *testing.T) {
	registrar := LaunchAgentRegistrar{HomeDir: t.TempDir()}

	err := registrar.Register("")

	assert.ErrorIs(t, err, ErrExecutablePathEmpty)
}

func TestLaunchAgentRegistrarReturnsErrorWhenHomeNotWritable(t *testing.T) {
	homeFile := filepath.Join(t.TempDir(), "not-a-dir")
	require.NoError(t, os.WriteFile(homeFile, []byte("x"), 0o600))
	registrar := LaunchAgentRegistrar{HomeDir: homeFile}

	assert.Error(t, registrar.Register(testExecutablePath))
}

func TestRunKeyRegistrarWritesQuotedCommandWithBackgroundArg(t *testing.T) {
	store := newFakeRunStore()
	registrar := RunKeyRegistrar{Store: store}

	require.NoError(t, registrar.Register(`C:\Program Files\DeskLink\desklink.exe`))

	assert.Equal(t, `"C:\Program Files\DeskLink\desklink.exe" --background`, store.values["DeskLink"])
	assert.Equal(t, 1, store.setCount)
}

func TestRunKeyRegistrarIsIdempotent(t *testing.T) {
	store := newFakeRunStore()
	registrar := RunKeyRegistrar{Store: store}

	require.NoError(t, registrar.Register(`C:\DeskLink\desklink.exe`))
	require.NoError(t, registrar.Register(`C:\DeskLink\desklink.exe`))

	assert.Equal(t, 1, store.setCount)
}

func TestRunKeyRegistrarUpdatesWhenPathChanged(t *testing.T) {
	store := newFakeRunStore()
	registrar := RunKeyRegistrar{Store: store}
	require.NoError(t, registrar.Register(`C:\Old\desklink.exe`))

	require.NoError(t, registrar.Register(`D:\New\desklink.exe`))

	assert.Equal(t, `"D:\New\desklink.exe" --background`, store.values["DeskLink"])
	assert.Equal(t, 2, store.setCount)
}

func TestRunKeyRegistrarReturnsStoreErrors(t *testing.T) {
	readFailure := newFakeRunStore()
	readFailure.getErr = errors.New("注册表读取失败")
	writeFailure := newFakeRunStore()
	writeFailure.setErr = errors.New("注册表写入失败")

	assert.Error(t, RunKeyRegistrar{Store: readFailure}.Register(`C:\a.exe`))
	assert.Error(t, RunKeyRegistrar{Store: writeFailure}.Register(`C:\a.exe`))
	assert.ErrorIs(t, RunKeyRegistrar{Store: newFakeRunStore()}.Register(""), ErrExecutablePathEmpty)
}

func TestLaunchAgentRegistrarUnregisterRemovesPlist(t *testing.T) {
	registrar := LaunchAgentRegistrar{HomeDir: t.TempDir()}
	require.NoError(t, registrar.Register(testExecutablePath))

	require.NoError(t, registrar.Unregister())

	assert.NoFileExists(t, GetLaunchAgentPath(registrar.HomeDir))
	assert.NoError(t, registrar.Unregister(), "plist 不存在时视为已移除")
}

func TestRunKeyRegistrarUnregisterDeletesRunValue(t *testing.T) {
	store := newFakeRunStore()
	registrar := RunKeyRegistrar{Store: store}
	require.NoError(t, registrar.Register(`C:\DeskLink\desklink.exe`))

	require.NoError(t, registrar.Unregister())

	_, isFound := store.values[RunValueName]
	assert.False(t, isFound)
	assert.NoError(t, registrar.Unregister(), "值不存在时视为已移除")
}

func TestRunKeyRegistrarUnregisterReturnsStoreError(t *testing.T) {
	store := newFakeRunStore()
	store.setErr = errors.New("拒绝访问")

	assert.Error(t, RunKeyRegistrar{Store: store}.Unregister())
}

func TestSyncLoginItemSkipsDevBuild(t *testing.T) {
	registrar := &recordingRegistrar{}

	SyncLoginItem(registrar, true, testExecutablePath, "0.0.0-dev", newDiscardLogger())
	SyncLoginItem(registrar, false, testExecutablePath, "dev", newDiscardLogger())

	assert.Empty(t, registrar.paths)
	assert.Zero(t, registrar.unregisterCount)
}

func TestSyncLoginItemRegistersWhenEnabled(t *testing.T) {
	registrar := &recordingRegistrar{}

	SyncLoginItem(registrar, true, testExecutablePath, "1.0.0", newDiscardLogger())

	assert.Equal(t, []string{testExecutablePath}, registrar.paths)
	assert.Zero(t, registrar.unregisterCount)
}

func TestSyncLoginItemUnregistersWhenDisabled(t *testing.T) {
	registrar := &recordingRegistrar{}

	SyncLoginItem(registrar, false, testExecutablePath, "1.0.0", newDiscardLogger())

	assert.Empty(t, registrar.paths)
	assert.Equal(t, 1, registrar.unregisterCount)
}

func TestSyncLoginItemFailureOnlyLogsAndDoesNotPanic(t *testing.T) {
	registrar := &recordingRegistrar{err: errors.New("目录不可写")}

	assert.NotPanics(t, func() {
		SyncLoginItem(registrar, true, testExecutablePath, "1.0.0", newDiscardLogger())
		SyncLoginItem(registrar, false, testExecutablePath, "1.0.0", newDiscardLogger())
	})
	assert.Len(t, registrar.paths, 1)
	assert.Equal(t, 1, registrar.unregisterCount)
}

func TestSyncLoginItemWithoutRegistrarIsNoop(t *testing.T) {
	assert.NotPanics(t, func() {
		SyncLoginItem(nil, true, testExecutablePath, "1.0.0", newDiscardLogger())
	})
}

func TestParseBackgroundArg(t *testing.T) {
	assert.True(t, ParseBackgroundArg([]string{"--background"}))
	assert.True(t, ParseBackgroundArg([]string{"--other", "--background"}))
	assert.False(t, ParseBackgroundArg(nil))
	assert.False(t, ParseBackgroundArg([]string{"--foreground", "background"}))
}

func TestIsDevVersion(t *testing.T) {
	assert.True(t, IsDevVersion("dev"))
	assert.True(t, IsDevVersion("0.0.0-dev"))
	assert.False(t, IsDevVersion("1.0.0"))
	assert.False(t, IsDevVersion("1.0.0-rc1"))
}
