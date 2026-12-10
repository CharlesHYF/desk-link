// 在 DeskLink 的 Moonlight 配置中关闭局域网发现
// 创建日期：2026-12-10
// 修改日期：2026-12-10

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

// mdnsDisabledLine 是关闭 Moonlight mDNS 发现的配置行，DeskLink 总是显式传入被控端地址，不需要发现。
const mdnsDisabledLine = "mdns=false"

// getSettingsRelativePath 返回 portable 模式下当前平台 Moonlight 配置文件的相对位置，macOS 用组织域名，其余平台用组织名。
func getSettingsRelativePath(goos string) string {
	if goos == "darwin" {
		return settingsRelativePaths[0]
	}

	return settingsRelativePaths[1]
}

// disableMdns 在当前平台的配置文件中写入 mdns=false，Moonlight 启动时不再在全部网卡上监听 UDP 5353。
// 该监听会触发 Windows 防火墙与 macOS 本地网络权限弹窗。
func (launcher *Launcher) disableMdns() error {
	settingsPath := filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS))
	content, err := os.ReadFile(settingsPath)

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("读取 Moonlight 配置失败: %w", err)
	}

	updated := buildSettingsWithoutMdns(string(content))

	if updated == string(content) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		return fmt.Errorf("创建 Moonlight 配置目录失败: %w", err)
	}

	return writeFileAtomically(settingsPath, []byte(updated))
}

// buildSettingsWithoutMdns 返回把 [General] 中 mdns 改为 false 后的配置内容，保留其余行与原行尾。
func buildSettingsWithoutMdns(content string) string {
	lineEnding := "\n"

	if strings.Contains(content, "\r\n") {
		lineEnding = "\r\n"
	}

	if content == "" {
		return generalSectionHeader + lineEnding + mdnsDisabledLine + lineEnding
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
		return generalSectionHeader + lineEnding + mdnsDisabledLine + lineEnding + lineEnding + content
	}

	insertIndex := generalIndex + 1

	for index := generalIndex + 1; index < len(lines); index++ {
		trimmed := strings.TrimSpace(lines[index])

		if strings.HasPrefix(trimmed, "[") {
			break
		}

		key, _, _ := strings.Cut(trimmed, "=")

		if strings.TrimSpace(key) == "mdns" {
			lines[index] = mdnsDisabledLine

			return strings.Join(lines, lineEnding) + lineEnding
		}

		if trimmed != "" && trimmed < mdnsDisabledLine {
			insertIndex = index + 1
		}
	}

	updated := make([]string, 0, len(lines)+1)
	updated = append(updated, lines[:insertIndex]...)
	updated = append(updated, mdnsDisabledLine)
	updated = append(updated, lines[insertIndex:]...)

	return strings.Join(updated, lineEnding) + lineEnding
}
