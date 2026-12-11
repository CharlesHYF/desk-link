// Windows 特权运行时接收目录按控制台用户写入权限校验的测试
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package filerecv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// readOnlyDirectorySDDL 只给 Everyone 读取与遍历权限，并阻止继承父目录的访问控制。
const readOnlyDirectorySDDL = "D:P(A;OICI;0x1200a9;;;WD)"

// fullControlDirectorySDDL 给 Everyone 完全控制权限，测试结束时恢复后才能删除目录。
const fullControlDirectorySDDL = "D:P(A;OICI;FA;;;WD)"

// getCurrentProcessUserToken 复制当前进程令牌，作为测试中的控制台用户令牌。
func getCurrentProcessUserToken() (windows.Token, error) {
	var token windows.Token

	err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token)

	return token, err
}

// buildPrivilegedTestPolicy 返回以当前进程令牌代表控制台用户的特权策略。
func buildPrivilegedTestPolicy() directoryPolicy {
	return directoryPolicy{
		isPrivileged: true,
		platformPolicy: platformPolicy{
			getUserToken: getCurrentProcessUserToken,
		},
	}
}

// setDirectorySDDL 把目录的访问控制替换为 sddl 描述的内容。
func setDirectorySDDL(t *testing.T, path string, sddl string) {
	t.Helper()

	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	require.NoError(t, err)

	dacl, _, err := descriptor.DACL()
	require.NoError(t, err)

	err = windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	)
	require.NoError(t, err)
}

// createDirectoryOutsideUserProfile 在系统盘根目录下新建测试目录，对应接收目录放在用户目录之外的场景。
func createDirectoryOutsideUserProfile(t *testing.T) string {
	t.Helper()

	directory, err := os.MkdirTemp(os.Getenv("SystemDrive")+`\`, "desklink-download-stores-*")
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = os.RemoveAll(directory)
	})

	return directory
}

func TestCheckOpenedDirectoryAllowsWritableDirectoryOutsideUserProfile(t *testing.T) {
	directory := createDirectoryOutsideUserProfile(t)

	root, err := openReceiveRoot(directory, buildPrivilegedTestPolicy())

	require.NoError(t, err)
	require.NoError(t, root.Close())
}

func TestCheckOpenedDirectoryRejectsDirectoryUserCannotWrite(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "read-only")
	require.NoError(t, os.Mkdir(directory, 0o755))
	setDirectorySDDL(t, directory, readOnlyDirectorySDDL)

	t.Cleanup(func() {
		setDirectorySDDL(t, directory, fullControlDirectorySDDL)
	})

	_, err := openReceiveRoot(directory, buildPrivilegedTestPolicy())

	assert.ErrorIs(t, err, ErrDirectoryNotAllowed)
}

func TestCheckOpenedDirectoryRejectsWhenUserTokenUnavailable(t *testing.T) {
	policy := directoryPolicy{
		isPrivileged: true,
		platformPolicy: platformPolicy{
			getUserToken: func() (windows.Token, error) {
				return 0, windows.ERROR_NO_TOKEN
			},
		},
	}

	_, err := openReceiveRoot(t.TempDir(), policy)

	assert.ErrorIs(t, err, ErrDirectoryNotAllowed)
}
