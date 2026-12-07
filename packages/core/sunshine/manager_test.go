// Sunshine 实例管理器的启动、停止与健康检查单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package sunshine

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

func TestNewManagerValidatesBinaryAndConfigDir(t *testing.T) {
	binaryPath, err := os.Executable()
	require.NoError(t, err)

	validDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")

	cases := []struct {
		name    string
		options Options
		wantErr error
	}{
		{name: "二进制为空", options: Options{ConfigDir: validDir}, wantErr: ErrBinaryInvalid},
		{name: "二进制是相对路径", options: Options{BinaryPath: "sunshine", ConfigDir: validDir}, wantErr: ErrBinaryInvalid},
		{name: "二进制不存在", options: Options{BinaryPath: filepath.Join(t.TempDir(), "missing"), ConfigDir: validDir}, wantErr: ErrBinaryInvalid},
		{name: "二进制是目录", options: Options{BinaryPath: t.TempDir(), ConfigDir: validDir}, wantErr: ErrBinaryInvalid},
		{name: "配置目录不属于 DeskLink", options: Options{BinaryPath: binaryPath, ConfigDir: filepath.Join(t.TempDir(), ".config", "sunshine")}, wantErr: ErrConfigDirInvalid},
		{name: "配置目录为空", options: Options{BinaryPath: binaryPath}, wantErr: ErrConfigDirInvalid},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manager, err := NewManager(testCase.options)

			require.ErrorIs(t, err, testCase.wantErr)
			assert.Nil(t, manager)
		})
	}

	manager, err := NewManager(Options{BinaryPath: binaryPath, ConfigDir: validDir})
	require.NoError(t, err)
	assert.Equal(t, defaultStartTimeout, manager.options.StartTimeout)
	assert.Equal(t, defaultStopTimeout, manager.options.StopTimeout)
	assert.NotNil(t, manager.options.IsPortSetFree)
}

func TestNewManagerDoesNotCreateFiles(t *testing.T) {
	binaryPath, err := os.Executable()
	require.NoError(t, err)

	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")

	_, err = NewManager(Options{BinaryPath: binaryPath, ConfigDir: configDir})
	require.NoError(t, err)

	_, err = os.Stat(configDir)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestStartRunsIsolatedLoopbackInstance(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	base := pickFreeBase(t)
	manager := newFakeManager(t, "ok", base)

	portSet, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	assert.Equal(t, base, portSet.Base)
	assert.True(t, manager.IsRunning())
	require.NoError(t, manager.CheckHealth(context.Background()))

	runningPorts, isRunning := manager.PortSet()
	assert.True(t, isRunning)
	assert.Equal(t, portSet, runningPorts)

	layout := manager.Layout()

	config, err := os.ReadFile(layout.ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(config), "port = "+strconv.Itoa(base)+"\n")
	assert.Contains(t, string(config), "bind_address = 127.0.0.1\n")
	assert.Contains(t, string(config), "origin_web_ui_allowed = pc\n")

	records := readFakeRecords(t, layout)
	require.Len(t, records, 2)

	instance, err := layout.LoadOrCreateInstance()
	require.NoError(t, err)
	assert.Equal(t, []string{layout.ConfigFile(), "--creds", instance.Username, instance.Password}, records[0].Args)
	assert.Equal(t, []string{layout.ConfigFile()}, records[1].Args)

	for _, record := range records {
		assert.Equal(t, layout.HomeDir(), record.Home)
		assert.Equal(t, filepath.Join(layout.HomeDir(), ".config"), record.XDG)
	}

	entries, err := os.ReadDir(fakeHome)
	require.NoError(t, err)
	assert.Empty(t, entries, "不得写入调用者原本的 HOME 目录")
}

func TestStartListensOnlyOnLoopback(t *testing.T) {
	base := pickFreeBase(t)
	manager := newFakeManager(t, "ok", base)

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	for _, port := range []int{base, base + 1} {
		connection, err := net.DialTimeout("tcp", net.JoinHostPort(LoopbackHost, strconv.Itoa(port)), time.Second)
		require.NoError(t, err)
		require.NoError(t, connection.Close())
	}
}

func TestStartPersistsLastBaseAndReusesIt(t *testing.T) {
	base := pickFreeBase(t)
	manager := newFakeManager(t, "ok", base)

	first, err := manager.Start(context.Background())
	require.NoError(t, err)
	require.NoError(t, manager.Stop(context.Background()))

	instance, err := manager.Layout().LoadOrCreateInstance()
	require.NoError(t, err)
	assert.Equal(t, base, instance.LastBase)

	second, err := manager.Start(context.Background())
	require.NoError(t, err)
	require.NoError(t, manager.Stop(context.Background()))

	assert.Equal(t, first, second)

	reloaded, err := manager.Layout().LoadOrCreateInstance()
	require.NoError(t, err)
	assert.Equal(t, instance.Password, reloaded.Password, "重启后凭据保持不变")
}

func TestStartFallsBackWhenLastBaseBecomesBusy(t *testing.T) {
	base := pickFreeBase(t)
	manager := newFakeManager(t, "ok", base)

	require.NoError(t, manager.Layout().EnsureDirs())
	require.NoError(t, manager.Layout().SaveInstance(Instance{
		Username: InstanceUsername,
		Password: "existing-password",
		LastBase: 51000,
	}))

	portSet, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	assert.Equal(t, base, portSet.Base)
}

func TestStartRejectsSecondStart(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	_, err = manager.Start(context.Background())

	require.ErrorIs(t, err, ErrAlreadyRunning)
	assert.True(t, manager.IsRunning())
}

func TestStartFailsWhenNoPortSetIsFree(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))
	manager.options.IsPortSetFree = func(ports.PortSet) bool {
		return false
	}

	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, ports.ErrNoFreePortSet)
	assert.False(t, manager.IsRunning())
	assert.NoFileExists(t, manager.Layout().ConfigFile(), "没有可用端口时不写配置")
}

func TestStartFailsWhenCredentialsCommandFails(t *testing.T) {
	manager := newFakeManager(t, "creds-fail", pickFreeBase(t))

	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, ErrCredentialsFailed)
	assert.Contains(t, err.Error(), "cannot save credentials")

	instance, loadErr := manager.Layout().LoadOrCreateInstance()
	require.NoError(t, loadErr)
	assert.NotContains(t, err.Error(), instance.Password, "错误信息不得包含密码")
	assert.False(t, manager.IsRunning())
}

func TestStartFailsWhenProcessExitsEarly(t *testing.T) {
	manager := newFakeManager(t, "exit", pickFreeBase(t))

	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, ErrProcessExited)
	assert.Contains(t, err.Error(), "fatal: cannot bind port")
	assert.False(t, manager.IsRunning())

	require.ErrorIs(t, manager.Stop(context.Background()), ErrNotRunning)
}

func TestStartTimesOutAndKillsProcess(t *testing.T) {
	manager := newFakeManager(t, "silent", pickFreeBase(t))
	manager.options.StartTimeout = 600 * time.Millisecond

	began := time.Now()
	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, ErrStartTimeout)
	assert.Less(t, time.Since(began), 5*time.Second)
	assert.False(t, manager.IsRunning())
}

func TestStartHonorsContextCancel(t *testing.T) {
	manager := newFakeManager(t, "silent", pickFreeBase(t))

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	_, err := manager.Start(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.False(t, manager.IsRunning())
}

func TestStopEndsProcessAndFurtherCallsReportNotRunning(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	portSet, err := manager.Start(context.Background())
	require.NoError(t, err)

	require.NoError(t, manager.Stop(context.Background()))

	assert.False(t, manager.IsRunning())
	require.ErrorIs(t, manager.CheckHealth(context.Background()), ErrNotRunning)
	require.ErrorIs(t, manager.Stop(context.Background()), ErrNotRunning)

	_, isRunning := manager.PortSet()
	assert.False(t, isRunning)

	_, err = manager.NewClient()
	require.ErrorIs(t, err, ErrNotRunning)

	_, err = net.DialTimeout("tcp", net.JoinHostPort(LoopbackHost, strconv.Itoa(portSet.TCP[1])), 300*time.Millisecond)
	require.Error(t, err, "停止后端口应已释放")
}

func TestStopKillsProcessThatIgnoresTerminate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 没有 SIGTERM，直接结束进程")
	}

	manager := newFakeManager(t, "ignore-term", pickFreeBase(t))
	manager.options.StopTimeout = 500 * time.Millisecond

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	began := time.Now()
	require.NoError(t, manager.Stop(context.Background()))

	assert.GreaterOrEqual(t, time.Since(began), 400*time.Millisecond, "应先等待 StopTimeout")
	assert.Less(t, time.Since(began), 5*time.Second)
}

func TestStopHonorsContextCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 没有 SIGTERM，直接结束进程")
	}

	manager := newFakeManager(t, "ignore-term", pickFreeBase(t))
	manager.options.StopTimeout = time.Minute

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	began := time.Now()
	require.NoError(t, manager.Stop(ctx))
	assert.Less(t, time.Since(began), 5*time.Second)
}

func TestCheckHealthDetectsCrashedProcessAndAllowsRestart(t *testing.T) {
	base := pickFreeBase(t)
	manager := newFakeManager(t, "ok", base)

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(manager.Layout().ConfigDir(), "fake-crash"), nil, 0o600))

	assert.Eventually(t, func() bool {
		return !manager.IsRunning()
	}, 5*time.Second, 50*time.Millisecond)

	require.ErrorIs(t, manager.CheckHealth(context.Background()), ErrProcessExited)

	_, err = manager.NewClient()
	require.ErrorIs(t, err, ErrProcessExited)

	require.NoError(t, os.Remove(filepath.Join(manager.Layout().ConfigDir(), "fake-crash")))

	_, err = manager.Start(context.Background())
	require.NoError(t, err, "进程崩溃后允许直接重新启动")

	require.NoError(t, manager.Stop(context.Background()))
}

func TestStopAfterCrashSucceeds(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(manager.Layout().ConfigDir(), "fake-crash"), nil, 0o600))

	assert.Eventually(t, func() bool {
		return !manager.IsRunning()
	}, 5*time.Second, 50*time.Millisecond)

	require.NoError(t, manager.Stop(context.Background()))
}

func TestManagerClientTalksToRunningInstance(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	client, err := manager.NewClient()
	require.NoError(t, err)

	ctx := context.Background()

	info, err := client.GetServerInfo(ctx)
	require.NoError(t, err)
	assert.Equal(t, "DeskLink", info.Hostname)

	pairings, err := client.ListPendingPairings(ctx)
	require.NoError(t, err)
	require.Len(t, pairings, 1)
	assert.Equal(t, "pair-1", pairings[0].PairingID)

	require.NoError(t, client.SubmitPin(ctx, SubmitPinRequest{PairingID: pairings[0].PairingID, PIN: "4321", Name: "Control Mac"}))

	pinLog, err := os.ReadFile(filepath.Join(manager.Layout().ConfigDir(), "fake-pins.jsonl"))
	require.NoError(t, err)

	var submitted map[string]string

	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(string(pinLog))), &submitted))
	assert.Equal(t, map[string]string{"pairing_id": "pair-1", "pin": "4321", "name": "Control Mac"}, submitted)

	err = client.SubmitPin(ctx, SubmitPinRequest{PairingID: "unknown", PIN: "4321", Name: "Control Mac"})
	require.ErrorIs(t, err, ErrAPIRejected)

	clients, err := client.ListClients(ctx)
	require.NoError(t, err)
	require.Len(t, clients, 2)

	require.NoError(t, client.UnpairClient(ctx, "uuid-1"))

	clients, err = client.ListClients(ctx)
	require.NoError(t, err)
	assert.Equal(t, []PairedClient{{Name: "Phone", UUID: "uuid-2"}}, clients)

	require.NoError(t, client.UnpairAllClients(ctx))

	clients, err = client.ListClients(ctx)
	require.NoError(t, err)
	assert.Empty(t, clients)
}

func TestManagerClientRejectsWrongPassword(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	running, err := manager.getCurrent()
	require.NoError(t, err)

	wrong := NewClientForPorts(manager.Layout(), Instance{Username: InstanceUsername, Password: "wrong"}, running.portSet)

	err = wrong.UnpairAllClients(context.Background())

	require.ErrorIs(t, err, ErrAPIRejected)
}

func TestSetOutputNameRestartsRunningInstance(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	require.NoError(t, manager.SetOutputName(context.Background(), "69733250"))

	assert.True(t, manager.IsRunning())
	require.NoError(t, manager.CheckHealth(context.Background()))

	config, err := os.ReadFile(manager.Layout().ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(config), "output_name = 69733250\n")

	records := readFakeRecords(t, manager.Layout())
	require.Len(t, records, 4, "凭据与启动各两次")
	assert.Equal(t, []string{manager.Layout().ConfigFile()}, records[3].Args)
}

func TestSetOutputNameOnlyWritesConfigWhenNotRunning(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	require.NoError(t, manager.SetOutputName(context.Background(), "69733250"))

	assert.False(t, manager.IsRunning())

	config, err := os.ReadFile(manager.Layout().ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(config), "output_name = 69733250\n")

	_, err = os.Stat(filepath.Join(manager.Layout().ConfigDir(), "fake-record.jsonl"))
	assert.ErrorIs(t, err, os.ErrNotExist, "未运行时不得启动进程")

	_, err = manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	config, err = os.ReadFile(manager.Layout().ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(config), "output_name = 69733250\n", "后续启动沿用已设置的显示器")
}

func TestSetOutputNameRejectsNewline(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	err := manager.SetOutputName(context.Background(), "1\nupnp = on")

	require.ErrorIs(t, err, ErrConfigDirInvalid)
}

func TestSetOutputNameRestartsEvenWhenCallerContextIsCanceled(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, manager.SetOutputName(canceledCtx, "69733250"))

	assert.True(t, manager.IsRunning(), "调用方取消后 Sunshine 仍须重新启动")
	require.NoError(t, manager.CheckHealth(context.Background()))
}

func TestSetOutputNameRollsBackWhenRestartFails(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))
	allowPorts := manager.options.IsPortSetFree

	manager.options.IsPortSetFree = func(portSet ports.PortSet) bool {
		if manager.outputName == "bad-display" {
			return false
		}

		return allowPorts(portSet)
	}

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	err = manager.SetOutputName(context.Background(), "bad-display")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "已恢复原显示器")
	assert.True(t, manager.IsRunning(), "回滚后 Sunshine 必须重新运行")

	config, readErr := os.ReadFile(manager.Layout().ConfigFile())
	require.NoError(t, readErr)
	assert.NotContains(t, string(config), "bad-display")
}
