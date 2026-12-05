// 无界面的控制端连接命令，用于两台真机上验证自动配对与串流
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// dataDirEnv 与 host-service 的数据目录环境变量同名，用来定位 local-api.json。
const dataDirEnv = "DESKLINK_DATA_DIR"

func main() {
	os.Exit(run())
}

// run 解析参数并执行连接或忘记配对，返回进程退出码。
func run() int {
	deviceID := flag.String("device", "", "对端设备 ID")
	discoveryPath := flag.String("discovery", "", "local-api.json 路径，默认按服务数据目录规则拼接")
	isForget := flag.Bool("forget", false, "删除该设备的配对记录后退出")
	flag.Parse()

	if *deviceID == "" {
		fmt.Fprintln(os.Stderr, "缺少参数 -device")

		return 2
	}

	path := *discoveryPath

	if path == "" {
		dataDir, err := getDataDir()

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

	return connectDevice(ctx, client, *deviceID)
}

// connectDevice 发起连接，逐行打印进度，收到退出信号时终止 Moonlight 并清理会话。
func connectDevice(ctx context.Context, client desklinkv1connect.ConnectionServiceClient, deviceID string) int {
	options, err := moonlight.Locate()

	if err != nil {
		fmt.Fprintln(os.Stderr, "定位 Moonlight 失败:", err)

		return 1
	}

	launcher := moonlight.NewLauncher(options)
	deskConnector := connector.New(client, connector.NewMoonlightRunner(launcher))

	active, err := deskConnector.Connect(ctx, deviceID, func(stage connector.Stage) {
		fmt.Printf("[%d/4] %s\n", int(stage)+1, stage)
	})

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

// getDataDir 返回 host-service 的数据目录，规则与 daemon.getDataDir 一致。
func getDataDir() (string, error) {
	if override := os.Getenv(dataDirEnv); override != "" {
		return override, nil
	}

	switch runtime.GOOS {
	case "windows":
		programData := os.Getenv("ProgramData")

		if programData == "" {
			return "", errors.New("环境变量 ProgramData 为空")
		}

		return filepath.Join(programData, "DeskLink"), nil
	case "darwin":
		return "/Library/Application Support/DeskLink", nil
	default:
		configDir, err := os.UserConfigDir()

		if err != nil {
			return "", err
		}

		return filepath.Join(configDir, "DeskLink"), nil
	}
}
