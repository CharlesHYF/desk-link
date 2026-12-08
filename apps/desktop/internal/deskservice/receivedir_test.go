// DeskService 接收目录读取、选择与启动时默认目录设置的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// startWatchAndWaitFirstMessage 启动 DeskService 并推送一条节点状态，等待启动时的接收目录检查完成。
func startWatchAndWaitFirstMessage(t *testing.T, fix *fixture) {
	t.Helper()

	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING})
	fix.emitter.waitForCount(t, EventNodeState, 1)
}

func TestServiceStartupSetsDefaultReceiveDirectoryWhenEmpty(t *testing.T) {
	fix := newFixture(t)

	startWatchAndWaitFirstMessage(t, fix)

	expected := filepath.Join(fix.homeDir, "Downloads", "DeskLink")

	assert.Equal(t, []string{expected}, fix.transfer.getSavedDirectories())

	info, err := os.Stat(expected)

	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestServiceStartupSkipsSettingWhenDefaultDirectoryCannotBeCreated(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, os.WriteFile(filepath.Join(fix.homeDir, "Downloads"), []byte("file"), 0o600))

	startWatchAndWaitFirstMessage(t, fix)

	assert.Empty(t, fix.transfer.getSavedDirectories())
}

func TestDownloadsDirResolverFallsBackToHomeDownloads(t *testing.T) {
	unsupported := func() (string, error) { return "", errors.New("不支持") }
	resolver := newDownloadsDirResolver(unsupported, func() (string, error) { return "/home/test", nil })

	downloads, err := resolver()

	require.NoError(t, err)
	assert.Equal(t, filepath.Join("/home/test", "Downloads"), downloads)

	failing := newDownloadsDirResolver(unsupported, func() (string, error) { return "", errors.New("没有主目录") })

	_, err = failing()

	assert.Error(t, err)
}

func TestDownloadsDirResolverPrefersKnownFolder(t *testing.T) {
	moved := filepath.Join("D:", "Moved", "Downloads")
	resolver := newDownloadsDirResolver(
		func() (string, error) { return moved, nil },
		func() (string, error) { return "", errors.New("不应读取主目录") },
	)

	downloads, err := resolver()

	require.NoError(t, err)
	assert.Equal(t, moved, downloads)
}

func TestServiceStartupKeepsExistingReceiveDirectory(t *testing.T) {
	fix := newFixture(t)

	fix.transfer.receiveDirectory = "/data/incoming"

	startWatchAndWaitFirstMessage(t, fix)

	assert.Empty(t, fix.transfer.getSavedDirectories())
}

func TestServiceStartupToleratesReceiveDirectoryErrors(t *testing.T) {
	testCases := []struct {
		name  string
		adapt func(fix *fixture)
	}{
		{
			name: "读取接收目录失败",
			adapt: func(fix *fixture) {
				fix.transfer.getDirectoryErr = connect.NewError(connect.CodeInternal, errors.New("读取失败"))
			},
		},
		{
			name: "设置接收目录失败",
			adapt: func(fix *fixture) {
				fix.transfer.setDirectoryErr = connect.NewError(connect.CodeInvalidArgument, errors.New("路径不可写"))
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fix := newFixture(t)

			testCase.adapt(fix)
			startWatchAndWaitFirstMessage(t, fix)

			assert.Empty(t, fix.transfer.getSavedDirectories())
		})
	}
}

func TestServiceStartupSkipsReceiveDirectoryWithoutHomeDir(t *testing.T) {
	fix := newFixtureWithOptions(t, func(options *Options) {
		options.ResolveDownloadsDir = func() (string, error) { return "", errors.New("没有主目录") }
	})

	startWatchAndWaitFirstMessage(t, fix)

	assert.Empty(t, fix.transfer.getSavedDirectories())
}

func TestGetReceiveDirectoryReturnsServiceValue(t *testing.T) {
	fix := newFixture(t)

	directory, err := fix.service.GetReceiveDirectory()

	require.NoError(t, err)
	assert.Equal(t, "", directory)

	fix.transfer.receiveDirectory = "/data/incoming"

	directory, err = fix.service.GetReceiveDirectory()

	require.NoError(t, err)
	assert.Equal(t, "/data/incoming", directory)
}

func TestGetReceiveDirectoryReturnsUnavailableWithoutService(t *testing.T) {
	fix := newFixture(t)

	fix.discoveryError = errors.New("发现文件不存在")

	_, err := fix.service.GetReceiveDirectory()

	assert.ErrorIs(t, err, ErrServiceUnavailable)
}

func TestPickReceiveDirectorySavesSelection(t *testing.T) {
	fix := newFixture(t)

	fix.dialogs.directory = "/data/new-folder"

	directory, err := fix.service.PickReceiveDirectory()

	require.NoError(t, err)
	assert.Equal(t, "/data/new-folder", directory)
	assert.Equal(t, []string{"/data/new-folder"}, fix.transfer.getSavedDirectories())
}

func TestPickReceiveDirectoryKeepsCurrentWhenCancelled(t *testing.T) {
	fix := newFixture(t)

	fix.transfer.receiveDirectory = "/data/incoming"

	directory, err := fix.service.PickReceiveDirectory()

	require.NoError(t, err)
	assert.Equal(t, "/data/incoming", directory)
	assert.Empty(t, fix.transfer.getSavedDirectories())
}

func TestPickReceiveDirectoryKeepsCurrentWhenWindowsDialogCancelled(t *testing.T) {
	fix := newFixture(t)

	fix.transfer.receiveDirectory = "/data/incoming"
	fix.dialogs.err = errors.New("cancelled by user")

	directory, err := fix.service.PickReceiveDirectory()

	require.NoError(t, err)
	assert.Equal(t, "/data/incoming", directory)
	assert.Empty(t, fix.transfer.getSavedDirectories())
}

func TestPickReceiveDirectoryReportsErrors(t *testing.T) {
	fix := newFixture(t)

	fix.dialogs.directory = "/data/readonly"
	fix.transfer.setDirectoryErr = connect.NewError(connect.CodeInvalidArgument, errors.New("路径不可写"))

	_, err := fix.service.PickReceiveDirectory()

	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	fix.dialogs.err = errors.New("对话框崩溃")

	_, dialogErr := fix.service.PickReceiveDirectory()

	assert.ErrorContains(t, dialogErr, "对话框崩溃")

	noDialogs := newFixtureWithOptions(t, func(options *Options) {
		options.Dialogs = nil
	})

	_, noDialogsErr := noDialogs.service.PickReceiveDirectory()

	assert.ErrorIs(t, noDialogsErr, errNoDialogs)
}
