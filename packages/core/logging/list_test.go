// 校验近期日志文件列表的匹配规则、时间过滤与排序
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package logging

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeLogFile 在目录下写入文件并设置修改时间。
func writeLogFile(t *testing.T, directory string, name string, modifiedAt time.Time) {
	t.Helper()

	path := filepath.Join(directory, name)

	require.NoError(t, os.WriteFile(path, []byte("x\n"), 0o600))
	require.NoError(t, os.Chtimes(path, modifiedAt, modifiedAt))
}

func TestListRecentLogFilesMatchesLogAndRotatedBackups(t *testing.T) {
	directory := t.TempDir()
	recent := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	since := recent.AddDate(0, 0, -7)

	for _, name := range []string{"desk-link.log.2", "desk-link.log", "desk-link.log.1", "core.log", "desklink.log.10"} {
		writeLogFile(t, directory, name, recent)
	}

	paths, err := ListRecentLogFiles(directory, since)
	require.NoError(t, err)

	expected := []string{}

	for _, name := range []string{"core.log", "desk-link.log", "desk-link.log.1", "desk-link.log.2", "desklink.log.10"} {
		expected = append(expected, filepath.Join(directory, name))
	}

	assert.Equal(t, expected, paths, "结果按路径排序且包含 .log 与 .log.N")
}

func TestListRecentLogFilesSkipsOtherNames(t *testing.T) {
	directory := t.TempDir()
	recent := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)

	for _, name := range []string{"notes.txt", "desk-link.log.bak", "desk-link.log.1.gz", "logfile", "sunshine.conf"} {
		writeLogFile(t, directory, name, recent)
	}

	require.NoError(t, os.Mkdir(filepath.Join(directory, "nested.log"), 0o700))

	paths, err := ListRecentLogFiles(directory, recent.AddDate(0, 0, -7))
	require.NoError(t, err)

	assert.Empty(t, paths)
}

func TestLogFileNamePatternMatchesOnlyLogAndNumberedBackups(t *testing.T) {
	testCases := []struct {
		name      string
		fileName  string
		isMatched bool
	}{
		{name: "末尾带点的 log 不匹配", fileName: "desk-link.log.", isMatched: false},
		{name: "非数字后缀不匹配", fileName: "desk-link.log.bak", isMatched: false},
		{name: "压缩的轮转备份不匹配", fileName: "desk-link.log.1.gz", isMatched: false},
		{name: "无扩展名不匹配", fileName: "logfile", isMatched: false},
		{name: "当前日志匹配", fileName: "desk-link.log", isMatched: true},
		{name: "数字轮转备份匹配", fileName: "desk-link.log.12", isMatched: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.fileName, func(t *testing.T) {
			assert.Equal(t, testCase.isMatched, logFileNamePattern.MatchString(testCase.fileName), testCase.name)
		})
	}
}

func TestListRecentLogFilesSkipsFilesNotNewerThanSince(t *testing.T) {
	directory := t.TempDir()
	since := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)

	writeLogFile(t, directory, "old.log", since.Add(-time.Hour))
	writeLogFile(t, directory, "boundary.log", since)
	writeLogFile(t, directory, "new.log", since.Add(time.Hour))
	writeLogFile(t, directory, "old.log.1", since.Add(-time.Hour))

	paths, err := ListRecentLogFiles(directory, since)
	require.NoError(t, err)

	assert.Equal(t, []string{filepath.Join(directory, "new.log")}, paths)
}

func TestListRecentLogFilesReturnsEmptyWhenDirectoryMissing(t *testing.T) {
	paths, err := ListRecentLogFiles(filepath.Join(t.TempDir(), "missing"), time.Now())

	require.NoError(t, err)
	assert.NotNil(t, paths)
	assert.Empty(t, paths)
}

func TestListRecentLogFilesReturnsErrorWhenPathIsFile(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "not-a-directory")

	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))

	_, err := ListRecentLogFiles(filePath, time.Now())

	require.Error(t, err)
}
