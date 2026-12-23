// 在 DeskLink 的 Moonlight 配置中写入固定设置：关闭局域网发现、关闭启动配置警告并使用简体中文界面
// 创建日期：2026-12-10
// 修改日期：2026-12-13

package moonlight

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// fixedGeneralSettings 是每次启动前写入 [General] 的设置，按键名顺序排列。
// confwarnings=false 关闭串流开始时的配置警告提示；language=3 是简体中文界面；mdns=false 关闭局域网发现。
var fixedGeneralSettings = [][2]string{
	{"confwarnings", "false"},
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

// EnsureClientUniqueID 读取当前平台配置 [General] 中的 Moonlight 客户端 uniqueid，没有时按 Moonlight 的格式生成并写入。
// 预先写入后 Moonlight 启动时直接沿用该值，控制端无需等待 Moonlight 进程生成即可把 uniqueid 交给被控端。
func (launcher *Launcher) EnsureClientUniqueID() (string, error) {
	settingsPath := filepath.Join(launcher.options.ConfigDir, getSettingsRelativePath(runtime.GOOS))
	content, err := os.ReadFile(settingsPath)

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("读取 Moonlight 配置失败: %w", err)
	}

	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	uniqueID := strings.TrimSpace(readSectionValues(lines, generalSectionHeader)["uniqueid"])

	if uniqueID != "" {
		return uniqueID, nil
	}

	var randomBytes [8]byte

	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "", fmt.Errorf("生成 Moonlight 客户端标识失败: %w", err)
	}

	uniqueID = strconv.FormatUint(binary.LittleEndian.Uint64(randomBytes[:]), 16)

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		return "", fmt.Errorf("创建 Moonlight 配置目录失败: %w", err)
	}

	if err := writeFileAtomically(settingsPath, []byte(buildSettingsWithGeneralValue(string(content), "uniqueid", uniqueID))); err != nil {
		return "", err
	}

	return uniqueID, nil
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
