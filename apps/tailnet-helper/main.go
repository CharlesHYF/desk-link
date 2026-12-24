// 内置 Tailscale 的后台程序，由 DeskLink 启动，通过标准输入输出接收命令和报告状态
// 创建日期：2026-12-23
// 修改日期：2026-12-24

package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/netip"
	"os"
	"reflect"
	"sync"
	"time"
)

// commandTimeout 是登录和退出登录命令的时限。
const commandTimeout = 15 * time.Second

// exitTimeout 是标准输入关闭后停止节点的时限，超过就直接退出进程。
const exitTimeout = 3 * time.Second

// errInvalidCommand 表示父进程发来的命令无法识别。
var errInvalidCommand = errors.New("命令无效")

// command 是父进程从标准输入发来的一行 JSON。
type command struct {
	// Name 为 allow、revoke、identity、interfaces、forget、scan、login 或 logout。
	Name string `json:"command"`
	// Token 是十六进制令牌，用于 allow 和 revoke。
	Token string `json:"token"`
	Port  uint16 `json:"port"`
	// deviceIdentity 用于 identity 时是本机身份，用于 forget 时只看设备公钥。
	deviceIdentity
	// Blocked 是不再自动添加的设备公钥，用于 identity。
	Blocked []string `json:"blocked"`
	// realInterfaces 用于 interfaces，两个编号都为 0 表示恢复原来的方式。
	realInterfaces
}

// readyEvent 在回环端口可用后发出一次。
type readyEvent struct {
	Event   string `json:"event"`
	Address string `json:"address"`
}

// statusEvent 在状态变化时发出。
type statusEvent struct {
	Event string `json:"event"`
	nodeStatus
}

// errorEvent 报告一条命令执行失败。
type errorEvent struct {
	Event   string `json:"event"`
	Command string `json:"command"`
	Message string `json:"message"`
}

// eventWriter 把事件逐行写到标准输出。
type eventWriter struct {
	mutex   sync.Mutex
	encoder *json.Encoder
}

func newEventWriter(output io.Writer) *eventWriter {
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)

	return &eventWriter{encoder: encoder}
}

func (writer *eventWriter) write(event any) {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()

	// 父进程已经退出时写入失败，标准输入会随后关闭并结束程序
	_ = writer.encoder.Encode(event)
}

// exitingInput 在标准输入关闭后开始计时，超时仍未停止就退出进程。
type exitingInput struct {
	io.Reader
}

func (input exitingInput) Read(content []byte) (int, error) {
	size, err := input.Reader.Read(content)

	if err != nil {
		time.AfterFunc(exitTimeout, func() {
			os.Exit(1)
		})
	}

	return size, err
}

func main() {
	config := nodeConfig{}
	flag.StringVar(&config.stateDir, "state-dir", "", "保存登录信息的目录")
	flag.StringVar(&config.hostname, "hostname", "", "在 Tailscale 里显示的设备名")
	flag.StringVar(&config.controlURL, "control-url", "", "测试用的控制服务器地址")
	flag.BoolVar(&config.isVerbose, "verbose", false, "把 Tailscale 日志写到标准错误")
	flag.Parse()

	if err := run(config, exitingInput{Reader: os.Stdin}, os.Stdout); err != nil {
		log.Printf("[ERROR] %v", err)
		os.Exit(1)
	}
}

// run 启动转发和节点，标准输入关闭后停止并返回。
func run(config nodeConfig, input io.Reader, output io.Writer) error {
	if config.stateDir == "" || config.hostname == "" {
		return fmt.Errorf("缺少 state-dir 或 hostname: %w", errInvalidCommand)
	}

	if err := os.MkdirAll(config.stateDir, 0o700); err != nil {
		return fmt.Errorf("创建状态目录失败: %w", err)
	}

	relay, err := openLoopback()

	if err != nil {
		return err
	}

	defer relay.close()

	var finder *identityFinder
	device := newUDPDevice(func(source netip.AddrPort, localPort uint16, payload []byte) {
		if localPort == identityPort {
			finder.receive(source, payload)

			return
		}

		relay.receiveFromTailnet(source, localPort, payload)
	})
	finder = newIdentityFinder(device.sendDatagram)
	relay.send = device.sendDatagram
	node, err := startNode(config, device, finder)

	if err != nil {
		return err
	}

	defer node.close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	writer := newEventWriter(output)
	writer.write(readyEvent{
		Event:   "ready",
		Address: relay.localAddress(),
	})

	go func() {
		_ = relay.serve()
	}()

	go node.watch(ctx, newReporter(relay, writer))

	return readCommands(ctx, input, relay, node, writer)
}

// newReporter 返回状态处理函数，内容没有变化时不重复报告。
func newReporter(relay *loopback, writer *eventWriter) func(nodeStatus, localNetwork) {
	var reported nodeStatus

	return func(status nodeStatus, network localNetwork) {
		relay.updateNetwork(network)

		if reflect.DeepEqual(status, reported) {
			return
		}

		reported = status
		writer.write(statusEvent{
			Event:      "status",
			nodeStatus: status,
		})
	}
}

// readCommands 逐行执行父进程的命令，标准输入关闭后返回。
func readCommands(ctx context.Context, input io.Reader, relay *loopback, node *tailnetNode, writer *eventWriter) error {
	scanner := bufio.NewScanner(input)

	for scanner.Scan() {
		received := command{}
		err := json.Unmarshal(scanner.Bytes(), &received)

		if err == nil {
			err = runCommand(ctx, received, relay, node)
		}

		if err != nil {
			writer.write(errorEvent{
				Event:   "error",
				Command: received.Name,
				Message: err.Error(),
			})
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("读取命令失败: %w", err)
	}

	return nil
}

// runCommand 执行一条命令。
func runCommand(ctx context.Context, received command, relay *loopback, node *tailnetNode) error {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	switch received.Name {
	case "allow":
		id, err := parseToken(received.Token)

		if err != nil {
			return err
		}

		return relay.allowClient(id, received.Port)
	case "revoke":
		id, err := parseToken(received.Token)

		if err != nil {
			return err
		}

		relay.revokeClient(id)

		return nil
	case "identity":
		if !isValidIdentity(received.deviceIdentity) {
			return fmt.Errorf("设备身份格式不对: %w", errInvalidCommand)
		}

		node.finder.setSelf(received.deviceIdentity, received.Blocked)

		return nil
	case "interfaces":
		node.useInterfaces(received.realInterfaces)

		return nil
	case "forget":
		node.finder.forget(received.DeviceID)

		return nil
	case "scan":
		node.finder.scan()

		return nil
	case "login":
		return node.startLogin(ctx)
	case "logout":
		return node.logout(ctx)
	default:
		return fmt.Errorf("%q: %w", received.Name, errInvalidCommand)
	}
}

// parseToken 解析十六进制令牌。
func parseToken(text string) (token, error) {
	content, err := hex.DecodeString(text)

	if err != nil || len(content) != tokenSize {
		return token{}, fmt.Errorf("令牌格式不对: %w", errInvalidCommand)
	}

	return token(content), nil
}
