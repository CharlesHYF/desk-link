// Windows 真实实现的系统入口、COM 初始化、系统目录查询与文件权限操作
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package winsys

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// profileListRegistryPath 是 HKLM 下枚举本地用户配置目录的注册表路径。
	profileListRegistryPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`
	// profileImagePathValue 是 ProfileList 子键里保存用户配置目录的值名。
	profileImagePathValue = "ProfileImagePath"
	// secureDataDirSDDL 授予 SYSTEM 与管理员完全控制，Users 只读根目录下的文件，并禁止继承上级目录权限。
	secureDataDirSDDL = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;;0x1200a9;;;BU)(A;OINP;FR;;;BU)"
	// dataDirPermission 是创建数据目录时的基础权限位，Windows 上实际访问控制由 DACL 决定。
	dataDirPermission = 0o700
	// comFalseCode 是 CoInitializeEx 的 S_FALSE，表示线程已初始化过 COM，仍需配对调用 CoUninitialize。
	comFalseCode = 0x1
	// comChangedModeCode 是 RPC_E_CHANGED_MODE，表示线程已用其他模型初始化 COM，可直接使用且不能反初始化。
	comChangedModeCode = 0x80010106
)

// systemInfo 通过 Win32 API 与注册表查询系统信息。
type systemInfo struct{}

// knownFolderLookup 描述一个待查询的系统已知目录及其写入位置。
type knownFolderLookup struct {
	name     string
	folderID *windows.KNOWNFOLDERID
	target   *string
}

// fileController 通过 Win32 API 处理需要系统权限的文件操作。
type fileController struct{}

// NewSystem 返回 Windows 真实实现。
func NewSystem() (System, error) {
	return System{
		Services:  newServiceController(),
		Firewall:  newFirewallController(),
		Registry:  newRegistryController(),
		Shortcuts: newShortcutController(),
		Processes: newProcessController(),
		Info:      systemInfo{},
		Files:     fileController{},
	}, nil
}

// isPlatformFileInUse 识别共享冲突、锁冲突，以及文件操作返回的拒绝访问。
func isPlatformFileInUse(err error) bool {
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return true
	}

	return errors.Is(err, windows.ERROR_ACCESS_DENIED) && isPathError(err)
}

// isPathError 判断错误链中是否有文件系统路径错误，用于区分文件操作失败与其他拒绝访问。
func isPathError(err error) bool {
	var pathError *fs.PathError

	return errors.As(err, &pathError)
}

// withCOM 在锁定的系统线程上初始化 COM 单线程套间并执行操作，结束后反初始化。
func withCOM(action func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	shouldUninitialize := true

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oleError *ole.OleError

		if !errors.As(err, &oleError) {
			return fmt.Errorf("初始化 COM 失败: %w", err)
		}

		switch uint32(oleError.Code()) {
		case comFalseCode:
		case comChangedModeCode:
			shouldUninitialize = false
		default:
			return fmt.Errorf("初始化 COM 失败: %w", err)
		}
	}

	if shouldUninitialize {
		defer ole.CoUninitialize()
	}

	return action()
}

// mapAccessDenied 把拒绝访问的系统错误同时包装为 ErrAccessDenied，其余错误原样返回。
func mapAccessDenied(err error) error {
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("%w: %w", ErrAccessDenied, err)
	}

	return err
}

// Folders 通过 SHGetKnownFolderPath 获取系统已知目录。
func (systemInfo) Folders() (Folders, error) {
	var folders Folders

	lookups := []knownFolderLookup{
		{name: "Program Files", folderID: windows.FOLDERID_ProgramFiles, target: &folders.ProgramFiles},
		{name: "ProgramData", folderID: windows.FOLDERID_ProgramData, target: &folders.ProgramData},
		{name: "公共开始菜单程序", folderID: windows.FOLDERID_CommonPrograms, target: &folders.CommonPrograms},
		{name: "公共桌面", folderID: windows.FOLDERID_PublicDesktop, target: &folders.CommonDesktop},
	}

	for _, lookup := range lookups {
		folderPath, err := windows.KnownFolderPath(lookup.folderID, windows.KF_FLAG_DEFAULT)
		if err != nil {
			return Folders{}, fmt.Errorf("获取%s目录失败: %w", lookup.name, err)
		}

		*lookup.target = folderPath
	}

	folders.Temp = os.TempDir()

	return folders, nil
}

// FreeBytes 通过 GetDiskFreeSpaceEx 获取可用字节数，path 不存在时向上查找已存在的目录。
func (systemInfo) FreeBytes(path string) (uint64, error) {
	existingPath := findExistingPath(path)

	pathPointer, err := windows.UTF16PtrFromString(existingPath)
	if err != nil {
		return 0, fmt.Errorf("转换路径 %s 失败: %w", existingPath, err)
	}

	var freeBytesAvailable uint64
	var totalBytes uint64
	var totalFreeBytes uint64

	if err := windows.GetDiskFreeSpaceEx(pathPointer, &freeBytesAvailable, &totalBytes, &totalFreeBytes); err != nil {
		return 0, fmt.Errorf("查询 %s 的可用空间失败: %w", existingPath, err)
	}

	return freeBytesAvailable, nil
}

// findExistingPath 返回 path 或其最近的已存在上级目录，到达根目录仍不存在时返回根目录。
func findExistingPath(path string) string {
	currentPath := filepath.Clean(path)

	for {
		if _, err := os.Stat(currentPath); err == nil {
			return currentPath
		}

		parentPath := filepath.Dir(currentPath)

		if parentPath == currentPath {
			return currentPath
		}

		currentPath = parentPath
	}
}

// UserAppDataDirs 从 ProfileList 枚举本地用户配置目录，只返回已存在的 AppData\Roaming\DeskLink 与 AppData\Local\DeskLink。
func (systemInfo) UserAppDataDirs() ([]string, error) {
	profilePaths, err := listUserProfilePaths()
	if err != nil {
		return nil, err
	}

	return BuildUserAppDataDirs(profilePaths, isExistingDir), nil
}

// UserWebViewDataDirs 从 ProfileList 枚举本地用户配置目录，返回 AppData\Roaming 下 DeskLink 程序的 WebView2 用户数据目录。
func (systemInfo) UserWebViewDataDirs() ([]string, error) {
	profilePaths, err := listUserProfilePaths()
	if err != nil {
		return nil, err
	}

	return BuildUserWebViewDataDirs(profilePaths, listSubdirNames), nil
}

// listUserProfilePaths 从 ProfileList 读取本地与域用户、微软账户用户的配置目录，读取失败的用户跳过。
func listUserProfilePaths() ([]string, error) {
	profileList, err := registry.OpenKey(registry.LOCAL_MACHINE, profileListRegistryPath, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
	if err != nil {
		return nil, fmt.Errorf("打开用户配置列表失败: %w", err)
	}
	defer profileList.Close()

	sids, err := profileList.ReadSubKeyNames(-1)
	if err != nil {
		return nil, fmt.Errorf("枚举用户配置列表失败: %w", err)
	}

	profilePaths := []string{}

	for _, sid := range sids {
		if !isUserProfileSID(sid) {
			continue
		}

		profilePath, err := readProfileImagePath(sid)
		if err != nil || profilePath == "" {
			continue
		}

		profilePaths = append(profilePaths, profilePath)
	}

	return profilePaths, nil
}

// isExistingDir 判断路径是否存在且是目录。
func isExistingDir(path string) bool {
	stat, err := os.Stat(path)

	return err == nil && stat.IsDir()
}

// readProfileImagePath 读取指定 SID 的用户配置目录并展开环境变量。
func readProfileImagePath(sid string) (string, error) {
	profileKey, err := registry.OpenKey(registry.LOCAL_MACHINE, profileListRegistryPath+`\`+sid, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", err
	}
	defer profileKey.Close()

	rawPath, _, err := profileKey.GetStringValue(profileImagePathValue)
	if err != nil {
		return "", err
	}

	return registry.ExpandString(rawPath)
}

// ScheduleDeleteOnReboot 通过 MoveFileEx 的重启延迟删除标志登记路径。
func (fileController) ScheduleDeleteOnReboot(path string) error {
	pathPointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("转换路径 %s 失败: %w", path, err)
	}

	if err := windows.MoveFileEx(pathPointer, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT); err != nil {
		return fmt.Errorf("登记 %s 重启后删除失败: %w", path, mapAccessDenied(err))
	}

	return nil
}

// SecureDataDir 创建目录并写入保护型 DACL，Users 只能读根目录下的文件，子目录仍只限 SYSTEM 与管理员。
func (fileController) SecureDataDir(path string) error {
	if err := os.MkdirAll(path, dataDirPermission); err != nil {
		return fmt.Errorf("创建数据目录 %s 失败: %w", path, err)
	}

	securityDescriptor, err := windows.SecurityDescriptorFromString(secureDataDirSDDL)
	if err != nil {
		return fmt.Errorf("解析数据目录权限描述失败: %w", err)
	}

	dacl, _, err := securityDescriptor.DACL()
	if err != nil {
		return fmt.Errorf("读取数据目录权限列表失败: %w", err)
	}

	securityInformation := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)

	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, securityInformation, nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("设置数据目录 %s 权限失败: %w", path, mapAccessDenied(err))
	}

	return nil
}
