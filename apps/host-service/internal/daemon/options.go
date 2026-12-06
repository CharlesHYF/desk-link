// 解析 desk-link 服务的数据目录、设备名等默认运行配置
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// DataDirEnv 是覆盖服务数据目录的环境变量，开发时用来避开系统目录的写权限。
const DataDirEnv = "DESKLINK_DATA_DIR"

// HostnameEnv 是覆盖 tailnet 设备名的环境变量，为空时使用电脑名。
const HostnameEnv = "DESKLINK_HOSTNAME"

// SunshineBinaryEnv 是指定 Sunshine 可执行文件绝对路径的环境变量，为空时不启动 Sunshine。
const SunshineBinaryEnv = "DESKLINK_SUNSHINE_BIN"

// macOSLocalAPIGroup 是 macOS 上发现文件的属组，管理员用户运行的桌面应用凭它读取令牌。
const macOSLocalAPIGroup = "admin"

// macOSLocalAPIFileMode 是 macOS 上发现文件的权限，所有者读写、属组只读。
const macOSLocalAPIFileMode = 0o640

// tailnetDirName 是数据目录下保存 tsnet 状态的子目录名。
const tailnetDirName = "tailnet"

// sunshineDirName 是数据目录下保存 Sunshine 独立配置的子目录名。
const sunshineDirName = "sunshine"

// connectionStateFileName 是数据目录下保存控制端设备记录的文件名。
const connectionStateFileName = "connections.json"

// DefaultOptions 按当前系统解析默认运行配置。
func DefaultOptions() (Options, error) {
	dataDir, err := getDataDir()

	if err != nil {
		return Options{}, fmt.Errorf("解析数据目录失败: %w", err)
	}

	hostname := os.Getenv(HostnameEnv)

	if hostname == "" {
		hostname, err = os.Hostname()

		if err != nil {
			return Options{}, fmt.Errorf("读取电脑名失败: %w", err)
		}
	}

	return Options{
		LocalAPIAccess: getLocalAPIAccess(),
		TailnetConfig: tailnet.Config{
			Hostname: hostname,
			StateDir: filepath.Join(dataDir, tailnetDirName),
		},
		RemoteAPIAddress:      fmt.Sprintf(":%d", ports.RemoteAPIPort),
		LocalAPIDiscoveryPath: filepath.Join(dataDir, localapi.DiscoveryFileName),
		RemoteSettingsPath:    filepath.Join(dataDir, hostinfo.SettingsFileName),
		SunshineBinaryPath:    os.Getenv(SunshineBinaryEnv),
		SunshineConfigDir:     filepath.Join(dataDir, sunshineDirName),
		ConnectionStatePath:   filepath.Join(dataDir, connectionStateFileName),

		ConnectCodeSettingsPath: filepath.Join(dataDir, connectcode.SettingsFileName),
	}, nil
}

// getLocalAPIAccess 返回发现文件的权限与属组：只有 macOS 系统数据目录需要开放给 admin 组，覆盖数据目录时说明在开发环境，保持只有所有者可读。
func getLocalAPIAccess() localapi.DiscoveryAccess {
	if runtime.GOOS != "darwin" || os.Getenv(DataDirEnv) != "" {
		return localapi.DiscoveryAccess{}
	}

	return localapi.DiscoveryAccess{
		Mode:      macOSLocalAPIFileMode,
		GroupName: macOSLocalAPIGroup,
	}
}

// getDataDir 返回服务数据目录：优先环境变量，其次 Windows 的 ProgramData、macOS 的系统 Application Support，其他系统用用户配置目录。
func getDataDir() (string, error) {
	if override := os.Getenv(DataDirEnv); override != "" {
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
