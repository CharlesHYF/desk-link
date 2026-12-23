// 读取 Moonlight 进程的运行日志并识别配对与串流的失败标记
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

// connectionTerminatedPattern 匹配串流会话异常结束的日志，见 moonlight-qt app/streaming/session.cpp 的 clConnectionTerminated。
var connectionTerminatedPattern = regexp.MustCompile(`Connection terminated: (-?\d+)`)

// connectionStageFailedPattern 匹配 moonlight-common-c 建立连接某一阶段失败时单独记录的 failed: <错误码> 消息。
var connectionStageFailedPattern = regexp.MustCompile(`\): failed: (-?\d+)\s*$`)

// connectionStageStartingPattern 匹配 moonlight-common-c 开始建立连接某一阶段的日志，用于诊断信息。
var connectionStageStartingPattern = regexp.MustCompile(`\): Starting (.+?)\.\.\.\s*$`)

// launchRequestFailedPattern 匹配启动或恢复被控端桌面的请求出错或超时，Moonlight 随后停在错误对话框上。
var launchRequestFailedPattern = regexp.MustCompile(`"(launch|resume)" request failed with error|Aborting timed out request for \S*/(launch|resume)\?`)

// terminationMessages 是 Connection terminated 错误码对应的界面文案，错误码定义见 moonlight-common-c src/Limelight.h 的 ML_ERROR_*。
var terminationMessages = map[string]string{
	"-100": "没有收到对方电脑的画面数据，连接已中断，请重试",
	"-101": "网络状况不佳，画面无法连续传输，连接已中断；可降低画质后重试",
	"-102": "对方电脑开始串流时出错，连接已中断；请关闭对方电脑上受版权保护的内容或重启对方电脑后重试",
	"-103": "对方电脑开始串流时出错，连接已中断；请关闭对方电脑上受版权保护的内容或重启对方电脑后重试",
	"-104": "对方电脑画面编码出错，连接已中断；可关闭 HDR 或更换分辨率后重试",
}

// messageLaunchRequestFailed 是启动或恢复被控端桌面的请求失败时的界面文案。
const messageLaunchRequestFailed = "对方电脑没有响应启动画面的请求，请重试；多次失败可导出诊断信息"

// ErrStreamTerminated 表示 Moonlight 日志出现了会话已结束的错误标记，DeskLink 已结束 Moonlight。
var ErrStreamTerminated = errors.New("串流已中断")

// StreamFailure 是串流前预检或串流期间日志监视得到的失败，Error 只返回界面文案。
type StreamFailure struct {
	// kind 是 ErrStreamUnavailable 或 ErrStreamTerminated，供 errors.Is 判断。
	kind error
	// Message 是界面显示的中文文案。
	Message string
	// Detail 是只用于日志与诊断的详情。
	Detail string
}

// Error 返回界面文案。
func (failure *StreamFailure) Error() string {
	return failure.Message
}

// Is 让 errors.Is 按失败类别匹配 ErrStreamUnavailable 或 ErrStreamTerminated。
func (failure *StreamFailure) Is(target error) bool {
	return target == failure.kind
}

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
	// scanMutex 串行化逐行识别，lastStage 只在持有它时读写。
	scanMutex sync.Mutex
	// lastStage 是最近一次开始建立的连接阶段名，只用于诊断信息。
	lastStage string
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

// parseStreamFailure 判断一行 Moonlight 日志是否表示串流会话已失败，lastStage 为最近开始的连接阶段名。
func parseStreamFailure(line string, lastStage string) *StreamFailure {
	if match := connectionTerminatedPattern.FindStringSubmatch(line); match != nil {
		code := match[1]

		// 错误码 0 是正常结束，用户关闭窗口或 DeskLink 结束会话时出现。
		if code == "0" {
			return nil
		}

		message, isKnown := terminationMessages[code]

		if !isKnown {
			message = "画面连接已中断（错误码 " + code + "），请重试；多次失败可导出诊断信息"
		}

		return &StreamFailure{kind: ErrStreamTerminated, Message: message, Detail: "Connection terminated: " + code}
	}

	if match := connectionStageFailedPattern.FindStringSubmatch(line); match != nil {
		return &StreamFailure{
			kind:    ErrStreamTerminated,
			Message: "建立画面连接失败（错误码 " + match[1] + "），请重试；多次失败可导出诊断信息",
			Detail:  "stage " + lastStage + " failed: " + match[1],
		}
	}

	if launchRequestFailedPattern.MatchString(line) {
		return &StreamFailure{kind: ErrStreamTerminated, Message: messageLaunchRequestFailed, Detail: "launch request failed"}
	}

	return nil
}

// queryStreamFailure 读取日志新增行并返回第一条串流失败，没有时返回 nil。
func (tail *logTail) queryStreamFailure() *StreamFailure {
	tail.scanMutex.Lock()
	defer tail.scanMutex.Unlock()

	for _, line := range tail.readLines() {
		if match := connectionStageStartingPattern.FindStringSubmatch(line); match != nil {
			tail.lastStage = match[1]

			continue
		}

		if failure := parseStreamFailure(line, tail.lastStage); failure != nil {
			return failure
		}
	}

	return nil
}
