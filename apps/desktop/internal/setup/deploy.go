// 解析应用包路径、查询部署状态并通过管理员授权执行部署
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

const (
	// helperBinaryEnvName 是开发时覆盖 desk-link 服务程序来源的环境变量名。
	helperBinaryEnvName = "DESKLINK_HELPER_BINARY"

	// devVersion 是开发构建的版本号，部署时允许缺少 Sunshine。
	devVersion = "0.0.0-dev"

	// bundleNotInstalledMessage 是应用包不在"应用程序"目录时给用户的提示。
	bundleNotInstalledMessage = "请先把 DeskLink 拖进'应用程序'再打开"

	// maxOutputSummaryLength 是错误信息中保留的 osascript 输出最大字节数。
	maxOutputSummaryLength = 256

	// osascriptCancelCode 是 osascript 在用户取消授权时输出的错误码。
	osascriptCancelCode = "-128"
)

// ErrSunshineBundleMissing 表示非开发版本的应用包缺少 Sunshine.app，部署无法进行。
var ErrSunshineBundleMissing = errors.New("应用包缺少 Sunshine.app，请重新安装完整的 DeskLink")

// BundlePathResolver 解析当前应用包（*.app）的路径。
type BundlePathResolver interface {
	ResolveBundlePath() (string, error)
}

// ExecutableBundleResolver 从当前可执行文件向上查找 *.app 目录。
type ExecutableBundleResolver struct{}

// ResolveBundlePath 获取当前应用包路径，不在应用包内时返回 ErrBundleNotFound。
func (ExecutableBundleResolver) ResolveBundlePath() (string, error) {
	executablePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("读取当前可执行文件路径失败: %w", err)
	}

	bundlePath, isFound := findBundlePath(executablePath)
	if !isFound {
		return "", fmt.Errorf("可执行文件 %s 不在 .app 内: %w", executablePath, ErrBundleNotFound)
	}

	return bundlePath, nil
}

// findBundlePath 从路径向上查找以 .app 结尾的目录。
func findBundlePath(path string) (string, bool) {
	current := filepath.Clean(path)
	for {
		if strings.HasSuffix(current, ".app") {
			return current, true
		}

		parent := filepath.Dir(current)
		if parent == current {
			return "", false
		}

		current = parent
	}
}

// checkBundleInstalled 判断应用包是否位于磁盘映像或随机化路径中。
func checkBundleInstalled(bundlePath string) bool {
	if strings.HasPrefix(bundlePath, "/Volumes/") {
		return false
	}

	return !strings.Contains(bundlePath, "/AppTranslocation/")
}

// queryDeployStatus 先检查应用包位置，再查询后台服务状态。
func (service *Service) queryDeployStatus(ctx context.Context) (DeployStatusResponse, error) {
	if service.GOOS != "darwin" {
		return service.buildStatusResponse(DeployStateUnsupported, "", "当前系统不需要部署后台服务"), nil
	}

	bundlePath, err := service.BundlePathResolver.ResolveBundlePath()
	if err != nil && !errors.Is(err, ErrBundleNotFound) {
		return DeployStatusResponse{}, err
	}

	if err == nil && !checkBundleInstalled(bundlePath) {
		return service.buildStatusResponse(DeployStateBundleNotInstalled, "", bundleNotInstalledMessage), nil
	}

	expected := macdeploy.ExpectedService{Version: service.GetVersion()}
	if bundlePath != "" {
		helperSourcePath, resolveErr := resolveExistingHelperPath(bundlePath)
		if resolveErr != nil {
			return DeployStatusResponse{}, resolveErr
		}

		expected.HelperSourcePath = helperSourcePath
	}

	status, err := macdeploy.QueryStatus(ctx, service.Layout, service.Runner, expected)
	if err != nil {
		return DeployStatusResponse{}, fmt.Errorf("查询后台服务部署状态失败: %w", err)
	}

	response := service.buildStatusResponse(string(status.State), status.ServiceVersion, describeDeployState(status.State))
	if status.State == macdeploy.StateReady {
		response.IsServiceLoaded = true
		if service.GetRuntimeState != nil {
			runtimeState, stateErr := service.GetRuntimeState(ctx)
			if stateErr != nil || runtimeState != localapi.RuntimeRunning {
				response.State = DeployStateStopped
				response.Message = "后台服务已加载，尚未启动业务"
			}
		}
	}

	return response, nil
}

// runDeploy 执行管理员授权部署，成功后重新查询状态。
func (service *Service) runDeploy(ctx context.Context) (DeployStatusResponse, error) {
	if service.GOOS != "darwin" {
		return service.buildStatusResponse(DeployStateUnsupported, "", "当前系统不需要部署后台服务"), nil
	}

	if !service.deployLock.TryLock() {
		return DeployStatusResponse{}, ErrDeployInProgress
	}
	defer service.deployLock.Unlock()

	bundlePath, err := service.BundlePathResolver.ResolveBundlePath()
	if err != nil {
		return DeployStatusResponse{}, fmt.Errorf("无法部署后台服务: %w", err)
	}

	if !checkBundleInstalled(bundlePath) {
		return service.buildStatusResponse(DeployStateBundleNotInstalled, "", bundleNotInstalledMessage), nil
	}

	allowMissingSunshine := service.GetVersion() == devVersion

	if !allowMissingSunshine {
		err = checkSunshineBundle(bundlePath)
		if err != nil {
			return DeployStatusResponse{}, err
		}
	}

	helperPath := resolveHelperPath(bundlePath)
	script := buildDeployScript(helperPath, bundlePath, allowMissingSunshine)

	stdout, err := service.Runner.Run(ctx, "osascript", "-e", script)
	if err != nil {
		return DeployStatusResponse{}, classifyDeployError(stdout, err)
	}

	return service.queryDeployStatus(ctx)
}

// checkSunshineBundle 检查应用包内存在 Sunshine.app 目录，缺失时返回 ErrSunshineBundleMissing。
func checkSunshineBundle(bundlePath string) error {
	sunshineBundle := filepath.Join(bundlePath, filepath.FromSlash(macdeploy.SunshineBundleRelativePath))

	info, err := os.Stat(sunshineBundle)
	if err == nil && info.IsDir() {
		return nil
	}

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("检查 %s 失败: %w", sunshineBundle, err)
	}

	return fmt.Errorf("%s 不存在: %w", sunshineBundle, ErrSunshineBundleMissing)
}

// resolveHelperPath 获取 desk-link 服务程序的来源路径，环境变量优先。
func resolveHelperPath(bundlePath string) string {
	overridePath := os.Getenv(helperBinaryEnvName)
	if overridePath != "" {
		return overridePath
	}

	return filepath.Join(bundlePath, "Contents", "Resources", "desk-link")
}

// resolveExistingHelperPath 获取应用内服务程序路径，文件不存在时返回空路径以跳过内容比较。
func resolveExistingHelperPath(bundlePath string) (string, error) {
	helperPath := resolveHelperPath(bundlePath)

	_, err := os.Stat(helperPath)
	if err == nil {
		return helperPath, nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	return "", fmt.Errorf("检查应用内服务程序 %s 失败: %w", helperPath, err)
}

// buildDeployScript 组装以管理员权限运行 helper install 的 AppleScript。
func buildDeployScript(helperPath string, bundlePath string, allowMissingSunshine bool) string {
	var script strings.Builder
	script.WriteString(`do shell script (quoted form of "`)
	script.WriteString(escapeAppleScriptString(helperPath))
	script.WriteString(`") & " install --app-bundle " & (quoted form of "`)
	script.WriteString(escapeAppleScriptString(bundlePath))
	script.WriteString(`")`)

	if allowMissingSunshine {
		script.WriteString(` & " --allow-missing-sunshine"`)
	}

	script.WriteString(" with administrator privileges")

	return script.String()
}

// escapeAppleScriptString 按 AppleScript 字符串规则转义反斜杠、双引号与控制字符。
func escapeAppleScriptString(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
	)

	return replacer.Replace(value)
}

// classifyDeployError 把 osascript 失败转换为取消错误或带输出摘要的包装错误。
func classifyDeployError(stdout []byte, err error) error {
	if strings.Contains(err.Error(), osascriptCancelCode) || strings.Contains(string(stdout), osascriptCancelCode) {
		return ErrDeployCanceled
	}

	outputSummary := strings.TrimSpace(string(stdout))
	if len(outputSummary) > maxOutputSummaryLength {
		outputSummary = strings.ToValidUTF8(outputSummary[:maxOutputSummaryLength], "")
	}

	return fmt.Errorf("管理员授权部署失败，输出摘要 %q: %w", outputSummary, err)
}

// describeDeployState 获取部署状态对应的用户提示。
func describeDeployState(state macdeploy.DeployState) string {
	switch state {
	case macdeploy.StateNotDeployed:
		return "后台服务尚未部署"
	case macdeploy.StateOutdated:
		return "后台服务需要更新"
	case macdeploy.StateStopped:
		return "后台服务已部署但没有运行"
	case macdeploy.StateReady:
		return "后台服务运行正常"
	default:
		return "当前系统不需要部署后台服务"
	}
}

// buildStatusResponse 组装部署状态响应，应用版本取当前版本号。
func (service *Service) buildStatusResponse(state string, serviceVersion string, message string) DeployStatusResponse {
	return DeployStatusResponse{
		State:          state,
		AppVersion:     service.GetVersion(),
		ServiceVersion: serviceVersion,
		Message:        message,
	}
}
