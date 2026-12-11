// 在 DeskLink 的 Moonlight 配置中写入固定设置：关闭局域网发现并使用简体中文界面
// 创建日期：2026-12-10
// 修改日期：2026-12-11

package moonlight

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// fixedGeneralSettings 是每次启动前写入 [General] 的设置，按键名顺序排列。
// language=3 是 Moonlight 的简体中文界面；mdns=false 关闭局域网发现，DeskLink 总是显式传入被控端地址。
var fixedGeneralSettings = [][2]string{
	{"language", "3"},
	{"mdns", "false"},
}

// getSettingsRelativePath 返回 portable 模式下当前平台 Moonlight 配置文件的相对位置，macOS 用组织域名，其余平台用组织名。
func getSettingsRelativePath(goos string) string {
	if goos == "darwin" {
		return settingsRelativePaths[0]
	}

	return settingsRelativePaths[1]
}

// applyFixedSettings 在当前平台的配置文件中写入固定设置，Moonlight 使用简体中文界面且不在全部网卡上监听 UDP 5353。
// mDNS 监听会触发 Windows 防火墙与 macOS 本地网络权限弹窗。
func (launcher *Launcher) applyFixedSettings() error {
	settingsPath := filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS))
	content, err := os.ReadFile(settingsPath)

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("读取 Moonlight 配置失败: %w", err)
	}

	updated := string(content)

	for _, setting := range fixedGeneralSettings {
		updated = buildSettingsWithGeneralValue(updated, setting[0], setting[1])
	}

	if updated == string(content) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		return fmt.Errorf("创建 Moonlight 配置目录失败: %w", err)
	}

	return writeFileAtomically(settingsPath, []byte(updated))
}

// buildSettingsWithGeneralValue 返回把 [General] 中 key 设为 value 后的配置内容，保留其余行与原行尾。
func buildSettingsWithGeneralValue(content string, key string, value string) string {
	settingLine := key + "=" + value
	lineEnding := "\n"

	if strings.Contains(content, "\r\n") {
		lineEnding = "\r\n"
	}

	if content == "" {
		return generalSectionHeader + lineEnding + settingLine + lineEnding
	}

	lines := strings.Split(strings.TrimSuffix(content, lineEnding), lineEnding)
	generalIndex := -1

	for index, line := range lines {
		if strings.TrimPrefix(strings.TrimSpace(line), "\ufeff") == generalSectionHeader {
			generalIndex = index

			break
		}
	}

	if generalIndex < 0 {
		return generalSectionHeader + lineEnding + settingLine + lineEnding + lineEnding + content
	}

	insertIndex := generalIndex + 1

	for index := generalIndex + 1; index < len(lines); index++ {
		trimmed := strings.TrimSpace(lines[index])

		if strings.HasPrefix(trimmed, "[") {
			break
		}

		lineKey, _, _ := strings.Cut(trimmed, "=")

		if strings.TrimSpace(lineKey) == key {
			lines[index] = settingLine

			return strings.Join(lines, lineEnding) + lineEnding
		}

		if trimmed != "" && trimmed < settingLine {
			insertIndex = index + 1
		}
	}

	updated := make([]string, 0, len(lines)+1)
	updated = append(updated, lines[:insertIndex]...)
	updated = append(updated, settingLine)
	updated = append(updated, lines[insertIndex:]...)

	return strings.Join(updated, lineEnding) + lineEnding
}
