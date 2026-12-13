// 诊断包导出的单元测试，使用假本地客户端与假保存对话框
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package deskservice

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// diagnosticsLocal 在 fakeLocal 之上增加导出诊断包能力。
type diagnosticsLocal struct {
	*fakeLocal
	archive       []byte
	suggestedName string
	exportError   error
	exportCalls   int
}

func (fake *diagnosticsLocal) ExportDiagnostics(ctx context.Context, request *connect.Request[desklinkv1.ExportDiagnosticsRequest]) (*connect.Response[desklinkv1.ExportDiagnosticsResponse], error) {
	fake.exportCalls++

	if fake.exportError != nil {
		return nil, fake.exportError
	}

	return connect.NewResponse(&desklinkv1.ExportDiagnosticsResponse{
		Archive:           fake.archive,
		SuggestedFileName: fake.suggestedName,
	}), nil
}

// fakeSaveDialog 返回固定路径并记录收到的参数。
type fakeSaveDialog struct {
	path    string
	err     error
	calls   int
	options SaveFileOptions
}

func (fake *fakeSaveDialog) ChooseSaveFile(options SaveFileOptions) (string, error) {
	fake.calls++
	fake.options = options

	return fake.path, fake.err
}

// buildArchiveBytes 按条目名与内容生成 zip 字节。
func buildArchiveBytes(entries map[string]string) ([]byte, error) {
	buffer := &bytes.Buffer{}
	writer := zip.NewWriter(buffer)

	for name, content := range entries {
		entry, err := writer.Create(name)

		if err != nil {
			return nil, err
		}

		if _, err := io.WriteString(entry, content); err != nil {
			return nil, err
		}
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

// buildTestArchive 按条目名与内容生成 zip 字节，失败时终止测试。
func buildTestArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()

	archive, err := buildArchiveBytes(entries)
	require.NoError(t, err)

	return archive
}

// readTestArchive 读取 zip 文件的全部条目。
func readTestArchive(t *testing.T, path string) map[string]string {
	t.Helper()

	reader, err := zip.OpenReader(path)
	require.NoError(t, err)

	defer func() { _ = reader.Close() }()

	entries := map[string]string{}

	for _, file := range reader.File {
		opened, openErr := file.Open()
		require.NoError(t, openErr)
		content, readErr := io.ReadAll(opened)
		require.NoError(t, readErr)
		require.NoError(t, opened.Close())

		entries[file.Name] = string(content)
	}

	return entries
}

// diagnosticsFixture 汇集导出诊断包用到的假依赖。
type diagnosticsFixture struct {
	service         *DeskService
	local           *diagnosticsLocal
	dialog          *fakeSaveDialog
	logDir          string
	moonlightLogDir string
	outDir          string
}

// newDiagnosticsFixture 创建带假本地客户端、假保存对话框与临时日志目录的 DeskService。
func newDiagnosticsFixture(t *testing.T) *diagnosticsFixture {
	t.Helper()

	fix := &diagnosticsFixture{
		local: &diagnosticsLocal{
			fakeLocal:     &fakeLocal{},
			archive:       buildTestArchive(t, map[string]string{"manifest.json": "{}", "logs/service.log": "服务日志"}),
			suggestedName: "desklink-diagnostics-test.zip",
		},
		dialog:          &fakeSaveDialog{},
		logDir:          t.TempDir(),
		moonlightLogDir: t.TempDir(),
		outDir:          t.TempDir(),
	}
	fix.dialog.path = filepath.Join(fix.outDir, "export.zip")

	fix.service = NewDeskService(Options{
		ReadDiscovery: func() (localapi.Discovery, error) {
			return localapi.Discovery{Address: "127.0.0.1:1", Token: "token"}, nil
		},
		NewClients: func(discovery localapi.Discovery) Clients {
			return Clients{Local: fix.local, Connection: &fakeConnection{}}
		},
	})
	ConfigureDiagnostics(fix.service, DiagnosticsOptions{SaveDialog: fix.dialog, DesktopLogDir: fix.logDir, MoonlightLogDir: fix.moonlightLogDir})

	t.Cleanup(func() {
		_ = fix.service.ServiceShutdown()
	})

	return fix
}

// writeLog 在日志目录写入一个日志文件并设置修改时间。
func (fix *diagnosticsFixture) writeLog(t *testing.T, name string, content string, modifiedAt time.Time) {
	t.Helper()

	path := filepath.Join(fix.logDir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	require.NoError(t, os.Chtimes(path, modifiedAt, modifiedAt))
}

// writeMoonlightLog 在 Moonlight 配置目录写入一个文件并设置修改时间。
func (fix *diagnosticsFixture) writeMoonlightLog(t *testing.T, name string, content string, modifiedAt time.Time) {
	t.Helper()

	path := filepath.Join(fix.moonlightLogDir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	require.NoError(t, os.Chtimes(path, modifiedAt, modifiedAt))
}

func TestExportDiagnosticsIncludesRedactedMoonlightLogs(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	now := time.Now()
	fix.writeMoonlightLog(t, "Moonlight-1796923096.log", "Qt Critical: Incorrect PIN alice@example.com\n", now)
	fix.writeMoonlightLog(t, "Moonlight-desklink-1796923100.log", "Executing request serverinfo\n", now)
	fix.writeMoonlightLog(t, "Moonlight-1700000000.log", "太旧的日志\n", now.AddDate(0, 0, -10))
	fix.writeMoonlightLog(t, "Moonlight.ini", "key=私钥\n", now)

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)

	entries := readTestArchive(t, fix.dialog.path)
	moonlightLog, isFound := entries["desktop/moonlight/Moonlight-1796923096.log"]
	require.True(t, isFound, "追加 Moonlight 日志")
	assert.Contains(t, moonlightLog, "Incorrect PIN")
	assert.NotContains(t, moonlightLog, "alice@example.com")
	assert.Contains(t, entries, "desktop/moonlight/Moonlight-desklink-1796923100.log")
	assert.NotContains(t, entries, "desktop/moonlight/Moonlight-1700000000.log", "只导出最近 7 天")
	assert.NotContains(t, entries, "desktop/moonlight/Moonlight.ini", "配置文件含客户端私钥，不导出")
}

func TestExportDiagnosticsMasksMoonlightPairingParameters(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	salt := "3fb3e35f0a1b2c3d4e5f60718293a4b5"
	clientChallenge := "49ca825b00112233445566778899aabb"
	serverChallengeResponse := "7d06ab65ccddeeff0011223344556677"
	requestPrefix := `Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=a2bf2351c0ffee00&uuid=4d3661a2&devicename=roth&updateState=1`
	logContent := requestPrefix + `&phrase=getservercert&salt=` + salt + `&clientcert=2d2d2d2d"` + "\n" +
		requestPrefix + `&clientchallenge=` + clientChallenge + `"` + "\n" +
		requestPrefix + `&serverchallengeresp=` + serverChallengeResponse + `"` + "\n"
	fix.writeMoonlightLog(t, "Moonlight-1796975029.log", logContent, time.Now())

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)

	moonlightLog := readTestArchive(t, fix.dialog.path)["desktop/moonlight/Moonlight-1796975029.log"]
	assert.NotContains(t, moonlightLog, salt)
	assert.NotContains(t, moonlightLog, clientChallenge)
	assert.NotContains(t, moonlightLog, serverChallengeResponse)
	assert.Contains(t, moonlightLog, "&salt=***&clientcert=***")
	assert.Contains(t, moonlightLog, "uniqueid=a2bf2351c0ffee00&uuid=4d3661a2&devicename=roth", "保留定位字段")
}

func TestExportDiagnosticsCancelledWritesNothing(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	fix.dialog.path = ""

	response, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)
	assert.Equal(t, DiagnosticsExportResponse{IsCancelled: true}, response)

	entries, readErr := os.ReadDir(fix.outDir)
	require.NoError(t, readErr)
	assert.Empty(t, entries, "取消时不写任何文件，也不留临时文件")
}

func TestExportDiagnosticsMergesServiceArchiveAndRedactedDesktopLogs(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	now := time.Now()
	fix.writeLog(t, "desklink-today.log", "登录账号 alice@example.com 连接码 code=123456 完成\n第二行\n", now)
	fix.writeLog(t, "desklink-old.log", "太旧的日志 bob@example.com\n", now.AddDate(0, 0, -10))
	fix.writeLog(t, "notes.txt", "不是日志文件\n", now)

	response, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)
	assert.Equal(t, DiagnosticsExportResponse{FilePath: fix.dialog.path}, response)

	entries := readTestArchive(t, fix.dialog.path)
	assert.Equal(t, "{}", entries["manifest.json"], "保留本机服务诊断包条目")
	assert.Equal(t, "服务日志", entries["logs/service.log"])

	desktopLog, isFound := entries["desktop/desklink-today.log"]
	require.True(t, isFound, "追加 desktop/ 日志")
	assert.NotContains(t, desktopLog, "alice@example.com")
	assert.NotContains(t, desktopLog, "123456")
	assert.Contains(t, desktopLog, "a***@example.com")
	assert.Contains(t, desktopLog, "第二行")

	assert.NotContains(t, entries, "desktop/desklink-old.log", "只导出最近 7 天")
	assert.NotContains(t, entries, "desktop/notes.txt")
	assert.Len(t, entries, 3)

	leftovers, readErr := os.ReadDir(fix.outDir)
	require.NoError(t, readErr)
	assert.Len(t, leftovers, 1, "重命名后不残留临时文件")
}

func TestExportDiagnosticsDialogOptions(t *testing.T) {
	homeDir := t.TempDir()
	desktopDir := filepath.Join(homeDir, "Desktop")
	require.NoError(t, os.Mkdir(desktopDir, 0o700))
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)

	fix := newDiagnosticsFixture(t)
	fix.local.suggestedName = "desklink-diagnostics-20261208.zip"

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 1, fix.dialog.calls)
	assert.Equal(t, desktopDir, fix.dialog.options.DefaultDirectory)
	assert.Equal(t, "desklink-diagnostics-20261208.zip", fix.dialog.options.DefaultFileName)
}

func TestExportDiagnosticsOverwritesExistingFile(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	require.NoError(t, os.WriteFile(fix.dialog.path, []byte("旧内容"), 0o600))

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)
	assert.Contains(t, readTestArchive(t, fix.dialog.path), "manifest.json")
}

func TestExportDiagnosticsServiceUnavailable(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	fix.service = NewDeskService(Options{
		ReadDiscovery: func() (localapi.Discovery, error) {
			return localapi.Discovery{}, errors.New("发现文件不存在")
		},
	})
	ConfigureDiagnostics(fix.service, DiagnosticsOptions{SaveDialog: fix.dialog, DesktopLogDir: fix.logDir})

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.Error(t, err)
	assert.Equal(t, "本机服务未运行，无法导出诊断包", err.Error())
	assert.Zero(t, fix.dialog.calls, "服务不可用时不打开保存对话框")
}

func TestExportDiagnosticsServiceError(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	fix.local.exportError = connect.NewError(connect.CodeInternal, errors.New("生成失败"))

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.Error(t, err)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "导出本机服务诊断包失败")
	assert.Zero(t, fix.dialog.calls)
}

func TestExportDiagnosticsFailuresLeaveNoFile(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	fix.local.archive = []byte("这不是 zip")

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "解析本机服务诊断包失败")

	entries, readErr := os.ReadDir(fix.outDir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)

	fix.local.archive = buildTestArchive(t, map[string]string{"a": "b"})
	fix.dialog.path = filepath.Join(fix.outDir, "missing-dir", "export.zip")

	_, err = fix.service.ExportDiagnostics(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "创建诊断包临时文件失败")
}

func TestExportDiagnosticsDialogErrors(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	fix.dialog.err = errors.New("对话框崩溃")

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.ErrorIs(t, err, fix.dialog.err)

	noDialog := NewDeskService(Options{})
	_, err = noDialog.ExportDiagnostics(context.Background())
	require.ErrorIs(t, err, errSaveDialogUnavailable)
}

func TestExportDiagnosticsRecordsUnreadableDesktopLog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不支持用权限位禁止读取")
	}

	fix := newDiagnosticsFixture(t)
	fix.writeLog(t, "desklink-ok.log", "正常日志\n", time.Now())
	fix.writeLog(t, "desklink-locked.log", "不可读\n", time.Now())
	lockedPath := filepath.Join(fix.logDir, "desklink-locked.log")
	require.NoError(t, os.Chmod(lockedPath, 0o000))
	t.Cleanup(func() { _ = os.Chmod(lockedPath, 0o600) })

	if file, openErr := os.Open(lockedPath); openErr == nil {
		_ = file.Close()
		t.Skip("当前用户仍可读取无权限文件")
	}

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err, "单个日志读取失败不让导出失败")

	entries := readTestArchive(t, fix.dialog.path)
	assert.Contains(t, entries, "desktop/desklink-ok.log")
	assert.NotContains(t, entries, "desktop/desklink-locked.log")
	assert.Contains(t, entries[desktopErrorsEntryName], "desklink-locked.log")
}

func TestExportDiagnosticsWithoutDesktopLogDirStillExports(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	require.NoError(t, os.RemoveAll(fix.logDir))

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)

	entries := readTestArchive(t, fix.dialog.path)
	assert.Len(t, entries, 2, "日志目录不存在时只含本机服务条目")
}

func TestReadFileTailDropsPartialFirstLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.log")
	require.NoError(t, os.WriteFile(path, []byte("第一行很长很长\n第二行\n第三行\n"), 0o600))

	whole, err := readFileTail(path, 1024)
	require.NoError(t, err)
	assert.Equal(t, "第一行很长很长\n第二行\n第三行\n", string(whole))

	tail, err := readFileTail(path, int64(len("行\n第三行\n"))+2)
	require.NoError(t, err)
	assert.Equal(t, "第三行\n", string(tail), "截断点不在文件开头时丢弃不完整的第一行")

	noNewline := filepath.Join(t.TempDir(), "b.log")
	require.NoError(t, os.WriteFile(noNewline, []byte("没有换行符的一长段内容"), 0o600))

	empty, err := readFileTail(noNewline, 6)
	require.NoError(t, err)
	assert.Empty(t, empty)

	_, err = readFileTail(filepath.Join(t.TempDir(), "missing.log"), 10)
	require.Error(t, err)
}

func TestGetSuggestedFileName(t *testing.T) {
	assert.Equal(t, "desklink.zip", getSuggestedFileName("desklink.zip"))
	assert.Equal(t, "desklink.zip", getSuggestedFileName("../../etc/desklink.zip"))
	assert.Equal(t, fallbackDiagnosticsFileName, getSuggestedFileName(""))
	assert.Equal(t, fallbackDiagnosticsFileName, getSuggestedFileName("   "))
}

func TestExportDiagnosticsIncludesRotatedDesktopLogBackups(t *testing.T) {
	fix := newDiagnosticsFixture(t)
	now := time.Now()
	fix.writeLog(t, "desklink.log", "当前日志 alice@example.com\n", now)
	fix.writeLog(t, "desklink.log.2", "备份日志 alice@example.com\n", now)
	fix.writeLog(t, "desklink.log.bak", "不是轮转备份\n", now)

	_, err := fix.service.ExportDiagnostics(context.Background())

	require.NoError(t, err)

	entries := readTestArchive(t, fix.dialog.path)
	assert.Contains(t, entries, "desktop/desklink.log")
	assert.Contains(t, entries, "desktop/desklink.log.2")
	assert.NotContains(t, entries, "desktop/desklink.log.bak")
	assert.NotContains(t, entries["desktop/desklink.log.2"], "alice@example.com", "轮转备份同样需要脱敏")
}
