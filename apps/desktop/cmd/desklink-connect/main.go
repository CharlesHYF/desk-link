// 无界面的控制端连接命令，用于两台真机上验证自动配对与串流
// 创建日期：2026-12-05
// 修改日期：2026-12-08

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

func main() {
	os.Exit(run())
}

// run 解析参数并执行连接或忘记配对，返回进程退出码。
func run() int {
	deviceID := flag.String("device", "", "对端设备 ID")
	discoveryPath := flag.String("discovery", "", "local-api.json 路径，默认按服务数据目录规则拼接")
	isForget := flag.Bool("forget", false, "删除该设备的配对记录后退出")
	preset := flag.String("preset", string(quality.PresetBalanced), "画质档位：hd、balanced、smooth")
	displayID := flag.String("display", "", "开始串流的被控端显示器编号，默认主屏")
	flag.Parse()

	if *deviceID == "" {
		fmt.Fprintln(os.Stderr, "缺少参数 -device")

		return 2
	}

	path := *discoveryPath

	if path == "" {
		dataDir, err := deskservice.GetDataDir()

		if err != nil {
			fmt.Fprintln(os.Stderr, "解析数据目录失败:", err)

			return 1
		}

		path = filepath.Join(dataDir, localapi.DiscoveryFileName)
	}

	discovery, err := localapi.ReadDiscovery(path)

	if err != nil {
		fmt.Fprintln(os.Stderr, "读取本地接口发现文件失败:", err)

		return 1
	}

	client := localapi.NewConnectionClient(nil, discovery)
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if *isForget {
		_, err := client.ForgetPairing(ctx, connect.NewRequest(&desklinkv1.ForgetPairingRequest{DeviceId: *deviceID}))

		if err != nil {
			fmt.Fprintln(os.Stderr, "忘记配对失败:", err)

			return 1
		}

		fmt.Println("已删除配对记录")

		return 0
	}

	if !streaming.IsSupportedPreset(*preset) {
		fmt.Fprintf(os.Stderr, "不支持的档位: %s，可选 hd、balanced、smooth\n", *preset)

		return 2
	}

	linkClient := localapi.NewClient(nil, discovery)

	return connectDevice(ctx, client, linkClient, connectRequest{
		deviceID:  *deviceID,
		displayID: *displayID,
		preset:    quality.Preset(*preset),
	})
}

// connectRequest 是一次连接的入参。
type connectRequest struct {
	deviceID  string
	displayID string
	preset    quality.Preset
}

// printEmitter 把画质事件打印到标准输出，代替界面。
type printEmitter struct{}

// Emit 打印事件名与 JSON payload。
func (emitter printEmitter) Emit(name string, data ...any) bool {
	encoded, err := json.Marshal(data)

	if err != nil {
		fmt.Printf("[事件] %s\n", name)

		return true
	}

	fmt.Printf("[事件] %s %s\n", name, encoded)

	return true
}

// connectDevice 算出生效画质后发起连接，逐行打印进度，收到退出信号时终止 Moonlight 并清理会话。
// 连接期间每 2 秒读取链路，直连变中继时自动降为流畅档重新串流。
func connectDevice(ctx context.Context, client desklinkv1connect.ConnectionServiceClient, linkClient desklinkv1connect.LocalServiceClient, request connectRequest) int {
	deviceID := request.deviceID
	options, err := moonlight.Locate()

	if err != nil {
		fmt.Fprintln(os.Stderr, "定位 Moonlight 失败:", err)

		return 1
	}

	resolver := streaming.NewResolver(func() (streaming.Clients, error) {
		return streaming.Clients{Peer: streaming.NewPeerClient(client), Links: linkClient}, nil
	}, nil)

	resolved, isRelay, err := resolver.ResolveForConnect(ctx, deviceID, request.displayID, request.preset, slog.Default())

	if err != nil {
		fmt.Fprintln(os.Stderr, "计算画质失败:", err)

		return 1
	}

	selection := resolved.Options.Selection
	displayID := streaming.BuildConnectDisplayID(request.displayID, resolved.Options)

	printSelection(selection, isRelay, resolved.Options.Adjustments)

	launcher := moonlight.NewLauncher(options)
	deskConnector := connector.New(client, connector.NewMoonlightRunner(launcher))

	active, err := deskConnector.Connect(ctx, deviceID, "", func(stage connector.Stage) {
		fmt.Printf("[%d/4] %s\n", int(stage)+1, stage)
	}, connector.WithQuality(selection, displayID))

	if err != nil {
		var connectError *connector.ConnectError

		if errors.As(err, &connectError) {
			fmt.Fprintf(os.Stderr, "失败（%s）：%s\n", connectError.Stage, connectError.Message)
			fmt.Fprintln(os.Stderr, "详情:", connectError.Cause)
		} else {
			fmt.Fprintln(os.Stderr, "连接失败:", err)
		}

		return 1
	}

	fmt.Printf("已连接 %s，按 Ctrl+C 结束\n", active.DeviceName())

	watchCtx, stopWatching := context.WithCancel(ctx)
	defer stopWatching()

	monitor := streaming.NewRelayMonitor(streaming.RelayOptions{
		Resolver: resolver,
		Sessions: streaming.NewSessionRegistry(),
		Emitter:  printEmitter{},
	})

	go monitor.Watch(watchCtx, streaming.WatchParams{
		DeviceID:  deviceID,
		Session:   active,
		DisplayID: displayID,
		Selection: selection,
		Requested: quality.Selection{Preset: request.preset},
		IsRelay:   isRelay,
	})

	exited := make(chan error, 1)

	go func() {
		exited <- active.Wait()
	}()

	select {
	case err := <-exited:
		if err != nil {
			fmt.Fprintln(os.Stderr, "Moonlight 退出:", err)

			return 1
		}

		fmt.Println("Moonlight 已退出，会话已清理")
	case <-ctx.Done():
		if err := active.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "结束连接失败:", err)

			return 1
		}

		fmt.Println("已结束连接，会话已清理")
	}

	return 0
}

// printSelection 打印生效的画质参数，中继时说明已使用流畅档，并列出被调整的项。
func printSelection(selection quality.Selection, isRelay bool, adjustments []string) {
	if isRelay {
		fmt.Println("当前为中继连接，画质使用流畅档")
	}

	fmt.Printf(
		"画质：%s %dx%d %d fps %.1f Mbps 编码 %s HDR %t\n",
		selection.Preset,
		selection.Resolution.Width,
		selection.Resolution.Height,
		selection.FPS,
		selection.BitrateMbps,
		selection.Codec,
		selection.IsHDR,
	)

	for _, adjustment := range adjustments {
		fmt.Println("画质调整：" + adjustment)
	}
}
