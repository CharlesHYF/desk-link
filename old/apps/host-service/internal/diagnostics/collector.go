// 收集端口、tailnet、连接记录、连接路径与日志并生成脱敏的诊断压缩包
// 创建日期：2026-12-08
// 修改日期：2026-12-12

// Package diagnostics 生成用户导出的诊断信息 zip，所有内容写入前经 redact.RedactText 脱敏。
package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localservice"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/logging"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/redact"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

// MaxLogBytes 是每个日志文件写入压缩包的最大字节数，超出时只保留末尾部分。
const MaxLogBytes = 10 * 1024 * 1024

// MaxRecordCount 是写入压缩包的连接记录最大条数。
const MaxRecordCount = 50

// suggestedFileNameLayout 是建议文件名中的时间格式。
const suggestedFileNameLayout = "20060102-150405"

// 压缩包内的条目名。
const (
	manifestEntryName = "manifest.json"
	portsEntryName    = "ports.json"
	tailnetEntryName  = "tailnet.json"
	recordsEntryName  = "connection-records.json"
	pathsEntryName    = "connection-paths.json"
	logsEntryPrefix   = "logs/"
)

// 日志条目所在的子目录名。
const (
	serviceLogSubdirectory  = "desk-link/"
	sunshineLogSubdirectory = "sunshine/"
)

// NodeStatusSource 提供 tailnet 登录状态，由 tailnet.Node 实现。
type NodeStatusSource interface {
	GetStatus(ctx context.Context) (tailnet.NodeStatus, error)
}

// LinkSource 提供对端链路快照，为 nil 时压缩包不含对端列表。
type LinkSource interface {
	GetLinks() []tailnet.PeerLink
}

// PortsInfo 是被控端当前使用的端口信息。
type PortsInfo struct {
	// BasePort 是实际使用的基准端口，没有运行 Sunshine 时为 0。
	BasePort int `json:"base_port"`
	// ActualSet 是实际端口组，没有运行 Sunshine 时为零值。
	ActualSet ports.PortSet `json:"actual_set"`
	// IsReusedPrevious 表示基准端口是否沿用上次记录。
	IsReusedPrevious bool `json:"is_reused_previous"`
}

// PortsSource 提供当前端口信息，为 nil 时 ports.json 写入零值。
type PortsSource interface {
	GetPortsInfo() (PortsInfo, error)
}

// RecordSource 提供连接记录，由 records.Store 实现。
type RecordSource interface {
	List(filter records.Filter, limit int) []records.Record
}

// PathSource 提供控制端最近的连接路径，由 connection.Service 实现。
type PathSource interface {
	ListConnectionPaths() []connection.ConnectionPath
}

// Options 是 Collector 的数据来源，除 Now 与 SystemInfo 外都允许为空，缺失的部分在压缩包中留空。
type Options struct {
	// LogDir 是 desk-link 服务日志目录，包含 desk-link.log 及轮转备份，macOS 下还含 launchd 输出的 core.log 与 sunshine.log。
	LogDir string
	// SunshineConfigDir 是 Windows 或开发模式的 Sunshine 配置目录。
	SunshineConfigDir string
	// OpenSunshineRuntimeLog 打开 macOS 用户会话的固定 Sunshine 日志，设置后跳过旧日志目录。
	OpenSunshineRuntimeLog func() (*os.File, error)
	Node                   NodeStatusSource
	Links                  LinkSource
	Ports                  PortsSource
	Records                RecordSource
	// Paths 提供连接路径，为 nil 时 connection-paths.json 写入空列表。
	Paths PathSource
	// SunshineVersion 返回 Sunshine 版本，为 nil 或返回空串时 manifest 中留空。
	SunshineVersion func(ctx context.Context) (string, error)
	// Now 返回当前时间，为 nil 时使用 time.Now。
	Now func() time.Time
	// SystemInfo 返回系统名称与版本，为 nil 时读取本机系统信息。
	SystemInfo func(ctx context.Context) (SystemInfo, error)
}

// SystemInfo 是系统名称与版本。
type SystemInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// manifestFile 是 manifest.json 的内容。
type manifestFile struct {
	ExportedAt      string   `json:"exported_at"`
	DeskLinkVersion string   `json:"desklink_version"`
	SunshineVersion string   `json:"sunshine_version"`
	SystemName      string   `json:"system_name"`
	SystemVersion   string   `json:"system_version"`
	Errors          []string `json:"errors"`
}

// portsFile 是 ports.json 的内容。
type portsFile struct {
	PortsInfo
}

// tailnetPeerEntry 是 tailnet.json 中的一个对端。
type tailnetPeerEntry struct {
	Name     string `json:"name"`
	LinkKind string `json:"link_kind"`
}

// tailnetFile 是 tailnet.json 的内容。
type tailnetFile struct {
	LoginState  string             `json:"login_state"`
	Account     string             `json:"account"`
	TailnetName string             `json:"tailnet_name"`
	TailnetIPs  []string           `json:"tailnet_ips"`
	Peers       []tailnetPeerEntry `json:"peers"`
}

// Collector 生成诊断压缩包，实现 localservice.DiagnosticsExporter。
type Collector struct {
	options       Options
	logRedactions *logRedactionCache
}

var _ localservice.DiagnosticsExporter = (*Collector)(nil)

// NewCollector 创建 Collector。
func NewCollector(options Options) *Collector {
	if options.Now == nil {
		options.Now = time.Now
	}

	if options.SystemInfo == nil {
		options.SystemInfo = getSystemInfo
	}

	return &Collector{
		options:       options,
		logRedactions: newLogRedactionCache(),
	}
}

// Export 生成诊断压缩包并返回字节与建议文件名，某一部分读取失败时记入 manifest 的 errors 并继续。
func (collector *Collector) Export(ctx context.Context) ([]byte, string, error) {
	exportedAt := collector.options.Now()
	builder := newArchiveBuilder(exportedAt)
	collectErrors := []string{}

	steps := []struct {
		name string
		run  func() error
	}{
		{name: portsEntryName, run: func() error { return collector.addPorts(builder) }},
		{name: tailnetEntryName, run: func() error { return collector.addTailnet(ctx, builder) }},
		{name: recordsEntryName, run: func() error { return collector.addRecords(builder) }},
		{name: pathsEntryName, run: func() error { return collector.addPaths(builder) }},
	}

	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return nil, "", fmt.Errorf("导出诊断信息已取消: %w", err)
		}

		if err := step.run(); err != nil {
			collectErrors = append(collectErrors, step.name+": "+err.Error())
		}
	}

	collectErrors = append(collectErrors, collector.addLogs(ctx, builder, exportedAt)...)

	if err := ctx.Err(); err != nil {
		return nil, "", fmt.Errorf("导出诊断信息已取消: %w", err)
	}

	manifest := collector.buildManifest(ctx, exportedAt, collectErrors)

	if err := builder.AddJSON(manifestEntryName, manifest); err != nil {
		return nil, "", err
	}

	archive, err := builder.Finish()
	if err != nil {
		return nil, "", err
	}

	return archive, "desklink-diagnostics-" + exportedAt.Format(suggestedFileNameLayout) + ".zip", nil
}

// buildManifest 组装 manifest，读取系统信息与 Sunshine 版本失败时把原因追加到 errors。
func (collector *Collector) buildManifest(ctx context.Context, exportedAt time.Time, collectErrors []string) manifestFile {
	manifest := manifestFile{
		ExportedAt:      exportedAt.Format(time.RFC3339),
		DeskLinkVersion: version.Get(),
		Errors:          collectErrors,
	}

	systemInfo, err := collector.options.SystemInfo(ctx)
	if err != nil {
		manifest.Errors = append(manifest.Errors, "system: "+err.Error())
	}

	manifest.SystemName = systemInfo.Name
	manifest.SystemVersion = systemInfo.Version

	if collector.options.SunshineVersion != nil {
		sunshineVersion, versionErr := collector.options.SunshineVersion(ctx)

		if versionErr != nil {
			manifest.Errors = append(manifest.Errors, "sunshine_version: "+versionErr.Error())
		}

		manifest.SunshineVersion = sunshineVersion
	}

	return manifest
}

// addPorts 写入 ports.json，没有端口来源时写入零值。
func (collector *Collector) addPorts(builder *archiveBuilder) error {
	file := portsFile{}

	if collector.options.Ports != nil {
		info, err := collector.options.Ports.GetPortsInfo()
		if err != nil {
			_ = builder.AddJSON(portsEntryName, file)

			return fmt.Errorf("读取端口信息失败: %w", err)
		}

		file.PortsInfo = info
	}

	return builder.AddJSON(portsEntryName, file)
}

// addTailnet 写入 tailnet.json，账号与 IP 先掩码，读取状态失败时写入空内容。
func (collector *Collector) addTailnet(ctx context.Context, builder *archiveBuilder) error {
	file := tailnetFile{
		TailnetIPs: []string{},
		Peers:      []tailnetPeerEntry{},
	}

	var statusErr error

	if collector.options.Node != nil {
		status, err := collector.options.Node.GetStatus(ctx)

		if err != nil {
			statusErr = fmt.Errorf("读取 tailnet 状态失败: %w", err)
		} else {
			file.LoginState = string(status.State)
			file.Account = redact.MaskEmail(status.AccountLoginName)
			file.TailnetName = redact.RedactText(status.TailnetName)

			for _, address := range status.TailscaleIPs {
				file.TailnetIPs = append(file.TailnetIPs, redact.MaskIP(address.String()))
			}
		}
	}

	if collector.options.Links != nil {
		for _, link := range collector.options.Links.GetLinks() {
			file.Peers = append(file.Peers, tailnetPeerEntry{
				Name:     link.Name,
				LinkKind: string(link.Kind),
			})
		}
	}

	if err := builder.AddJSON(tailnetEntryName, file); err != nil {
		return err
	}

	return statusErr
}

// addRecords 写入 connection-records.json，最多 MaxRecordCount 条。
func (collector *Collector) addRecords(builder *archiveBuilder) error {
	recordList := []records.Record{}

	if collector.options.Records != nil {
		recordList = collector.options.Records.List(records.Filter{}, MaxRecordCount)

		if len(recordList) > MaxRecordCount {
			recordList = recordList[:MaxRecordCount]
		}
	}

	return builder.AddJSON(recordsEntryName, recordList)
}

// addPaths 写入 connection-paths.json，最多 connection.MaxPathCount 条，最新的在前，IP 由全文脱敏掩码末段。
func (collector *Collector) addPaths(builder *archiveBuilder) error {
	paths := []connection.ConnectionPath{}

	if collector.options.Paths != nil {
		paths = collector.options.Paths.ListConnectionPaths()
	}

	return builder.AddJSON(pathsEntryName, paths)
}

// addLogs 写入服务日志目录与 Sunshine 配置目录最近 7 天的 .log 与 .log.<数字> 文件末尾，返回读取失败的原因列表。
func (collector *Collector) addLogs(ctx context.Context, builder *archiveBuilder, exportedAt time.Time) []string {
	collectErrors := []string{}
	since := exportedAt.AddDate(0, 0, -logging.RecentLogRetentionDays)

	sunshineLogDir := collector.options.SunshineConfigDir
	if collector.options.OpenSunshineRuntimeLog != nil {
		sunshineLogDir = ""
		entryName := logsEntryPrefix + sunshineLogSubdirectory + "sunshine.log"
		if err := collector.addSunshineRuntimeLog(ctx, builder, entryName, since); err != nil {
			collectErrors = append(collectErrors, entryName+": "+err.Error())
		}
	}

	sources := []struct {
		directory string
		prefix    string
	}{
		{directory: collector.options.LogDir, prefix: logsEntryPrefix + serviceLogSubdirectory},
		{directory: sunshineLogDir, prefix: logsEntryPrefix + sunshineLogSubdirectory},
	}

	for _, source := range sources {
		if source.directory == "" {
			continue
		}

		paths, err := logging.ListRecentLogFiles(source.directory, since)
		if err != nil {
			collectErrors = append(collectErrors, source.prefix+": "+err.Error())

			continue
		}

		for _, path := range paths {
			if ctx.Err() != nil {
				return collectErrors
			}

			entryName := source.prefix + filepath.Base(path)
			content, readErr := readFileTail(path, MaxLogBytes)

			if readErr != nil {
				collectErrors = append(collectErrors, entryName+": "+readErr.Error())

				continue
			}

			if addErr := collector.addLog(ctx, builder, entryName, content); addErr != nil {
				collectErrors = append(collectErrors, entryName+": "+addErr.Error())
			}
		}
	}

	return collectErrors
}

func (collector *Collector) addLog(ctx context.Context, builder *archiveBuilder, entryName string, content []byte) error {
	output, err := collector.logRedactions.getRedactedLog(ctx, content)
	if err != nil {
		return err
	}

	return builder.addRedactedText(entryName, output)
}

func (collector *Collector) addSunshineRuntimeLog(ctx context.Context, builder *archiveBuilder, entryName string, since time.Time) error {
	file, err := collector.options.OpenSunshineRuntimeLog()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	defer func() {
		_ = file.Close()
	}()

	info, err := file.Stat()
	if err != nil {
		return err
	}

	if info.ModTime().Before(since) {
		return nil
	}

	content, err := readLogTail(file, info.Size(), MaxLogBytes)
	if err != nil {
		return err
	}

	return collector.addLog(ctx, builder, entryName, content)
}
