// 连接编排接口文档与服务端实现、桌面端失败文案的一致性测试
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package connection

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	connectionAPIDocPath = "../../../../docs/modules/proto/connection-api.md"
	failureSourcePath    = "../../../desktop/internal/connector/failure.go"
	otherErrorHeading    = "### 其他错误码"
	reasonTableHeading   = "### ConnectFailureReason 取值"
)

// failureMessageCase 描述一个失败原因在文档文案列与 failure.go 源码中应出现的文本。
type failureMessageCase struct {
	reasonName    string
	docText       string
	sourceLiteral string
}

var failureMessageCases = []failureMessageCase{
	{
		reasonName:    "CONNECT_FAILURE_REASON_PEER_OFFLINE",
		docText:       "{设备名} 已离线",
		sourceLiteral: `deviceName + " 已离线"`,
	},
	{
		reasonName:    "CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED",
		docText:       "{设备名} 没有开启'允许被远程控制'",
		sourceLiteral: `deviceName + " 没有开启'允许被远程控制'"`,
	},
	{
		reasonName:    "CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH",
		docText:       "{设备名} 不属于当前账号，请改用设备 ID 和验证码连接",
		sourceLiteral: `deviceName + " 不属于当前账号，请改用设备 ID 和验证码连接"`,
	},
	{
		reasonName:    "CONNECT_FAILURE_REASON_PEER_BUSY",
		docText:       "{设备名} 正在被 {busy_client_name} 控制",
		sourceLiteral: `deviceName + " 正在被 " + busyClientName + " 控制"`,
	},
	{
		reasonName:    "CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING",
		docText:       "{设备名} 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权",
		sourceLiteral: `deviceName + " 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权"`,
	},
	{
		reasonName:    "CONNECT_FAILURE_REASON_PAIRING_TIMEOUT",
		docText:       "自动配对超时，请重试；多次失败可导出诊断信息",
		sourceLiteral: `"自动配对超时，请重试；多次失败可导出诊断信息"`,
	},
	{
		reasonName:    "CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND",
		docText:       "设备 ID {ID} 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网",
		sourceLiteral: `"设备 ID " + deviceName + " 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网"`,
	},
	{
		reasonName:    "CONNECT_FAILURE_REASON_INCOMPATIBLE_VERSION",
		docText:       "对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接",
		sourceLiteral: `"对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接"`,
	},
}

// readFileText 读取文本文件，失败时终止测试。
func readFileText(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)

	require.NoError(t, err)

	return string(content)
}

// getSectionLines 返回以 heading 开头的小节正文行，到下一个同级或更高级标题为止。
func getSectionLines(t *testing.T, document string, heading string) []string {
	t.Helper()

	sectionLines := []string{}
	isInSection := false

	for _, line := range strings.Split(document, "\n") {
		if strings.TrimSpace(line) == heading {
			isInSection = true

			continue
		}

		if isInSection && strings.HasPrefix(line, "#") {
			break
		}

		if isInSection {
			sectionLines = append(sectionLines, line)
		}
	}

	require.NotEmpty(t, sectionLines, "文档缺少小节 %s", heading)

	return sectionLines
}

// findTableRow 返回小节中包含 keyword 的表格行，找不到时终止测试。
func findTableRow(t *testing.T, sectionLines []string, keyword string) string {
	t.Helper()

	for _, line := range sectionLines {
		if strings.HasPrefix(line, "|") && strings.Contains(line, keyword) {
			return line
		}
	}

	require.FailNow(t, fmt.Sprintf("小节中没有包含 %s 的表格行", keyword))

	return ""
}

// getLastTableCell 返回表格行最后一列的文本。
func getLastTableCell(row string) string {
	cells := strings.Split(strings.Trim(strings.TrimSpace(row), "|"), "|")

	return strings.TrimSpace(cells[len(cells)-1])
}

func TestConnectionAPIDocHasNoStaleStatement(t *testing.T) {
	document := readFileText(t, connectionAPIDocPath)

	staleTexts := []string{"Unimplemented", "属后续任务", "随服务端实现任务补充"}

	for _, staleText := range staleTexts {
		require.NotContains(t, document, staleText)
	}
}

func TestConnectionAPIDocOtherErrorTableMatchesImplementation(t *testing.T) {
	document := readFileText(t, connectionAPIDocPath)
	sectionLines := getSectionLines(t, document, otherErrorHeading)

	for _, line := range sectionLines {
		require.NotContains(t, line, "`NotFound`", "服务端不返回 NotFound，设备不在对端列表时按 PEER_OFFLINE 返回")
	}

	unavailableRow := findTableRow(t, sectionLines, "`Unavailable`")

	require.Contains(t, unavailableRow, "PEER_OFFLINE")
}

func TestConnectionAPIDocMarksPermissionMissingAsNotProduced(t *testing.T) {
	document := readFileText(t, connectionAPIDocPath)
	sectionLines := getSectionLines(t, document, reasonTableHeading)

	row := findTableRow(t, sectionLines, "CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING")

	require.Contains(t, row, "本模块不产生")
}

func TestConnectionAPIDocMessagesMatchFailureSource(t *testing.T) {
	document := readFileText(t, connectionAPIDocPath)
	failureSource := readFileText(t, failureSourcePath)
	sectionLines := getSectionLines(t, document, reasonTableHeading)

	for _, messageCase := range failureMessageCases {
		t.Run(messageCase.reasonName, func(t *testing.T) {
			row := findTableRow(t, sectionLines, messageCase.reasonName)

			require.Contains(t, getLastTableCell(row), messageCase.docText)
			require.Contains(t, failureSource, messageCase.sourceLiteral)
		})
	}
}

func TestConnectDeviceReportsPeerOfflineWhenPeerNotFound(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.peers.findError = fmt.Errorf("设备 %s: %w", testDeviceID, tailnet.ErrPeerNotFound)

	_, err := testHarness.connectDevice(testDeviceID)

	requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)
	require.Equal(t, 0, testHarness.recorder.count("remote-request"))
}
