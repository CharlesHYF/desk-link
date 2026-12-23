// 校验接收目录是否允许由服务写入并按目录句柄打开接收目录
// 创建日期：2026-12-08
// 修改日期：2026-12-11

package filerecv

import (
	"errors"
	"fmt"
	"os"
)

// ErrDirectoryNotAllowed 表示接收目录不允许由服务写入。
var ErrDirectoryNotAllowed = errors.New("接收目录不允许由服务写入")

// directoryPolicy 是接收目录的校验策略，由平台文件的构造函数给出默认值，测试直接替换字段。
type directoryPolicy struct {
	isPrivileged bool

	// platformPolicy 只在 Windows 的写入权限校验里读取，类 Unix 上是空结构
	platformPolicy //nolint:unused
}

// DirectoryPolicy 是 directoryPolicy 的导出别名，调用方只能传递策略，不能读写其字段。
type DirectoryPolicy = directoryPolicy

// NewUnprivilegedPolicy 返回不按进程身份限制接收目录位置的策略，只供测试注入，生产路径使用默认策略。
func NewUnprivilegedPolicy() DirectoryPolicy {
	return directoryPolicy{}
}

// openReceiveRoot 打开 path 并校验已打开的目录，后续所有写操作都经返回的 root 完成。
// 校验对象是打开后的目录而不是路径字符串，避免校验与使用之间被替换。
func openReceiveRoot(path string, policy directoryPolicy) (*os.Root, error) {
	root, err := os.OpenRoot(path)

	if err != nil {
		return nil, fmt.Errorf("打开接收目录 %s 失败: %w", path, err)
	}

	if err := checkOpenedDirectory(root, path, policy); err != nil {
		_ = root.Close()

		return nil, err
	}

	return root, nil
}
