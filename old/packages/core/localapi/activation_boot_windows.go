// 读取 Windows 后台服务当前系统启动代次
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runtimeServiceRegistryPath = `SYSTEM\CurrentControlSet\Services\`
	runtimeBootKeyName         = "DeskLinkRuntimeBoot"
	runtimeBootValueName       = "Session"
	runtimeBootRegistryACL     = "D:P(A;;KA;;;SY)(A;;KA;;;BA)"
	runtimeBootSessionBytes    = 16
	regOptionVolatile          = 1
	regCreatedNewKey           = 1
	regOpenedExistingKey       = 2
	registryWriteAccess        = windows.KEY_SET_VALUE | windows.KEY_CREATE_SUB_KEY | windows.KEY_CREATE_LINK |
		windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_WRITE | windows.GENERIC_ALL
)

var regCreateRuntimeBootKey = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegCreateKeyExW")

// ReadWindowsRuntimeBootSession 获取仅在当前 Windows 系统运行期间有效的标识。
func ReadWindowsRuntimeBootSession() (string, error) {
	return readWindowsRuntimeBootSession(runtimeCoreServiceName)
}

func readWindowsRuntimeBootSession(serviceName string) (session string, readErr error) {
	serviceKey, err := registry.OpenKey(registry.LOCAL_MACHINE, runtimeServiceRegistryPath+serviceName,
		windows.READ_CONTROL|windows.KEY_CREATE_SUB_KEY)
	if err != nil {
		return "", fmt.Errorf("打开后台服务注册表键失败: %w", err)
	}

	defer func() { readErr = errors.Join(readErr, serviceKey.Close()) }()
	if err := verifyRuntimeRegistryKey(serviceKey); err != nil {
		return "", fmt.Errorf("核验后台服务注册表键权限失败: %w", err)
	}

	key, disposition, err := createRuntimeBootKey(serviceKey)
	if err != nil {
		return "", fmt.Errorf("打开后台启动代次注册表键失败: %w", err)
	}

	defer func() { readErr = errors.Join(readErr, key.Close()) }()
	if err := verifyRuntimeRegistryKey(key); err != nil {
		return "", fmt.Errorf("核验后台启动代次注册表键权限失败: %w", err)
	}

	switch disposition {
	case regCreatedNewKey:
		var generation [runtimeBootSessionBytes]byte
		if _, err := rand.Read(generation[:]); err != nil {
			return "", fmt.Errorf("生成后台启动代次失败: %w", err)
		}

		session = hex.EncodeToString(generation[:])
		if err := key.SetStringValue(runtimeBootValueName, session); err != nil {
			return "", fmt.Errorf("保存后台启动代次失败: %w", err)
		}

		return session, nil
	case regOpenedExistingKey:
		return readRuntimeBootValue(key)
	default:
		return "", fmt.Errorf("无法识别后台启动代次注册表键的打开结果 %d", disposition)
	}
}

func createRuntimeBootKey(parent registry.Key) (registry.Key, uint32, error) {
	name, err := windows.UTF16PtrFromString(runtimeBootKeyName)
	if err != nil {
		return 0, 0, err
	}

	descriptor, err := windows.SecurityDescriptorFromString(runtimeBootRegistryACL)
	if err != nil {
		return 0, 0, err
	}

	security := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: descriptor,
	}
	var key registry.Key
	var disposition uint32
	result, _, _ := regCreateRuntimeBootKey.Call(uintptr(parent), uintptr(unsafe.Pointer(name)), 0, 0,
		regOptionVolatile, windows.READ_CONTROL|windows.KEY_QUERY_VALUE|windows.KEY_SET_VALUE,
		uintptr(unsafe.Pointer(&security)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&disposition)))
	if result != 0 {
		return 0, 0, syscall.Errno(result)
	}

	return key, disposition, nil
}

func verifyRuntimeRegistryKey(key registry.Key) error {
	descriptor, err := windows.GetSecurityInfo(windows.Handle(key), windows.SE_REGISTRY_KEY,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}

	owner, _, err := descriptor.Owner()
	if err != nil {
		return err
	}

	if !isRuntimeSystemOwner(owner) {
		return errors.New("后台启动代次注册表键所有者不可信")
	}

	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}

	if acl == nil {
		return errors.New("后台启动代次注册表键缺少访问限制")
	}

	for index := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, index, &ace); err != nil {
			return err
		}

		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}

		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return errors.New("后台启动代次注册表键包含无法核验的访问规则")
		}

		identity := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if ace.Mask&registryWriteAccess != 0 && !isRuntimeSystemOwner(identity) {
			return errors.New("后台启动代次注册表键允许普通用户修改")
		}
	}

	return nil
}

func readRuntimeBootValue(key registry.Key) (string, error) {
	var encoded [(runtimeBootSessionBytes*2 + 1) * 2]byte
	byteCount, valueType, err := key.GetValue(runtimeBootValueName, encoded[:])
	if err != nil {
		return "", fmt.Errorf("读取后台启动代次失败: %w", err)
	}

	if valueType != registry.SZ || byteCount != len(encoded) || encoded[len(encoded)-2] != 0 {
		return "", errors.New("后台启动代次格式无效")
	}

	var session [runtimeBootSessionBytes * 2]byte
	for index := range session {
		character := encoded[index*2]
		isHexDigit := '0' <= character && character <= '9' || 'a' <= character && character <= 'f'
		if !isHexDigit || encoded[index*2+1] != 0 {
			return "", errors.New("后台启动代次格式无效")
		}

		session[index] = character
	}

	if encoded[len(encoded)-1] != 0 {
		return "", errors.New("后台启动代次格式无效")
	}

	return string(session[:]), nil
}
