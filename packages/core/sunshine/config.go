// 渲染并原子写入 Sunshine 实例的配置文件与目录结构
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package sunshine

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// 配置目录与配置文件的权限，状态与凭据只允许当前账户读写。
const (
	dirPermission  os.FileMode = 0o700
	filePermission os.FileMode = 0o600
)

// webUIOrigin 限制管理网页只接受本机来源。
const webUIOrigin = "pc"

// systemTrayDisabled 是 DeskLink 写入自有实例的托盘关闭值。
const systemTrayDisabled = "disabled"

// pingTimeoutMs 是启动会话等待 RTSP 握手完成与串流中等待客户端心跳的毫秒数，高延迟链路上默认 10 秒不够完成握手。
const pingTimeoutMs = "30000"

// minLogLevel 是自有实例的 Sunshine 日志级别；debug 虽记录每个 HTTP 请求，但会逐条记录串流输入的键码与文字，因此固定为 info。
const minLogLevel = "info"

// instanceHostName 是该实例在 Moonlight 中显示的主机名，与用户自己的 Sunshine 区分。
const instanceHostName = "DeskLink"

// EnsureDirs 创建配置目录、证书目录、子进程 HOME 目录与配置文件所在目录。
func (layout Layout) EnsureDirs() error {
	if layout.runtimeDir != "" {
		return nil
	}

	dirs := []string{
		layout.configDir,
		filepath.Dir(layout.CertFile()),
		layout.HomeDir(),
		filepath.Dir(layout.ConfigFile()),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, dirPermission); err != nil {
			return fmt.Errorf("创建目录失败 %s: %w", dir, err)
		}
	}

	return nil
}

// RenderConfig 渲染不指定输出显示器的 sunshine.conf 内容。
func (layout Layout) RenderConfig(base int) (string, error) {
	return layout.RenderConfigWithOutput(base, "")
}

// RenderConfigWithOutput 渲染 sunshine.conf 内容，路径项全部使用配置目录下的绝对路径。
// outputName 非空时写入 output_name，用于指定串流的显示器。
func (layout Layout) RenderConfigWithOutput(base int, outputName string) (string, error) {
	if _, err := ports.DerivePortSet(base); err != nil {
		return "", err
	}

	entries := []struct {
		key   string
		value string
	}{
		{"port", strconv.Itoa(base)},
		{"bind_address", LoopbackHost},
		{"address_family", "ipv4"},
		{"origin_web_ui_allowed", webUIOrigin},
		{"upnp", "off"},
		{"ping_timeout", pingTimeoutMs},
		{"sunshine_name", instanceHostName},
		{"system_tray", systemTrayDisabled},
		{"min_log_level", minLogLevel},
		{"file_state", layout.StateFile()},
		{"credentials_file", layout.StateFile()},
		{"pkey", layout.KeyFile()},
		{"cert", layout.CertFile()},
		{"log_path", layout.LogFile()},
		{"file_apps", layout.AppsFile()},
	}

	if outputName != "" {
		entries = append(entries, struct {
			key   string
			value string
		}{"output_name", outputName})
	}

	var builder strings.Builder

	for _, entry := range entries {
		if strings.ContainsAny(entry.value, "\r\n") {
			return "", fmt.Errorf("配置项 %s 含换行: %w", entry.key, ErrConfigDirInvalid)
		}

		builder.WriteString(entry.key)
		builder.WriteString(" = ")
		builder.WriteString(entry.value)
		builder.WriteString("\n")
	}

	return builder.String(), nil
}

// WriteConfig 创建目录并写入不指定输出显示器的 sunshine.conf。
func (layout Layout) WriteConfig(base int) error {
	return layout.WriteConfigWithOutput(base, "")
}

// WriteConfigWithOutput 创建目录并写入 sunshine.conf，outputName 非空时指定串流显示器。
func (layout Layout) WriteConfigWithOutput(base int, outputName string) error {
	content, err := layout.RenderConfigWithOutput(base, outputName)

	if err != nil {
		return err
	}

	if err := layout.EnsureDirs(); err != nil {
		return err
	}

	mode := filePermission
	if layout.runtimeDir != "" {
		mode = 0o644
	}

	return writeFileAtomic(layout.ConfigFile(), []byte(content), mode)
}

// writeFileAtomic 先写同目录临时文件再重命名，避免进程中断时留下半个文件。
func writeFileAtomic(path string, content []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.part")

	if err != nil {
		return fmt.Errorf("创建临时文件失败 %s: %w", path, err)
	}

	partPath := file.Name()

	if err := writePartFile(file, content, mode); err != nil {
		_ = os.Remove(partPath)

		return fmt.Errorf("写入临时文件失败 %s: %w", path, err)
	}

	if err := os.Rename(partPath, path); err != nil {
		_ = os.Remove(partPath)

		return fmt.Errorf("替换文件失败 %s: %w", path, err)
	}

	return nil
}

// writePartFile 写入内容、设置权限并关闭文件。
func writePartFile(file *os.File, content []byte, mode os.FileMode) error {
	if _, err := file.Write(content); err != nil {
		_ = file.Close()

		return err
	}

	if err := file.Chmod(mode); err != nil {
		_ = file.Close()

		return err
	}

	return file.Close()
}
