// 用本机的测试控制服务器检查两个节点登录后能互相收发数据
// 创建日期：2026-12-23
// 修改日期：2026-12-24

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"tailscale.com/health"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsconst"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

const loginTimeout = 20 * time.Second

// runningHelper 是测试里启动的一个后台程序。
type runningHelper struct {
	input    io.WriteCloser
	address  string
	statuses chan nodeStatus
	finished chan error
}

// startHelper 启动后台程序并读取它的事件。
func startHelper(t *testing.T, name string, controlURL string) *runningHelper {
	t.Helper()

	inputReader, inputWriter := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	started := &runningHelper{
		input:    inputWriter,
		statuses: make(chan nodeStatus, 64),
		finished: make(chan error, 1),
	}
	config := nodeConfig{
		stateDir:   t.TempDir(),
		hostname:   name,
		controlURL: controlURL,
	}

	go func() {
		started.finished <- run(config, inputReader, outputWriter)
		_ = outputWriter.Close()
	}()

	scanner := bufio.NewScanner(outputReader)
	require.True(t, scanner.Scan())
	ready := readyEvent{}
	require.NoError(t, json.Unmarshal(scanner.Bytes(), &ready))
	require.Equal(t, "ready", ready.Event)
	started.address = ready.Address

	go func() {
		for scanner.Scan() {
			event := statusEvent{}

			if json.Unmarshal(scanner.Bytes(), &event) == nil && event.Event == "status" {
				started.statuses <- event.nodeStatus
			}
		}
	}()

	t.Cleanup(func() {
		_ = inputWriter.Close()
		require.NoError(t, <-started.finished)
	})

	return started
}

// waitPeer 等待节点登录并看到另一台设备，返回本机地址。
func (helper *runningHelper) waitPeer(t *testing.T) string {
	t.Helper()

	deadline := time.After(loginTimeout)

	for {
		select {
		case status := <-helper.statuses:
			if status.State == "Running" && len(status.Peers) == 1 {
				return status.Address
			}
		case <-deadline:
			require.Fail(t, "没有在时限内登录并看到另一台设备")
		}
	}
}

// sendIdentity 告诉后台程序本机的身份。
func (helper *runningHelper) sendIdentity(t *testing.T, self deviceIdentity) {
	t.Helper()

	line, err := json.Marshal(command{Name: "identity", deviceIdentity: self})
	require.NoError(t, err)
	_, err = helper.input.Write(append(line, '\n'))
	require.NoError(t, err)
}

// waitIdentity 等待认出另一台电脑，返回它的身份。
func (helper *runningHelper) waitIdentity(t *testing.T) deviceIdentity {
	t.Helper()

	deadline := time.After(loginTimeout)

	for {
		select {
		case status := <-helper.statuses:
			if len(status.Peers) == 1 && status.Peers[0].DeviceID != "" {
				return status.Peers[0].deviceIdentity
			}
		case <-deadline:
			require.Fail(t, "没有在时限内认出另一台电脑")
		}
	}
}

func TestTwoNodesExchangeDatagrams(t *testing.T) {
	control := &testcontrol.Server{
		Logf:             logger.Discard,
		DERPMap:          integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"),
		AllNodesSameUser: true,
		AllOnline:        true,
	}
	control.HTTPTestServer = httptest.NewUnstartedServer(control)
	control.HTTPTestServer.Start()
	t.Cleanup(control.HTTPTestServer.Close)

	first := startHelper(t, "desklink-first", control.HTTPTestServer.URL)
	second := startHelper(t, "desklink-second", control.HTTPTestServer.URL)
	firstAddress, secondAddress := first.waitPeer(t), second.waitPeer(t)

	firstConn := registerHelperClient(t, first, token{1})
	secondConn := registerHelperClient(t, second, token{2})
	message := []byte("one frame")

	require.Eventually(t, func() bool {
		sendFrame(t, firstConn, fmt.Sprintf("%s:%d", secondAddress, 47820), message)
		received := readFrame(t, secondConn, 200*time.Millisecond)

		return len(received) > addressSize &&
			readAddress(received) == netip.MustParseAddrPort(firstAddress+":47820") &&
			string(received[addressSize:]) == string(message)
	}, loginTimeout, time.Millisecond)

	first.sendIdentity(t, testFirst)
	second.sendIdentity(t, testSecond)
	require.Equal(t, testSecond, first.waitIdentity(t))
	require.Equal(t, testFirst, second.waitIdentity(t))
}

func TestExpiredPeersAreNotListed(t *testing.T) {
	status := &ipnstate.Status{
		BackendState: "Running",
		Self:         &ipnstate.PeerStatus{TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.1")}},
		Peer:         map[key.NodePublic]*ipnstate.PeerStatus{},
	}
	status.Peer[key.NewNode().Public()] = &ipnstate.PeerStatus{
		DNSName:      "office.example.ts.net.",
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("fd7a:115c:a1e0::5"), netip.MustParseAddr("100.64.0.5")},
		Relay:        "hkg",
		Active:       true,
		Online:       true,
	}
	status.Peer[key.NewNode().Public()] = &ipnstate.PeerStatus{
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.6")},
		Expired:      true,
	}

	result, network := parseStatus(status)

	require.Equal(t, "100.64.0.1", result.Address)
	require.Equal(t, []peerStatus{{
		Name:     "office",
		Address:  "100.64.0.5",
		IsOnline: true,
		Route:    "relay:hkg",
	}}, result.Peers)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("100.64.0.5")}, network.peerAddresses)
}

func TestAddressIsHiddenUntilRunning(t *testing.T) {
	status := &ipnstate.Status{
		BackendState: "NeedsLogin",
		AuthURL:      "https://login.example/a/1",
		Self:         &ipnstate.PeerStatus{TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.1")}},
	}

	result, network := parseStatus(status)

	require.Equal(t, "https://login.example/a/1", result.LoginURL)
	require.Empty(t, result.Address)
	require.False(t, network.selfAddress.IsValid())
}

func TestOnlyRealProblemsAreReported(t *testing.T) {
	starting := health.UnhealthyState{WarnableCode: "warming-up", Text: "Tailscale is starting. Please wait."}
	signedOut := health.UnhealthyState{WarnableCode: tsconst.HealthWarnableLoginState, Text: "You are logged out."}
	failedLogin := signedOut
	failedLogin.Args = health.Args{health.ArgError: "no route to host"}
	offline := health.UnhealthyState{WarnableCode: tsconst.HealthWarnableNetworkStatus, ImpactsConnectivity: true}
	noRelay := health.UnhealthyState{WarnableCode: tsconst.HealthWarnableNoDERPHome, ImpactsConnectivity: true}

	cases := []struct {
		name     string
		warnings []health.UnhealthyState
		state    string
		problem  string
	}{
		{name: "启动中", warnings: []health.UnhealthyState{starting}, state: "NoState"},
		{name: "未登录", warnings: []health.UnhealthyState{signedOut}, state: "NeedsLogin"},
		{name: "正在连接", warnings: []health.UnhealthyState{noRelay}, state: "Starting"},
		{name: "登录失败", warnings: []health.UnhealthyState{failedLogin}, state: "NeedsLogin", problem: "login-state"},
		{name: "没有联网", warnings: []health.UnhealthyState{offline, failedLogin}, state: "Starting", problem: "network-status"},
		{name: "登录后没有中转", warnings: []health.UnhealthyState{starting, noRelay}, state: "Running", problem: "no-derp-home"},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			warnings := map[health.WarnableCode]health.UnhealthyState{}

			for _, warning := range item.warnings {
				warnings[warning.WarnableCode] = warning
			}

			problem, _ := pickProblem(warnings, item.state)
			require.Equal(t, item.problem, problem)
		})
	}
}

// registerHelperClient 申请 47820 端口并完成登记。
func registerHelperClient(t *testing.T, helper *runningHelper, id token) *net.UDPConn {
	t.Helper()

	_, err := fmt.Fprintf(helper.input, "{\"command\":\"allow\",\"token\":\"%x\",\"port\":47820}\n", id)
	require.NoError(t, err)
	address, err := net.ResolveUDPAddr("udp4", helper.address)
	require.NoError(t, err)
	conn, err := net.DialUDP("udp4", nil, address)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
	})

	require.Eventually(t, func() bool {
		sendFrame(t, conn, "0.0.0.0:0", id[:])

		return len(readFrame(t, conn, silenceTimeout)) > addressSize
	}, answerTimeout, time.Millisecond)

	return conn
}
