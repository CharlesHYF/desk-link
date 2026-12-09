// DeskLink 自有 Sunshine 实例的公共常量与错误定义
// 创建日期：2026-12-04
// 修改日期：2026-12-09

// Package sunshine 管理 DeskLink 自己的 Sunshine 实例，包含独立配置、启停健康检查与接口客户端。
package sunshine

import "errors"

// LoopbackHost 是 Sunshine 唯一允许监听与被访问的地址。
const LoopbackHost = "127.0.0.1"

// InstanceUsername 是 DeskLink 访问 Sunshine 管理接口使用的用户名。
const InstanceUsername = "desklink"

// 以下错误供调用方用 errors.Is 判断。
var (
	// ErrConfigDirInvalid 表示配置目录不满足独立隔离要求或配置值含非法字符。
	ErrConfigDirInvalid = errors.New("配置目录不合法")

	// ErrBinaryInvalid 表示 Sunshine 二进制路径不可用。
	ErrBinaryInvalid = errors.New("二进制不可用")

	// ErrAlreadyRunning 表示实例已经在运行。
	ErrAlreadyRunning = errors.New("实例已在运行")

	// ErrNotRunning 表示实例没有运行。
	ErrNotRunning = errors.New("实例没有运行")

	// ErrCredentialsFailed 表示写入 Sunshine 凭据的命令失败。
	ErrCredentialsFailed = errors.New("写入 Sunshine 凭据失败")

	// ErrProcessExited 表示 Sunshine 进程已经退出。
	ErrProcessExited = errors.New("进程已退出")

	// ErrStartTimeout 表示在超时时间内健康检查没有通过。
	ErrStartTimeout = errors.New("等待 Sunshine 启动超时")

	// ErrUnhealthy 表示健康检查请求失败。
	ErrUnhealthy = errors.New("健康检查失败")

	// ErrInvalidPin 表示 PIN 不是 4 位数字。
	ErrInvalidPin = errors.New("PIN 必须是 4 位数字")

	// ErrInvalidArgument 表示调用 Sunshine 接口的参数不合法。
	ErrInvalidArgument = errors.New("接口参数不合法")

	// ErrAPIRejected 表示 Sunshine 接口返回了失败状态。
	ErrAPIRejected = errors.New("接口返回失败")

	// ErrUnexpectedResponse 表示 Sunshine 接口响应不符合已知契约，如待配对列表为空响应或缺少 id。
	ErrUnexpectedResponse = errors.New("接口响应不符合预期")

	// ErrServiceControlFailed 表示启动或停止 Sunshine 系统服务失败。
	ErrServiceControlFailed = errors.New("控制 Sunshine 服务失败")

	// ErrServiceUnsupported 表示当前系统不支持该服务控制实现。
	ErrServiceUnsupported = errors.New("当前系统不支持该服务控制")

	// ErrCertificateMismatch 表示管理接口证书与配置目录里的证书不一致。
	ErrCertificateMismatch = errors.New("证书与配置目录不一致")
)
