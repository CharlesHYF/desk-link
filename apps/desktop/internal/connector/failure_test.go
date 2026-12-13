// 连接失败原因解析与失败文案的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package connector

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestBuildFailureMessageMatchesPRDTable(t *testing.T) {
	tests := []struct {
		name           string
		reason         Reason
		busyClientName string
		wantMessage    string
	}{
		{"对端不在线", ReasonPeerOffline, "", "办公室电脑 已离线"},
		{"对端关闭被控", ReasonRemoteControlDisabled, "", "办公室电脑 没有开启'允许被远程控制'"},
		{"账号不一致", ReasonAccountMismatch, "", "办公室电脑 不属于当前账号，请改用设备 ID 和验证码连接"},
		{"对端正被控", ReasonPeerBusy, "客厅电脑", "办公室电脑 正在被 客厅电脑 控制"},
		{"对端缺权限", ReasonPeerPermissionMissing, "", "办公室电脑 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权"},
		{"配对超时", ReasonPairingTimeout, "", "自动配对超时，请重试；多次失败可导出诊断信息"},
		{"Moonlight 启动失败", ReasonMoonlightLaunchFailed, "", "画面组件启动失败，请重新安装 DeskLink 或导出诊断信息"},
		{"配对被拒绝", ReasonPairingFailed, "", "自动配对失败，请重试；多次失败可导出诊断信息"},
		{"未知原因", ReasonUnknown, "", "办公室电脑 连接失败，请重试；多次失败可导出诊断信息"},
		{"对端正被控但没有名称", ReasonPeerBusy, "", "办公室电脑 正在被其他设备控制"},
		{"设备 ID 不存在", ReasonDeviceNotFound, "", "设备 ID 办公室电脑 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网"},
		{"版本不兼容", ReasonIncompatibleVersion, "", "对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			message := BuildFailureMessage(testCase.reason, "办公室电脑", testCase.busyClientName)

			assert.Equal(t, testCase.wantMessage, message)
		})
	}
}

func TestParseConnectFailureReadsDetailFromWrappedError(t *testing.T) {
	err := fmt.Errorf("外层: %w", newFailure(t, connect.CodeAborted, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, "客厅电脑"))

	failure := parseConnectFailure(err)

	require.NotNil(t, failure)
	assert.Equal(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, failure.GetReason())
	assert.Equal(t, "客厅电脑", failure.GetBusyClientName())
}

func TestParseConnectFailureIgnoresOtherErrors(t *testing.T) {
	connectErr := connect.NewError(connect.CodeAborted, errors.New("忙"))
	detail, err := connect.NewErrorDetail(&desklinkv1.SessionBusyDetail{ActiveClientName: "客厅电脑"})
	require.NoError(t, err)
	connectErr.AddDetail(detail)

	assert.Nil(t, parseConnectFailure(errors.New("普通错误")))
	assert.Nil(t, parseConnectFailure(connectErr))
	assert.Nil(t, parseConnectFailure(nil))
}

func TestConvertReasonMapsEveryReason(t *testing.T) {
	tests := map[desklinkv1.ConnectFailureReason]Reason{
		desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_UNSPECIFIED:             ReasonUnknown,
		desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE:            ReasonPeerOffline,
		desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED: ReasonRemoteControlDisabled,
		desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH:        ReasonAccountMismatch,
		desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY:               ReasonPeerBusy,
		desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING: ReasonPeerPermissionMissing,
		desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT:         ReasonPairingTimeout,
	}

	for protoReason, wantReason := range tests {
		assert.Equal(t, wantReason, convertReason(protoReason), protoReason.String())
	}
}

func TestNewConnectErrorKeepsExistingConnectError(t *testing.T) {
	existing := &ConnectError{Stage: StagePairing, Reason: ReasonPairingTimeout, Message: "已有"}

	result := newConnectError(StageStartStream, "办公室电脑", fmt.Errorf("外层: %w", existing))

	assert.Same(t, existing, result)
}

func TestConnectErrorUnwrapsCause(t *testing.T) {
	cause := errors.New("底层错误")
	connectError := newConnectError(StageCheckNetwork, "办公室电脑", cause)

	assert.ErrorIs(t, connectError, cause)
	assert.Equal(t, connectError.Message, connectError.Error())
}
