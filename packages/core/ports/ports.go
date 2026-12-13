// Sunshine 弹性端口的推导与选择
// 创建日期：2026-12-04
// 修改日期：2026-12-12

// Package ports 由基准端口推导 Sunshine 使用的整组端口，并在候选基准中选出全部空闲的一组。
package ports

import (
	"errors"
	"fmt"
)

// StandardBase 是 Sunshine 默认基准端口，tailnet 地址上始终按它对外监听。
const StandardBase = 47989

// FirstCandidateBase 是被控端候选基准端口的起点，避开 StandardBase 给用户自己的 Sunshine 使用，且全部候选低于动态端口段 49152。
const FirstCandidateBase = 41989

// CandidateStep 是相邻候选基准端口的间隔，保证 P-5 到 P+21 的端口组互不重叠。
const CandidateStep = 100

// CandidateCount 是候选基准端口的数量。
const CandidateCount = 20

// Sunshine 配置项 port 的合法范围，保证推导出的端口都落在 1024 到 65535 之间。
const (
	MinBase = 1029
	MaxBase = 65514
)

// Sunshine 各端口的用途，写入转发路由的 Purpose 供诊断日志区分。
const (
	PurposeHTTPS   = "https"
	PurposeHTTP    = "http"
	PurposeRTSP    = "rtsp"
	PurposeVideo   = "video"
	PurposeControl = "control"
	PurposeAudio   = "audio"
)

// forwardedTCPPurposes 与 ForwardedTCPPorts 的 P-5、P、P+21 一一对应。
var forwardedTCPPurposes = [3]string{
	PurposeHTTPS,
	PurposeHTTP,
	PurposeRTSP,
}

// udpPurposes 与 PortSet.UDP 的 P+9、P+10、P+11 一一对应。
var udpPurposes = [3]string{
	PurposeVideo,
	PurposeControl,
	PurposeAudio,
}

// ErrBaseOutOfRange 表示基准端口超出 Sunshine 允许的范围。
var ErrBaseOutOfRange = errors.New("基准端口超出范围")

// ErrNoFreePortSet 表示上次的端口组与全部候选端口组都不空闲。
var ErrNoFreePortSet = errors.New("找不到全部空闲的端口组")

// PortSet 是由一个基准端口推导出的 Sunshine 整组端口。
type PortSet struct {
	Base int
	TCP  [4]int
	UDP  [3]int
}

// DerivePortSet 按 Sunshine 规则推导端口组：TCP P-5、P、P+1、P+21，UDP P+9、P+10、P+11。
func DerivePortSet(base int) (PortSet, error) {
	if base < MinBase || base > MaxBase {
		return PortSet{}, fmt.Errorf("推导端口组失败 %d: %w", base, ErrBaseOutOfRange)
	}

	return PortSet{
		Base: base,
		TCP: [4]int{
			base - 5,
			base,
			base + 1,
			base + 21,
		},
		UDP: [3]int{
			base + 9,
			base + 10,
			base + 11,
		},
	}, nil
}

// CandidateBases 返回被控端候选基准端口：从 FirstCandidateBase 起每次加 CandidateStep，共 CandidateCount 个。
func CandidateBases() []int {
	bases := make([]int, 0, CandidateCount)

	for index := range CandidateCount {
		bases = append(bases, FirstCandidateBase+index*CandidateStep)
	}

	return bases
}

// SelectPortSet 优先沿用上次的基准端口，不空闲时按候选顺序返回第一组全部空闲的端口。
// previousBase 为 0 表示没有上次记录；isFree 判断整组端口是否全部空闲。
func SelectPortSet(previousBase int, isFree func(PortSet) bool) (PortSet, error) {
	return SelectPortSetFrom(previousBase, CandidateBases(), isFree)
}

// SelectPortSetFrom 与 SelectPortSet 规则相同，候选基准端口由调用方指定。
func SelectPortSetFrom(previousBase int, candidateBases []int, isFree func(PortSet) bool) (PortSet, error) {
	if previousBase != 0 {
		previous, err := DerivePortSet(previousBase)

		if err == nil && isFree(previous) {
			return previous, nil
		}
	}

	for _, base := range candidateBases {
		candidate, err := DerivePortSet(base)

		if err != nil {
			return PortSet{}, err
		}

		if isFree(candidate) {
			return candidate, nil
		}
	}

	return PortSet{}, ErrNoFreePortSet
}

// RemoteAPIPort 是 DeskLink ConnectRPC 接口在被控端 tailnet 地址上的监听端口，避开 Sunshine 标准端口组。
const RemoteAPIPort = 47980
