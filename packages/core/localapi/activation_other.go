// 在未支持的平台拒绝后台激活
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin && !windows

package localapi

import "context"

// OpenRuntimeActivation 返回平台不支持的错误。
func OpenRuntimeActivation() (RuntimeActivation, error) {
	return nil, errRuntimeVerificationUnsupported
}

// ActivateRuntime 返回平台不支持的错误。
func ActivateRuntime(context.Context) error {
	return errRuntimeVerificationUnsupported
}

// QueryRuntimeService 返回平台不支持的错误。
func QueryRuntimeService() (RuntimeServiceStatus, error) {
	return RuntimeServiceStatus{}, errRuntimeVerificationUnsupported
}
