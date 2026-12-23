// 导出诊断压缩包：取本机服务的诊断包，追加脱敏后的桌面端与 Moonlight 日志，写入用户选择的路径
// 创建日期：2026-12-08
// 修改日期：2026-12-11

package deskservice

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	"github.com/CharlesHYF/desk-link/packages/core/logging"
	"github.com/CharlesHYF/desk-link/packages/core/redact"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// maxDesktopLogBytes 是每个桌面端日志文件导出的末尾字节数上限。
const maxDesktopLogBytes = 10 * 1024 * 1024

// desktopEntryPrefix 是桌面端日志在诊断包内的目录前缀。
const desktopEntryPrefix = "desktop/"

// moonlightEntryPrefix 是 Moonlight 日志在诊断包内的目录前缀。
const moonlightEntryPrefix = desktopEntryPrefix + "moonlight/"

// moonlightLogPattern 匹配 Moonlight 自身日志与 DeskLink 记录的 Moonlight 输出日志，同目录的配置文件含客户端私钥，不导出。
var moonlightLogPattern = regexp.MustCompile(`^Moonlight-[A-Za-z0-9-]+\.log$`)

// desktopErrorsEntryName 是桌面端部分日志读取失败时写入的说明条目。
const desktopErrorsEntryName = desktopEntryPrefix + "errors.txt"

// fallbackDiagnosticsFileName 是本机服务没有返回建议文件名时的默认文件名。
const fallbackDiagnosticsFileName = "desklink-diagnostics.zip"

// saveDialogTitle 是保存诊断包对话框的标题。
const saveDialogTitle = "导出诊断包"

// ErrDiagnosticsServiceUnavailable 表示本机服务连不上，消息直接显示给用户。
var ErrDiagnosticsServiceUnavailable = errors.New("本机服务未运行，无法导出诊断包")

// errDiagnosticsUnsupported 表示本地客户端没有导出诊断包的能力。
var errDiagnosticsUnsupported = errors.New("本地客户端不支持导出诊断包")

// errSaveDialogUnavailable 表示没有注入系统保存对话框。
var errSaveDialogUnavailable = errors.New("保存对话框不可用")

// SaveFileOptions 是保存对话框的入参，目录或文件名为空时由系统决定。
type SaveFileOptions struct {
	Title            string
	DefaultDirectory string
	DefaultFileName  string
}

// SaveFileDialog 打开系统保存对话框，用户取消时返回空串，真实实现由 Wails 对话框提供。
type SaveFileDialog interface {
	ChooseSaveFile(options SaveFileOptions) (string, error)
}

// DiagnosticsOptions 是导出诊断包的可注入依赖，DesktopLogDir 为空时取 logging.DesktopLogDir 解析的桌面端日志目录。
type DiagnosticsOptions struct {
	SaveDialog    SaveFileDialog
	DesktopLogDir string
	// MoonlightLogDir 是 DeskLink 独立的 Moonlight 配置目录，为空时取 moonlight.GetConfigDir 的结果。
	MoonlightLogDir string
}

// ConfigureDiagnostics 设置服务导出诊断包用的保存对话框、桌面端日志目录与 Moonlight 日志目录，未设置保存对话框时导出返回错误。
func ConfigureDiagnostics(service *DeskService, options DiagnosticsOptions) {
	extension := getServiceExtension(service)
	extension.mutex.Lock()
	defer extension.mutex.Unlock()

	extension.saveDialog = options.SaveDialog
	extension.desktopLogDir = options.DesktopLogDir
	extension.moonlightLogDir = options.MoonlightLogDir
}

// getDiagnosticsOptions 获取当前登记的保存对话框、桌面端日志目录与 Moonlight 日志目录。
func (service *DeskService) getDiagnosticsOptions() DiagnosticsOptions {
	extension := getServiceExtension(service)
	extension.mutex.Lock()
	defer extension.mutex.Unlock()

	return DiagnosticsOptions{
		SaveDialog:      extension.saveDialog,
		DesktopLogDir:   extension.desktopLogDir,
		MoonlightLogDir: extension.moonlightLogDir,
	}
}

// ExportDiagnostics 导出诊断包：取本机服务的诊断包，追加最近 7 天脱敏的桌面端与 Moonlight 日志，写入用户在保存对话框中选择的路径。
// 用户取消时返回 IsCancelled 为 true 且不写文件，本机服务连不上时返回 ErrDiagnosticsServiceUnavailable，不提供任何上传。
func (service *DeskService) ExportDiagnostics(ctx context.Context) (DiagnosticsExportResponse, error) {
	options := service.getDiagnosticsOptions()

	if options.SaveDialog == nil {
		return DiagnosticsExportResponse{}, errSaveDialogUnavailable
	}

	message, err := callWithRetry(service.provider, func(clients Clients) (*desklinkv1.ExportDiagnosticsResponse, error) {
		exporter, isSupported := clients.Local.(DiagnosticsExporter)

		if !isSupported {
			return nil, errDiagnosticsUnsupported
		}

		response, callErr := exporter.ExportDiagnostics(ctx, connect.NewRequest(&desklinkv1.ExportDiagnosticsRequest{}))

		if callErr != nil {
			return nil, callErr
		}

		return response.Msg, nil
	})

	if errors.Is(err, ErrServiceUnavailable) {
		return DiagnosticsExportResponse{}, ErrDiagnosticsServiceUnavailable
	}

	if err != nil {
		return DiagnosticsExportResponse{}, fmt.Errorf("导出本机服务诊断包失败: %w", err)
	}

	targetPath, err := options.SaveDialog.ChooseSaveFile(SaveFileOptions{
		Title:            saveDialogTitle,
		DefaultDirectory: getDesktopDirectory(),
		DefaultFileName:  getSuggestedFileName(message.GetSuggestedFileName()),
	})

	if err != nil {
		return DiagnosticsExportResponse{}, fmt.Errorf("打开保存对话框失败: %w", err)
	}

	if targetPath == "" {
		return DiagnosticsExportResponse{IsCancelled: true}, nil
	}

	if err := service.writeDiagnosticsArchive(targetPath, message.GetArchive()); err != nil {
		return DiagnosticsExportResponse{}, err
	}

	return DiagnosticsExportResponse{FilePath: targetPath}, nil
}

// getDesktopDirectory 返回用户桌面目录，目录不存在或无法获取时返回空串，由系统决定默认目录。
func getDesktopDirectory() string {
	homeDir, err := os.UserHomeDir()

	if err != nil {
		return ""
	}

	desktopDir := filepath.Join(homeDir, "Desktop")
	info, err := os.Stat(desktopDir)

	if err != nil || !info.IsDir() {
		return ""
	}

	return desktopDir
}

// getSuggestedFileName 只保留建议文件名的文件部分，为空时使用默认文件名。
func getSuggestedFileName(suggested string) string {
	name := filepath.Base(strings.TrimSpace(suggested))

	if name == "" || name == "." || name == string(filepath.Separator) {
		return fallbackDiagnosticsFileName
	}

	return name
}

// writeDiagnosticsArchive 把本机服务的诊断包与桌面端日志合并写入同目录临时文件，再重命名为目标路径，失败时不留下残缺文件。
func (service *DeskService) writeDiagnosticsArchive(targetPath string, serviceArchive []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(serviceArchive), int64(len(serviceArchive)))

	if err != nil {
		return fmt.Errorf("解析本机服务诊断包失败: %w", err)
	}

	tempFile, err := os.CreateTemp(filepath.Dir(targetPath), ".desklink-diagnostics-*.tmp")

	if err != nil {
		return fmt.Errorf("创建诊断包临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()

	if err := service.fillDiagnosticsArchive(tempFile, reader); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)

		return err
	}

	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("关闭诊断包临时文件失败: %w", err)
	}

	if err := os.Rename(tempPath, targetPath); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("写入诊断包失败: %w", err)
	}

	return nil
}

// fillDiagnosticsArchive 先复制本机服务诊断包的全部条目，再追加 desktop/ 目录下的脱敏日志。
func (service *DeskService) fillDiagnosticsArchive(output io.Writer, reader *zip.Reader) error {
	writer := zip.NewWriter(output)

	for _, entry := range reader.File {
		if err := writer.Copy(entry); err != nil {
			return fmt.Errorf("复制诊断包条目 %s 失败: %w", entry.Name, err)
		}
	}

	problems, err := service.addDesktopLogs(writer)

	if err != nil {
		return err
	}

	moonlightProblems, err := service.addMoonlightLogs(writer)

	if err != nil {
		return err
	}

	problems = append(problems, moonlightProblems...)

	if len(problems) > 0 {
		if err := addTextEntry(writer, desktopErrorsEntryName, strings.Join(problems, "\n")+"\n"); err != nil {
			return err
		}
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("关闭诊断包失败: %w", err)
	}

	return nil
}

// addDesktopLogs 把最近 7 天的桌面端日志与轮转备份脱敏后写入 desktop/ 目录，单个日志读取失败记入返回的问题列表，写入压缩包失败才返回错误。
func (service *DeskService) addDesktopLogs(writer *zip.Writer) ([]string, error) {
	problems := []string{}
	logDir := service.getDiagnosticsOptions().DesktopLogDir

	if logDir == "" {
		homeDir, homeErr := os.UserHomeDir()
		resolved, err := logging.DesktopLogDir(runtime.GOOS, homeDir, os.Getenv("LOCALAPPDATA"))

		if err != nil {
			return append(problems, "解析桌面端日志目录失败: "+errors.Join(homeErr, err).Error()), nil
		}

		logDir = resolved
	}

	paths, err := logging.ListRecentLogFiles(logDir, time.Now().AddDate(0, 0, -logging.RecentLogRetentionDays))

	if err != nil {
		return append(problems, "读取桌面端日志目录失败: "+err.Error()), nil
	}

	for _, path := range paths {
		entryName := desktopEntryPrefix + filepath.Base(path)
		content, readErr := readFileTail(path, maxDesktopLogBytes)

		if readErr != nil {
			problems = append(problems, entryName+": "+readErr.Error())

			continue
		}

		if addErr := addTextEntry(writer, entryName, redact.RedactText(string(content))); addErr != nil {
			return problems, addErr
		}
	}

	return problems, nil
}

// addMoonlightLogs 把 Moonlight 配置目录里最近 7 天的日志脱敏后写入 desktop/moonlight/，单个日志读取失败记入返回的问题列表，写入压缩包失败才返回错误。
func (service *DeskService) addMoonlightLogs(writer *zip.Writer) ([]string, error) {
	problems := []string{}
	logDir := service.getDiagnosticsOptions().MoonlightLogDir

	if logDir == "" {
		resolved, err := moonlight.GetConfigDir()

		if err != nil {
			return append(problems, "解析 Moonlight 日志目录失败: "+err.Error()), nil
		}

		logDir = resolved
	}

	entries, err := os.ReadDir(logDir)

	if errors.Is(err, os.ErrNotExist) {
		return problems, nil
	}

	if err != nil {
		return append(problems, "读取 Moonlight 日志目录失败: "+err.Error()), nil
	}

	since := time.Now().AddDate(0, 0, -logging.RecentLogRetentionDays)

	for _, entry := range entries {
		if entry.IsDir() || !moonlightLogPattern.MatchString(entry.Name()) {
			continue
		}

		info, infoErr := entry.Info()

		if infoErr != nil || !info.ModTime().After(since) {
			continue
		}

		entryName := moonlightEntryPrefix + entry.Name()
		content, readErr := readFileTail(filepath.Join(logDir, entry.Name()), maxDesktopLogBytes)

		if readErr != nil {
			problems = append(problems, entryName+": "+readErr.Error())

			continue
		}

		if addErr := addTextEntry(writer, entryName, redact.RedactText(string(content))); addErr != nil {
			return problems, addErr
		}
	}

	return problems, nil
}

// addTextEntry 以 Deflate 压缩写入一个文本条目。
func addTextEntry(writer *zip.Writer, name string, content string) error {
	entry, err := writer.CreateHeader(&zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: time.Now(),
	})

	if err != nil {
		return fmt.Errorf("创建诊断包条目 %s 失败: %w", name, err)
	}

	if _, err := io.WriteString(entry, content); err != nil {
		return fmt.Errorf("写入诊断包条目 %s 失败: %w", name, err)
	}

	return nil
}

// readFileTail 读取文件末尾最多 maxBytes 字节，文件更短时读取全部。
// 从偏移大于 0 处截取时丢弃第一个换行符之前的不完整行，避免截断点落在凭据字段名或 IP 中间而绕过脱敏。
func readFileTail(path string, maxBytes int64) ([]byte, error) {
	file, err := os.Open(path)

	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}

	defer func() { _ = file.Close() }()

	info, err := file.Stat()

	if err != nil {
		return nil, fmt.Errorf("读取文件信息失败: %w", err)
	}

	offset := int64(0)

	if info.Size() > maxBytes {
		offset = info.Size() - maxBytes
	}

	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("定位文件末尾失败: %w", err)
	}

	content, err := io.ReadAll(io.LimitReader(file, maxBytes))

	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}

	if offset == 0 {
		return content, nil
	}

	newlineIndex := bytes.IndexByte(content, '\n')

	if newlineIndex < 0 {
		return []byte{}, nil
	}

	return content[newlineIndex+1:], nil
}
