// 读取非 macOS 测试布局中的安装记录
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin

package macdeploy

import "os"

func readTrustedInstallRecordFile(layout Layout) ([]byte, error) {
	return os.ReadFile(layout.InstallRecordFile())
}
