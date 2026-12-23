// 局域网按设备 ID 发现被控端：被控端应答 UDP 发现请求，控制端广播请求并收集应答
// 创建日期：2026-12-12
// 修改日期：2026-12-12

// Package discovery 实现局域网设备 ID 发现协议，报文格式见 docs/modules/host-service/connect-code.md。
package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"time"
)

// 报文类型与协议版本。
const (
	messageTypeQuery  = "desklink-discover"
	messageTypeAnswer = "desklink-answer"
	protocolVersion   = 1
)

// maxMessageSize 是发现报文的最大字节数，超出的报文直接丢弃。
const maxMessageSize = 512

// queryNonceBytes 是请求随机数的字节数，应答必须原样带回，避免把旧应答或伪造应答当作本次结果。
const queryNonceBytes = 8

// ErrNoAnswer 表示在等待时间内没有收到匹配的应答。
var ErrNoAnswer = errors.New("局域网内没有找到该设备 ID")

// queryMessage 是控制端广播的发现请求。
type queryMessage struct {
	Type       string `json:"type"`
	Version    int    `json:"version"`
	DeviceCode string `json:"device_code"`
	Nonce      string `json:"nonce"`
}

// answerMessage 是被控端的应答。
type answerMessage struct {
	Type                   string `json:"type"`
	Version                int    `json:"version"`
	DeviceCode             string `json:"device_code"`
	Nonce                  string `json:"nonce"`
	IsRemoteControlAllowed bool   `json:"is_remote_control_allowed"`
	IsReachable            bool   `json:"is_reachable"`
	AuthProtocolVersion    int    `json:"auth_protocol_version"`
}

// AnswerState 是被控端应答时的状态。
type AnswerState struct {
	IsRemoteControlAllowed bool
	// IsReachable 表示局域网接口正在监听，控制端可以继续连接。
	IsReachable bool
}

// AnswerSource 提供被控端应答所需的设备 ID 与状态。
type AnswerSource interface {
	GetDeviceCode() string
	// GetAnswerState 返回应答状态，第二个返回值为 false 时不应答，例如已登录且关闭了局域网连接。
	GetAnswerState(ctx context.Context) (AnswerState, bool)
}

// Answer 是控制端收到的一条匹配应答。
type Answer struct {
	Address                netip.Addr
	IsRemoteControlAllowed bool
	IsReachable            bool
	AuthProtocolVersion    int
}

// Responder 在 UDP 端口上应答带本机设备 ID 的发现请求。
type Responder struct {
	logger              *slog.Logger
	source              AnswerSource
	authProtocolVersion int
}

// NewResponder 创建应答器，authProtocolVersion 写入应答供控制端提前识别版本。
func NewResponder(logger *slog.Logger, source AnswerSource, authProtocolVersion int) *Responder {
	return &Responder{
		logger:              logger,
		source:              source,
		authProtocolVersion: authProtocolVersion,
	}
}

// Listen 在 address 上监听 UDP，端口被占用等失败时返回错误，调用方只记录告警。
func (responder *Responder) Listen(address string) (net.PacketConn, error) {
	conn, err := net.ListenPacket("udp4", address)

	if err != nil {
		return nil, fmt.Errorf("监听局域网发现端口失败: %w", err)
	}

	return conn, nil
}

// Serve 读取发现请求并应答，阻塞到 ctx 取消或连接关闭，返回前关闭连接。
func (responder *Responder) Serve(ctx context.Context, conn net.PacketConn) {
	stop := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stop()
	defer func() {
		_ = conn.Close()
	}()

	buffer := make([]byte, maxMessageSize+1)

	for {
		size, remote, err := conn.ReadFrom(buffer)

		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				responder.logger.Warn("读取局域网发现请求失败", "error", err)
			}

			return
		}

		reply, isMatched := responder.buildReply(ctx, buffer[:size])

		if !isMatched {
			continue
		}

		if _, err := conn.WriteTo(reply, remote); err != nil {
			responder.logger.Debug("应答局域网发现请求失败", "error", err)
		}
	}
}

// buildReply 解析请求，设备 ID 与本机一致且允许应答时返回应答报文，其余请求不应答。
func (responder *Responder) buildReply(ctx context.Context, content []byte) ([]byte, bool) {
	if len(content) > maxMessageSize {
		return nil, false
	}

	var query queryMessage

	if err := json.Unmarshal(content, &query); err != nil {
		return nil, false
	}

	deviceCode := responder.source.GetDeviceCode()

	if query.Type != messageTypeQuery || query.Version != protocolVersion || query.DeviceCode == "" || query.DeviceCode != deviceCode || !isValidNonce(query.Nonce) {
		return nil, false
	}

	state, isAllowed := responder.source.GetAnswerState(ctx)

	if !isAllowed {
		return nil, false
	}

	reply, err := json.Marshal(answerMessage{
		Type:                   messageTypeAnswer,
		Version:                protocolVersion,
		DeviceCode:             deviceCode,
		Nonce:                  query.Nonce,
		IsRemoteControlAllowed: state.IsRemoteControlAllowed,
		IsReachable:            state.IsReachable,
		AuthProtocolVersion:    responder.authProtocolVersion,
	})

	if err != nil {
		return nil, false
	}

	return reply, true
}

// Query 向 targets 发送发现请求并在 wait 内收集匹配应答，收到局域网接口可达的应答后立即返回，否则返回最后一条匹配应答。
func Query(ctx context.Context, deviceCode string, targets []netip.AddrPort, wait time.Duration) (Answer, error) {
	nonceBytes := make([]byte, queryNonceBytes)

	if _, err := rand.Read(nonceBytes); err != nil {
		return Answer{}, fmt.Errorf("生成发现请求随机数失败: %w", err)
	}

	nonce := hex.EncodeToString(nonceBytes)
	content, err := json.Marshal(queryMessage{
		Type:       messageTypeQuery,
		Version:    protocolVersion,
		DeviceCode: deviceCode,
		Nonce:      nonce,
	})

	if err != nil {
		return Answer{}, fmt.Errorf("编码发现请求失败: %w", err)
	}

	conn, err := net.ListenUDP("udp4", nil)

	if err != nil {
		return Answer{}, fmt.Errorf("打开发现请求端口失败: %w", err)
	}

	defer func() {
		_ = conn.Close()
	}()

	isSent := false

	for _, target := range targets {
		if _, err := conn.WriteToUDPAddrPort(content, target); err == nil {
			isSent = true
		}
	}

	if !isSent {
		return Answer{}, ErrNoAnswer
	}

	deadline := time.Now().Add(wait)

	if ctxDeadline, hasDeadline := ctx.Deadline(); hasDeadline && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	if err := conn.SetReadDeadline(deadline); err != nil {
		return Answer{}, fmt.Errorf("设置发现等待时间失败: %w", err)
	}

	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetReadDeadline(time.Now())
	})
	defer stop()

	return collectAnswer(conn, deviceCode, nonce)
}

// collectAnswer 读取应答直到超时，只接受设备 ID 与随机数都一致的应答。
func collectAnswer(conn *net.UDPConn, deviceCode string, nonce string) (Answer, error) {
	buffer := make([]byte, maxMessageSize+1)
	matched := Answer{}
	hasMatched := false

	for {
		size, remote, err := conn.ReadFromUDPAddrPort(buffer)

		if err != nil {
			break
		}

		answer, isMatched := parseAnswer(buffer[:size], deviceCode, nonce, remote.Addr().Unmap())

		if !isMatched {
			continue
		}

		matched = answer
		hasMatched = true

		if answer.IsReachable && answer.IsRemoteControlAllowed {
			return answer, nil
		}
	}

	if !hasMatched {
		return Answer{}, ErrNoAnswer
	}

	return matched, nil
}

// parseAnswer 解析应答报文，类型、版本、设备 ID 或随机数不符时第二个返回值为 false。
func parseAnswer(content []byte, deviceCode string, nonce string, address netip.Addr) (Answer, bool) {
	if len(content) > maxMessageSize {
		return Answer{}, false
	}

	var answer answerMessage

	if err := json.Unmarshal(content, &answer); err != nil {
		return Answer{}, false
	}

	if answer.Type != messageTypeAnswer || answer.Version != protocolVersion || answer.DeviceCode != deviceCode || answer.Nonce != nonce {
		return Answer{}, false
	}

	return Answer{
		Address:                address,
		IsRemoteControlAllowed: answer.IsRemoteControlAllowed,
		IsReachable:            answer.IsReachable,
		AuthProtocolVersion:    answer.AuthProtocolVersion,
	}, true
}

// ListBroadcastTargets 返回受限广播地址与本机各 IPv4 网卡的定向广播地址，端口均为 port。
func ListBroadcastTargets(port int) []netip.AddrPort {
	targets := []netip.AddrPort{netip.AddrPortFrom(netip.AddrFrom4([4]byte{255, 255, 255, 255}), uint16(port))}
	interfaces, err := net.Interfaces()

	if err != nil {
		return targets
	}

	for _, networkInterface := range interfaces {
		if networkInterface.Flags&net.FlagUp == 0 || networkInterface.Flags&net.FlagBroadcast == 0 || networkInterface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addresses, err := networkInterface.Addrs()

		if err != nil {
			continue
		}

		for _, address := range addresses {
			broadcast, isBroadcast := getDirectedBroadcast(address)

			if !isBroadcast {
				continue
			}

			targets = append(targets, netip.AddrPortFrom(broadcast, uint16(port)))
		}
	}

	return targets
}

// getDirectedBroadcast 计算 IPv4 网段的定向广播地址，非 IPv4 或 tailnet 网段返回 false。
func getDirectedBroadcast(address net.Addr) (netip.Addr, bool) {
	network, isNetwork := address.(*net.IPNet)

	if !isNetwork {
		return netip.Addr{}, false
	}

	ipv4 := network.IP.To4()

	if ipv4 == nil || len(network.Mask) != net.IPv4len {
		return netip.Addr{}, false
	}

	prefix := netip.MustParsePrefix("100.64.0.0/10")
	parsed := netip.AddrFrom4([4]byte(ipv4))

	if prefix.Contains(parsed) {
		return netip.Addr{}, false
	}

	var broadcast [4]byte

	for index := range broadcast {
		broadcast[index] = ipv4[index] | ^network.Mask[index]
	}

	return netip.AddrFrom4(broadcast), true
}

// isValidNonce 判断随机数是 16 位十六进制串。
func isValidNonce(nonce string) bool {
	if len(nonce) != queryNonceBytes*2 {
		return false
	}

	_, err := strconv.ParseUint(nonce, 16, 64)

	return err == nil
}
