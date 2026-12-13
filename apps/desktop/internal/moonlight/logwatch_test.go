// 验证 Moonlight 日志的查找、增量读取与配对失败标记识别
// 创建日期：2026-12-12
// 修改日期：2026-12-13

package moonlight

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stageFiveFailureLog 是 Moonlight 6.2.0 第 5 阶段 HTTPS pairchallenge 失败时写入的日志。
const stageFiveFailureLog = "00:00:01 - Qt Info: Pairing with server generation: 7\n00:00:02 - Qt Critical: Failed pairing at stage #5\n"

func TestParsePairFailureRecognizesMoonlightMarkers(t *testing.T) {
	cases := []struct {
		line   string
		detail string
	}{
		{line: "00:00:02 - Qt Critical: Failed pairing at stage #5", detail: "配对在第 5 阶段失败"},
		{line: "00:00:02 - Qt Critical: Failed pairing at stage #1", detail: "配对在第 1 阶段失败"},
		{line: "00:00:02 - Qt Critical: Incorrect PIN", detail: "配对 PIN 与被控端不一致"},
		{line: "00:00:02 - Qt Critical: MITM detected", detail: "被控端证书签名校验失败"},
		{line: "00:00:02 - Qt Critical: Server likely already pairing", detail: "被控端正在处理另一个配对请求"},
		{line: `00:00:02 - Qt Warning: "pair" request failed with error: QNetworkReply::ConnectionRefusedError`, detail: "配对请求没有得到被控端响应"},
	}

	for _, testCase := range cases {
		detail, isFailed := parsePairFailure(testCase.line)

		assert.True(t, isFailed, testCase.line)
		assert.Equal(t, testCase.detail, detail)
	}

	_, isFailed := parsePairFailure("00:00:01 - Qt Info: Pairing with server generation: 7")

	assert.False(t, isFailed)
}

func TestFindMoonlightLogSkipsOlderAndDeskLinkLogs(t *testing.T) {
	configDir := t.TempDir()
	startedAt := time.Unix(1_800_000_000, 0)

	for _, name := range []string{"Moonlight-1799999999.log", "Moonlight-desklink-1800000005000.log", "Moonlight-1800000001.log", "Moonlight-1800000003.log"} {
		require.NoError(t, os.WriteFile(filepath.Join(configDir, name), nil, 0o600))
	}

	assert.Equal(t, filepath.Join(configDir, "Moonlight-1800000003.log"), findMoonlightLog(configDir, startedAt.Unix()))
	assert.Empty(t, findMoonlightLog(configDir, startedAt.Unix()+10), "进程启动前的日志不属于本次进程")
}

func TestLogTailReturnsOnlyCompleteNewLines(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "Moonlight-desklink-1.log")
	require.NoError(t, os.WriteFile(logPath, []byte("first\r\nsec"), 0o600))
	tail := newLogTail(filepath.Dir(logPath), logPath, time.Now())

	assert.Equal(t, []string{"first"}, tail.readLines())

	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = file.WriteString("ond\nthird\n")
	require.NoError(t, err)
	require.NoError(t, file.Close())

	assert.Equal(t, []string{"second", "third"}, tail.readLines())
	assert.Empty(t, tail.readLines())
}

func TestLogTailWaitsForMoonlightLogToAppear(t *testing.T) {
	configDir := t.TempDir()
	startedAt := time.Now()
	tail := newLogTail(configDir, "", startedAt)

	assert.Empty(t, tail.readLines())

	logName := "Moonlight-" + strconv.FormatInt(startedAt.Unix(), 10) + ".log"
	require.NoError(t, os.WriteFile(filepath.Join(configDir, logName), []byte(stageFiveFailureLog), 0o600))

	detail, isFailed := tail.queryPairFailure()

	assert.True(t, isFailed)
	assert.Equal(t, "配对在第 5 阶段失败", detail)
}

func TestParseStreamFailureMapsMoonlightMarkers(t *testing.T) {
	cases := []struct {
		line    string
		message string
	}{
		{line: "00:01:05 - SDL Error (0): Connection terminated: -100", message: "没有收到对方电脑的画面数据，连接已中断，请重试"},
		{line: "00:01:05 - SDL Error (0): Connection terminated: -101", message: "网络状况不佳，画面无法连续传输，连接已中断；可降低画质后重试"},
		{line: "00:01:05 - SDL Error (0): Connection terminated: -102", message: "对方电脑开始串流时出错，连接已中断；请关闭对方电脑上受版权保护的内容或重启对方电脑后重试"},
		{line: "00:01:05 - SDL Error (0): Connection terminated: -103", message: "对方电脑开始串流时出错，连接已中断；请关闭对方电脑上受版权保护的内容或重启对方电脑后重试"},
		{line: "00:01:05 - SDL Error (0): Connection terminated: -104", message: "对方电脑画面编码出错，连接已中断；可关闭 HDR 或更换分辨率后重试"},
		{line: "00:01:05 - SDL Error (0): Connection terminated: 10054", message: "画面连接已中断（错误码 10054），请重试；多次失败可导出诊断信息"},
		{line: "00:00:02 - SDL Info (0): failed: -1", message: "建立画面连接失败（错误码 -1），请重试；多次失败可导出诊断信息"},
		{line: `00:00:02 - Qt Warning: "launch" request failed with error: QNetworkReply::RemoteHostClosedError`, message: messageLaunchRequestFailed},
		{line: `00:00:02 - Qt Warning: "resume" request failed with error: QNetworkReply::TimeoutError`, message: messageLaunchRequestFailed},
		{line: "00:00:02 - Qt Warning: Aborting timed out request for https://[::1]:47984/launch?uniqueid=0123", message: messageLaunchRequestFailed},
	}

	for _, testCase := range cases {
		failure := parseStreamFailure(testCase.line, "RTSP handshake")

		require.NotNil(t, failure, testCase.line)
		assert.Equal(t, testCase.message, failure.Message)
		assert.ErrorIs(t, failure, ErrStreamTerminated)
	}

	ignoredLines := []string{
		"00:01:05 - SDL Error (0): Connection terminated: 0",
		"00:00:02 - Qt Warning: Aborting timed out request for https://[::1]:47984/serverinfo?uniqueid=0123",
		`00:00:02 - Qt Warning: "serverinfo" request failed with error: QNetworkReply::TimeoutError`,
		"00:00:02 - SDL Error (0): SDL_InitSubSystem(SDL_INIT_VIDEO) failed: no display",
	}

	for _, line := range ignoredLines {
		assert.Nil(t, parseStreamFailure(line, ""), line)
	}
}
