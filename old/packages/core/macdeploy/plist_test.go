//go:build !windows

// 校验 LaunchDaemon plist 的结构与路径转义
// 创建日期：2026-12-04
// 修改日期：2026-12-10

package macdeploy

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// plistValue 是解析后的 plist 值，array 与 dict 以外的标量只保存文本或布尔。
type plistValue struct {
	Text    string
	IsTrue  bool
	IsFalse bool
	Strings []string
}

// parsePlistDict 用 encoding/xml 逐个读取顶层 dict 的键值。
func parsePlistDict(t *testing.T, content []byte) map[string]plistValue {
	t.Helper()

	decoder := xml.NewDecoder(strings.NewReader(string(content)))
	entries := map[string]plistValue{}
	currentKey := ""
	isInDict := false

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		require.NoError(t, err)

		start, isStart := token.(xml.StartElement)
		if !isStart {
			continue
		}

		switch start.Name.Local {
		case "dict":
			isInDict = true
		case "key":
			var key string
			require.NoError(t, decoder.DecodeElement(&key, &start))
			currentKey = key
		case "string":
			if !isInDict {
				continue
			}

			var text string
			require.NoError(t, decoder.DecodeElement(&text, &start))
			entries[currentKey] = plistValue{Text: text}
		case "true":
			entries[currentKey] = plistValue{IsTrue: true}
		case "false":
			entries[currentKey] = plistValue{IsFalse: true}
		case "array":
			var array struct {
				Strings []string `xml:"string"`
			}

			require.NoError(t, decoder.DecodeElement(&array, &start))
			entries[currentKey] = plistValue{Strings: array.Strings}
		}
	}

	return entries
}

func TestBuildCorePlist(t *testing.T) {
	layout, err := NewLayout("")
	require.NoError(t, err)

	content, err := BuildCorePlist(layout)
	require.NoError(t, err)

	entries := parsePlistDict(t, content)

	assert.Equal(t, CoreLabel, entries["Label"].Text)
	assert.Equal(t, []string{"/Library/PrivilegedHelperTools/com.desklink.core", "run"}, entries["ProgramArguments"].Strings)
	assert.True(t, entries["RunAtLoad"].IsTrue)
	assert.Contains(t, string(content), "<key>KeepAlive</key>\n\t<dict>\n\t\t<key>SuccessfulExit</key>\n\t\t<false/>")
	assert.Equal(t, "/Library/Logs/DeskLink/core.log", entries["StandardOutPath"].Text)
	assert.Equal(t, "/Library/Logs/DeskLink/core.log", entries["StandardErrorPath"].Text)
	assert.NotContains(t, entries, "WorkingDirectory")
}

func TestCorePlistDeclaresDemandActivationWithoutUnconditionalKeepAlive(t *testing.T) {
	layout, err := NewLayout("")
	require.NoError(t, err)

	content, err := BuildCorePlist(layout)
	require.NoError(t, err)
	plist := string(content)

	require.Contains(t, plist, "<key>SuccessfulExit</key>")
	require.Contains(t, plist, "<key>SockPathName</key>")
	require.Contains(t, plist, "/Library/Application Support/DeskLink/core-activate.sock")
	require.Contains(t, plist, "<key>StartInterval</key>\n\t<integer>300</integer>")
	require.NotContains(t, plist, "<key>KeepAlive</key>\n\t<true/>")
}

func TestBuildSunshinePlist(t *testing.T) {
	layout, err := NewLayout("")
	require.NoError(t, err)

	content, err := BuildSunshinePlist(layout)
	require.NoError(t, err)

	entries := parsePlistDict(t, content)

	assert.Equal(t, SunshineLabel, entries["Label"].Text)
	assert.Equal(t, "Aqua", entries["LimitLoadToSessionType"].Text)
	assert.Equal(t, []string{
		"/Library/Application Support/DeskLink/bin/Sunshine.app/Contents/MacOS/" + SunshineExecutableName,
		"/Library/Application Support/DeskLink/sunshine/sunshine.conf",
	}, entries["ProgramArguments"].Strings)
	assert.True(t, entries["RunAtLoad"].IsFalse)
	assert.True(t, entries["KeepAlive"].IsFalse)
	assert.Equal(t, "/Library/Application Support/DeskLink/bin/Sunshine.app/Contents/MacOS", entries["WorkingDirectory"].Text)
	assert.Equal(t, "/dev/null", entries["StandardOutPath"].Text)
	assert.Equal(t, "/dev/null", entries["StandardErrorPath"].Text)
	assert.Equal(t, "/Library/Application Support/DeskLink/sunshine/runtime/home", entries["HOME"].Text)
}

func TestBuildPlistDeclaresOnlySunshineHome(t *testing.T) {
	layout, err := NewLayout("")
	require.NoError(t, err)

	corePlist, err := BuildCorePlist(layout)
	require.NoError(t, err)

	sunshinePlist, err := BuildSunshinePlist(layout)
	require.NoError(t, err)

	assert.NotContains(t, string(corePlist), "EnvironmentVariables")
	assert.Contains(t, string(sunshinePlist), "EnvironmentVariables")

	for _, content := range [][]byte{corePlist, sunshinePlist} {
		assert.NotContains(t, string(content), "MallocStackLogging")
		assert.NotContains(t, string(content), "MallocStackLoggingNoCompact")
	}
}

func TestBuildPlistOmitsTestRootPrefix(t *testing.T) {
	root := t.TempDir()
	layout, err := NewLayout(root)
	require.NoError(t, err)

	corePlist, err := BuildCorePlist(layout)
	require.NoError(t, err)

	sunshinePlist, err := BuildSunshinePlist(layout)
	require.NoError(t, err)

	assert.NotContains(t, string(corePlist), root)
	assert.NotContains(t, string(sunshinePlist), root)
	assert.Contains(t, string(corePlist), "/Library/PrivilegedHelperTools/com.desklink.core")
	assert.Contains(t, string(sunshinePlist), "/Library/Application Support/DeskLink/bin/Sunshine.app/Contents/MacOS/"+SunshineExecutableName)
}

func TestBuildPlistPassesPlutilLint(t *testing.T) {
	plutilPath, err := exec.LookPath("plutil")
	if err != nil {
		t.Skip("当前系统没有 plutil")
	}

	layout, err := NewLayout("")
	require.NoError(t, err)

	corePlist, err := BuildCorePlist(layout)
	require.NoError(t, err)

	sunshinePlist, err := BuildSunshinePlist(layout)
	require.NoError(t, err)

	plists := map[string][]byte{
		"core.plist":     corePlist,
		"sunshine.plist": sunshinePlist,
	}

	for name, content := range plists {
		plistFile := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(plistFile, content, 0o600))

		output, lintErr := exec.Command(plutilPath, "-lint", plistFile).CombinedOutput()

		require.NoError(t, lintErr, string(output))
	}
}

func TestWriteDaemonEntriesEscapesSpecialCharacters(t *testing.T) {
	var buffer bytes.Buffer
	buffer.WriteString(plistHeader)

	err := writeDaemonEntries(&buffer, "a&b", []string{"/Library/R&D <x>/bin", "run"}, "/Library/R&D", "/Library/Logs/R&D/core.log", true)
	require.NoError(t, err)

	buffer.WriteString(plistFooter)

	assert.Contains(t, buffer.String(), "/Library/R&amp;D &lt;x&gt;/bin")
	assert.NotContains(t, buffer.String(), "R&D <x>")

	entries := parsePlistDict(t, buffer.Bytes())
	assert.Equal(t, "a&b", entries["Label"].Text)
	assert.Equal(t, []string{"/Library/R&D <x>/bin", "run"}, entries["ProgramArguments"].Strings)
	assert.Equal(t, "/Library/R&D", entries["WorkingDirectory"].Text)
	assert.Equal(t, "/Library/Logs/R&D/core.log", entries["StandardOutPath"].Text)
}
