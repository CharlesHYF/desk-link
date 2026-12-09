// 生成 desk-link 系统服务与 Sunshine 用户会话服务的 plist
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package macdeploy

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
)

const plistHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`

const plistFooter = `</dict>
</plist>
`

// BuildCorePlist 组装 desk-link 服务的 plist，内含路径一律是系统根下的路径。
func BuildCorePlist(layout Layout) ([]byte, error) {
	logFile := filepath.Join(layout.SystemPath(layout.LogDir()), "core.log")

	var buffer bytes.Buffer
	buffer.WriteString(plistHeader)

	err := writeDaemonEntries(&buffer, CoreLabel, []string{layout.SystemPath(layout.HelperBinary()), "run"}, "", logFile, true)
	if err != nil {
		return nil, fmt.Errorf("生成 desk-link 服务 plist 失败: %w", err)
	}

	buffer.WriteString(plistFooter)

	return buffer.Bytes(), nil
}

// BuildSunshinePlist 组装仅在 Aqua 用户会话运行的 Sunshine plist。
func BuildSunshinePlist(layout Layout) ([]byte, error) {
	runtimeDir := layout.SystemPath(layout.SunshineRuntimeDir())
	arguments := []string{layout.SystemPath(layout.SunshineBinary()), layout.SystemPath(layout.SunshineConfigFile())}

	var buffer bytes.Buffer
	buffer.WriteString(plistHeader)

	err := writeDaemonEntries(&buffer, SunshineLabel, arguments, filepath.Dir(arguments[0]), "/dev/null", false)
	if err != nil {
		return nil, fmt.Errorf("生成 Sunshine 服务 plist 失败: %w", err)
	}

	if err := writeStringEntry(&buffer, "LimitLoadToSessionType", "Aqua"); err != nil {
		return nil, err
	}

	buffer.WriteString("\t<key>EnvironmentVariables</key>\n\t<dict>\n")
	if err := writeStringEntry(&buffer, "HOME", filepath.Join(runtimeDir, "home")); err != nil {
		return nil, err
	}

	buffer.WriteString("\t</dict>\n")
	buffer.WriteString(plistFooter)

	return buffer.Bytes(), nil
}

// writeDaemonEntries 写入 LaunchDaemon 的各个键值，workingDirectory 为空时不写 WorkingDirectory。
// isAlwaysRunning 为 true 时 RunAtLoad 与 KeepAlive 写 true，否则写 false，由 desk-link 按需启停。
func writeDaemonEntries(buffer *bytes.Buffer, label string, arguments []string, workingDirectory string, logFile string, isAlwaysRunning bool) error {
	err := writeStringEntry(buffer, "Label", label)
	if err != nil {
		return err
	}

	buffer.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")

	for _, argument := range arguments {
		escapedArgument, escapeErr := escapeText(argument)
		if escapeErr != nil {
			return escapeErr
		}

		buffer.WriteString("\t\t<string>" + escapedArgument + "</string>\n")
	}

	buffer.WriteString("\t</array>\n")
	autoStartValue := "<false/>"
	if isAlwaysRunning {
		autoStartValue = "<true/>"
	}

	buffer.WriteString("\t<key>RunAtLoad</key>\n\t" + autoStartValue + "\n")
	buffer.WriteString("\t<key>KeepAlive</key>\n\t" + autoStartValue + "\n")

	if workingDirectory != "" {
		err = writeStringEntry(buffer, "WorkingDirectory", workingDirectory)
		if err != nil {
			return err
		}
	}

	err = writeStringEntry(buffer, "StandardOutPath", logFile)
	if err != nil {
		return err
	}

	return writeStringEntry(buffer, "StandardErrorPath", logFile)
}

// writeStringEntry 写入一个字符串类型的键值，键与值都做 XML 转义。
func writeStringEntry(buffer *bytes.Buffer, key string, value string) error {
	escapedKey, err := escapeText(key)
	if err != nil {
		return err
	}

	escapedValue, err := escapeText(value)
	if err != nil {
		return err
	}

	buffer.WriteString("\t<key>" + escapedKey + "</key>\n\t<string>" + escapedValue + "</string>\n")

	return nil
}

// escapeText 转义 XML 文本中的特殊字符，含非法字符时返回错误。
func escapeText(text string) (string, error) {
	var buffer bytes.Buffer

	err := xml.EscapeText(&buffer, []byte(text))
	if err != nil {
		return "", fmt.Errorf("转义 XML 文本失败: %w", err)
	}

	return buffer.String(), nil
}
