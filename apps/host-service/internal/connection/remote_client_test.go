// 远端错误映射与默认 SessionService 客户端的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package connection

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestMapRequestSessionErrorCoversEveryReason(t *testing.T) {
	testCases := []struct {
		name         string
		err          error
		expectedCode connect.Code
		reason       desklinkv1.ConnectFailureReason
		hasReason    bool
	}{
		{
			name:         "FailedPrecondition",
			err:          connect.NewError(connect.CodeFailedPrecondition, errors.New("x")),
			expectedCode: connect.CodeFailedPrecondition,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED,
			hasReason:    true,
		},
		{
			name:         "PermissionDenied",
			err:          connect.NewError(connect.CodePermissionDenied, errors.New("x")),
			expectedCode: connect.CodePermissionDenied,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH,
			hasReason:    true,
		},
		{
			name:         "Aborted 无详情",
			err:          connect.NewError(connect.CodeAborted, errors.New("x")),
			expectedCode: connect.CodeAborted,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY,
			hasReason:    true,
		},
		{
			name:         "Unavailable",
			err:          connect.NewError(connect.CodeUnavailable, errors.New("x")),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
			hasReason:    true,
		},
		{
			name:         "远端调用超时",
			err:          connect.NewError(connect.CodeDeadlineExceeded, context.DeadlineExceeded),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
			hasReason:    true,
		},
		{
			name:         "非 connect 网络错误",
			err:          fmt.Errorf("dial: %w", errors.New("connection refused")),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
			hasReason:    true,
		},
		{
			name:         "其余错误码",
			err:          connect.NewError(connect.CodeInvalidArgument, errors.New("x")),
			expectedCode: connect.CodeInternal,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			mapped := mapRequestSessionError(testCase.err)

			require.Equal(t, testCase.expectedCode, connect.CodeOf(mapped))

			failure := getConnectFailure(t, mapped)

			if !testCase.hasReason {
				require.Nil(t, failure)

				return
			}

			require.NotNil(t, failure)
			require.Equal(t, testCase.reason, failure.GetReason())
			require.Empty(t, failure.GetBusyClientName())
		})
	}
}

func TestMapRequestSessionErrorExtractsBusyClientName(t *testing.T) {
	remoteError := connect.NewError(connect.CodeAborted, errors.New("busy"))
	detail, err := connect.NewErrorDetail(&desklinkv1.SessionBusyDetail{ActiveClientName: "office-pc"})

	require.NoError(t, err)

	remoteError.AddDetail(detail)

	failure := getConnectFailure(t, mapRequestSessionError(remoteError))

	require.Equal(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, failure.GetReason())
	require.Equal(t, "office-pc", failure.GetBusyClientName())
}

func TestIsPairingTimeoutError(t *testing.T) {
	require.True(t, isPairingTimeoutError(connect.NewError(connect.CodeDeadlineExceeded, errors.New("x"))))
	require.True(t, isPairingTimeoutError(fmt.Errorf("wrap: %w", context.DeadlineExceeded)))
	require.False(t, isPairingTimeoutError(connect.NewError(connect.CodeUnavailable, errors.New("x"))))
	require.False(t, isPairingTimeoutError(errors.New("x")))
}
