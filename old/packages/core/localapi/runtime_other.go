// 在不支持安装态启停的平台拒绝受保护的进程核验
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin && !windows

package localapi

import (
	"errors"
	"os"
)

var errRuntimeVerificationUnsupported = errors.New("当前平台不支持后台运行身份核验")

func verifyRuntimePathTrust(string, os.FileInfo) error {
	return errRuntimeVerificationUnsupported
}

func replaceRuntimeFile(source, target string) error {
	return os.Rename(source, target)
}

// RuntimeProcessStart 在未支持的系统返回代次核验错误。
func RuntimeProcessStart(processID int64) (uint64, error) {
	return 0, errRuntimeVerificationUnsupported
}
