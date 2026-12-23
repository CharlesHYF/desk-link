// 启动 Moonlight 串流前检查被控端在线、本机已配对、目标应用存在且没有其他应用在运行
// 创建日期：2026-12-12
// 修改日期：2026-12-13

package moonlight

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrStreamUnavailable 表示串流前预检没有通过，Moonlight 没有启动。
var ErrStreamUnavailable = errors.New("被控端暂时无法串流")

// messageHostUnreachable 是被控端 Sunshine 没有响应时的界面文案。
const messageHostUnreachable = "对方电脑的画面服务没有响应，请确认对方 DeskLink 正在运行后重试"

// messageNotPaired 是本机 Moonlight 没有被控端承认的配对时的界面文案。
const messageNotPaired = "本机与对方电脑的配对已失效，请重新连接以自动配对"

// hostStatusResponse 是 HTTPS serverinfo 中预检用到的字段，currentgame 为 0 表示没有应用在运行。
type hostStatusResponse struct {
	PairStatus  string `xml:"PairStatus"`
	CurrentGame string `xml:"currentgame"`
}

// hostAppListResponse 是 HTTPS applist 的应用列表。
type hostAppListResponse struct {
	Apps []hostApp `xml:"App"`
}

// hostApp 是被控端 Sunshine 可串流的一个应用。
type hostApp struct {
	Title string `xml:"AppTitle"`
	ID    string `xml:"ID"`
}

// CheckStreamReady 在启动 Moonlight 串流前检查 Moonlight 自己会检查并在失败时弹出对话框的条件，不通过时返回 *StreamFailure。
// 先检查本机配置目录与 Moonlight 可执行文件，再依次检查被控端在线、配对被控端承认、appName 存在、被控端没有运行 appName 以外的应用。
func (launcher *Launcher) CheckStreamReady(ctx context.Context, address string, appName string) error {
	if err := launcher.EnsureConfigDir(); err != nil {
		return err
	}

	// 本机缺少 Moonlight 时按画面组件启动失败提示重新安装，不去访问被控端。
	if _, err := exec.LookPath(launcher.options.BinaryPath); err != nil {
		return fmt.Errorf("查找 Moonlight 可执行文件失败: %w: %w", ErrStreamLaunchFailed, err)
	}

	serverUUID, err := queryServerUUID(ctx, address)

	if err != nil {
		return newStreamUnavailable(messageHostUnreachable, err)
	}

	identity, err := launcher.readPairingIdentity(serverUUID)

	if err != nil {
		return newStreamUnavailable(messageNotPaired, err)
	}

	statusBody, err := requestWithPairing(ctx, address, identity, "/serverinfo", "")

	if err != nil {
		return buildRequestFailure(err)
	}

	var status hostStatusResponse

	if err := xml.Unmarshal(statusBody, &status); err != nil {
		return newStreamUnavailable(messageHostUnreachable, fmt.Errorf("解析被控端 serverinfo 失败: %w", err))
	}

	if strings.TrimSpace(status.PairStatus) != "1" {
		return newStreamUnavailable(messageNotPaired, fmt.Errorf("%w: PairStatus=%s", errPairingRejected, strings.TrimSpace(status.PairStatus)))
	}

	appListBody, err := requestWithPairing(ctx, address, identity, "/applist", "")

	if err != nil {
		return buildRequestFailure(err)
	}

	var appList hostAppListResponse

	if err := xml.Unmarshal(appListBody, &appList); err != nil {
		return newStreamUnavailable(messageHostUnreachable, fmt.Errorf("解析被控端 applist 失败: %w", err))
	}

	return validateRunningApp(appList.Apps, appName, strings.TrimSpace(status.CurrentGame))
}

// validateRunningApp 检查 appName 在被控端应用列表中，且被控端当前没有运行其他应用；Moonlight 按名称查找时忽略大小写。
func validateRunningApp(apps []hostApp, appName string, currentGameID string) error {
	var targetApp *hostApp

	for index := range apps {
		if strings.EqualFold(strings.TrimSpace(apps[index].Title), appName) {
			targetApp = &apps[index]

			break
		}
	}

	if targetApp == nil {
		return newStreamUnavailable("对方电脑没有可串流的应用 "+appName+"，请重新安装对方电脑上的 DeskLink", fmt.Errorf("applist 中没有 %s", appName))
	}

	if currentGameID == "" || currentGameID == "0" || currentGameID == strings.TrimSpace(targetApp.ID) {
		return nil
	}

	runningName := "其他应用"

	for _, app := range apps {
		if strings.TrimSpace(app.ID) == currentGameID {
			runningName = "应用 " + strings.TrimSpace(app.Title)

			break
		}
	}

	return newStreamUnavailable("对方电脑正在串流"+runningName+"，请在对方电脑上结束后重试", fmt.Errorf("被控端 currentgame=%s", currentGameID))
}

// buildRequestFailure 把 HTTPS 请求错误转换为预检失败，被控端拒绝配对时提示重新配对，其余按没有响应处理。
func buildRequestFailure(err error) *StreamFailure {
	if errors.Is(err, errPairingRejected) {
		return newStreamUnavailable(messageNotPaired, err)
	}

	return newStreamUnavailable(messageHostUnreachable, err)
}

// newStreamUnavailable 创建预检失败，cause 只写入诊断详情。
func newStreamUnavailable(message string, cause error) *StreamFailure {
	return &StreamFailure{
		kind:    ErrStreamUnavailable,
		Message: message,
		Detail:  cause.Error(),
	}
}
