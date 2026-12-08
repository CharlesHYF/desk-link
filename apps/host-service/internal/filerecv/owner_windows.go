// Windows 上新建的文件与目录沿用接收目录继承的访问控制，不单独修改属主
// 创建日期：2026-12-07
// 修改日期：2026-12-08

package filerecv

import "os"

// fileOwner 在 Windows 上没有内容，属主由继承的 ACL 决定。
type fileOwner struct{}

// getRootOwner 在 Windows 上返回空属主。
func getRootOwner(_ *os.Root) (fileOwner, error) {
	return fileOwner{}, nil
}

// applyFileOwner 在 Windows 上不做任何修改。
func applyFileOwner(_ *os.File, _ fileOwner) error {
	return nil
}

// applyDirectoryOwner 在 Windows 上不做任何修改。
func applyDirectoryOwner(_ *os.Root, _ string, _ fileOwner) error {
	return nil
}
