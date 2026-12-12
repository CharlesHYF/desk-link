// 读取 Moonlight 进程的运行日志并识别配对失败标记
// 创建日期：2026-12-12
// 修改日期：2026-12-13

package moonlight

import (
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxLogReadBytes 是单次读取日志新增内容的上限，Moonlight 自身把单个日志限制在 10 MB。
const maxLogReadBytes = 256 * 1024

// moonlightLogNamePattern 匹配 Moonlight 写在工作目录的日志名 Moonlight-<秒级时间戳>.log，不匹配 DeskLink 自己的输出日志。
var moonlightLogNamePattern = regexp.MustCompile(`^Moonlight-(\d+)\.log$`)

// pairStageFailurePattern 匹配 Moonlight 配对某一阶段失败的日志，见 moonlight-qt app/backend/nvpairingmanager.cpp。
var pairStageFailurePattern = regexp.MustCompile(`Failed pairing at stage #(\d+)`)

// pairFailureMarkers 是 Moonlight 配对失败且随后停在错误对话框时写入日志的固定文本与对应的中文说明。
var pairFailureMarkers = [][2]string{
	{"Incorrect PIN", "配对 PIN 与被控端不一致"},
	{"MITM detected", "被控端证书签名校验失败"},
	{"Server likely already pairing", "被控端正在处理另一个配对请求"},
	{`"pair" request failed with error`, "配对请求没有得到被控端响应"},
}

// logTail 按偏移读取一个 Moonlight 进程的日志新增行，可并发调用。
type logTail struct {
	mutex     sync.Mutex
	configDir string
	// startedSecond 是进程启动时刻的秒级时间戳，Moonlight 的日志名不早于它。
	startedSecond int64
	path          string
	// isFixedPath 为 true 时 path 是 DeskLink 重定向输出的日志，不再按文件名查找。
	isFixedPath bool
	offset      int64
	partialLine string
}

// newLogTail 创建日志读取器，fixedPath 非空时读取该文件，否则在配置目录中查找本次进程的 Moonlight-<秒>.log。
func newLogTail(configDir string, fixedPath string, startedAt time.Time) *logTail {
	return &logTail{
		configDir:     configDir,
		startedSecond: startedAt.Unix(),
		path:          fixedPath,
		isFixedPath:   fixedPath != "",
	}
}

// readLines 返回自上次读取以来新增的完整行，日志尚未出现或读取失败时返回空。
func (tail *logTail) readLines() []string {
	tail.mutex.Lock()
	defer tail.mutex.Unlock()

	if tail.path == "" {
		tail.path = findMoonlightLog(tail.configDir, tail.startedSecond)
	}

	if tail.path == "" {
		return nil
	}

	content, err := readFileFrom(tail.path, tail.offset)

	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("读取 Moonlight 日志失败", "path", tail.path, "error", err)
		}

		return nil
	}

	tail.offset += int64(len(content))
	text := tail.partialLine + strings.ReplaceAll(string(content), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	tail.partialLine = lines[len(lines)-1]

	return lines[:len(lines)-1]
}

// findMoonlightLog 返回配置目录中时间戳不早于 startedSecond 的最新 Moonlight 日志，没有时返回空串。
func findMoonlightLog(configDir string, startedSecond int64) string {
	entries, err := os.ReadDir(configDir)

	if err != nil {
		return ""
	}

	latestPath := ""
	latestSecond := int64(-1)

	for _, entry := range entries {
		match := moonlightLogNamePattern.FindStringSubmatch(entry.Name())

		if match == nil || entry.IsDir() {
			continue
		}

		second, err := strconv.ParseInt(match[1], 10, 64)

		if err != nil || second < startedSecond || second <= latestSecond {
			continue
		}

		latestSecond = second
		latestPath = filepath.Join(configDir, entry.Name())
	}

	return latestPath
}

// readFileFrom 从 offset 起读取文件，最多读取 maxLogReadBytes 字节。
func readFileFrom(path string, offset int64) ([]byte, error) {
	file, err := os.Open(path)

	if err != nil {
		return nil, err
	}

	defer func() {
		_ = file.Close()
	}()

	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}

	return io.ReadAll(io.LimitReader(file, maxLogReadBytes))
}

// parsePairFailure 判断一行 Moonlight 日志是否表示配对已失败，返回中文说明；日志行本身不含 PIN。
func parsePairFailure(line string) (string, bool) {
	if match := pairStageFailurePattern.FindStringSubmatch(line); match != nil {
		return "配对在第 " + match[1] + " 阶段失败", true
	}

	for _, marker := range pairFailureMarkers {
		if strings.Contains(line, marker[0]) {
			return marker[1], true
		}
	}

	return "", false
}

// queryPairFailure 读取日志新增行并返回第一条配对失败说明，没有时第二个返回值为 false。
func (tail *logTail) queryPairFailure() (string, bool) {
	for _, line := range tail.readLines() {
		if detail, isFailed := parsePairFailure(line); isFailed {
			return detail, true
		}
	}

	return "", false
}
