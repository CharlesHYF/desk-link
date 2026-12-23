// 按修改时间列出目录内近期的日志文件与轮转备份
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// RecentLogRetentionDays 是诊断导出时采集日志文件的时间窗天数，按文件修改时间判断。
const RecentLogRetentionDays = 7

// logFileNamePattern 匹配当前日志 *.log 与轮转备份 *.log.<数字>。
var logFileNamePattern = regexp.MustCompile(`\.log(\.[0-9]+)?$`)

// ListRecentLogFiles 返回目录顶层修改时间晚于 since 的日志文件完整路径，匹配 *.log 与 *.log.<数字>，按文件名排序。
// 目录不存在时返回空列表；路径是文件或无法读取时返回错误，先用 Stat 判定以避开 Windows 上 ReadDir 对文件报路径不存在。
func ListRecentLogFiles(directory string, since time.Time) ([]string, error) {
	directoryInfo, statErr := os.Stat(directory)
	if os.IsNotExist(statErr) {
		return []string{}, nil
	}

	if statErr != nil {
		return nil, fmt.Errorf("读取日志目录失败: %w", statErr)
	}

	if !directoryInfo.IsDir() {
		return nil, fmt.Errorf("读取日志目录失败: %s 不是目录", directory)
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("读取日志目录失败: %w", err)
	}

	paths := []string{}

	for _, entry := range entries {
		if entry.IsDir() || !logFileNamePattern.MatchString(entry.Name()) {
			continue
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			return nil, fmt.Errorf("读取日志文件信息失败: %w", infoErr)
		}

		if !info.ModTime().After(since) {
			continue
		}

		paths = append(paths, filepath.Join(directory, entry.Name()))
	}

	sort.Strings(paths)

	return paths, nil
}
