// 压测用的接口服务进程，仅在设置 DESKLINK_STRESS_DIR 时运行
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package daemon

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/filerecv"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	"github.com/stretchr/testify/require"
)

// defaultStressSeconds 是压测服务默认运行的秒数。
const defaultStressSeconds = 120

// stressNode 让假节点的 tailnet 监听落在指定的回环地址，供 k6 访问。
type stressNode struct {
	*fakeServiceNode
	listenAddress string
}

func (node *stressNode) Listen(network string, _ string) (net.Listener, error) {
	return net.Listen(network, node.listenAddress)
}

func TestStressServer(t *testing.T) {
	stressDir := os.Getenv("DESKLINK_STRESS_DIR")

	if stressDir == "" {
		t.Skip("未设置 DESKLINK_STRESS_DIR，跳过压测服务")
	}

	remoteAddress := os.Getenv("DESKLINK_STRESS_REMOTE_ADDR")
	require.NotEmpty(t, remoteAddress, "需要设置 DESKLINK_STRESS_REMOTE_ADDR")

	seconds := defaultStressSeconds

	if raw := os.Getenv("DESKLINK_STRESS_SECONDS"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		require.NoError(t, err)

		seconds = parsed
	}

	node := &stressNode{
		fakeServiceNode: &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()},
		listenAddress:   remoteAddress,
	}
	discoveryPath := filepath.Join(stressDir, localapi.DiscoveryFileName)
	options := newServiceOptions(node.fakeServiceNode, discoveryPath, ":0")
	options.ConnectionStatePath = filepath.Join(stressDir, "connections.json")

	if os.Getenv("DESKLINK_STRESS_SUNSHINE_RUNTIME_LOG") == "1" {
		require.Equal(t, "darwin", runtime.GOOS)
		user := macdeploy.ConsoleUser{UID: uint32(os.Geteuid()), GID: uint32(os.Getegid())}
		require.True(t, user.IsValid())

		options.SunshineConfigDir = filepath.Join(stressDir, "sunshine")
		options.SunshineRuntimeUser = &user
		runtimeDir := filepath.Join(options.SunshineConfigDir, "runtime")
		require.NoError(t, os.MkdirAll(runtimeDir, 0o700))
		serviceLog := filepath.Join(stressDir, "logs", "desk-link-stress-1.log")
		require.NoError(t, os.Rename(serviceLog, filepath.Join(runtimeDir, "sunshine.log")))
	}

	require.NoError(t, filerecv.NewDirectoryStore(getReceiveDirectoryPath(options)).Set(filepath.Join(stressDir, "received")))

	options.NewTailnetNode = func(_ tailnet.Config) (TailnetNode, error) { return node, nil }

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	require.NoError(t, Run(ctx, logger, options))
}
