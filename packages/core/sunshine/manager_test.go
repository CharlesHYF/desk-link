// Sunshine 实例管理器的启动、停止与健康检查单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-13

package sunshine

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
	assert.Equal(t, ports.CandidateBases(), manager.options.CandidateBases)
}

func TestDefaultStartTimeoutCoversSlowEncoderProbe(t *testing.T) {
	// 实机 Windows x64 上 Sunshine 编码器探测耗时约 35 秒，探测结束后才开始监听
	measuredEncoderProbe := 35 * time.Second

	assert.GreaterOrEqual(t, defaultStartTimeout, 2*measuredEncoderProbe, "启动等待需覆盖慢机器的编码器探测并留余量")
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

func TestIsReusedLastBaseReflectsPreviousSavedBase(t *testing.T) {
	base := pickFreeBase(t)
	manager := newFakeManager(t, "ok", base)

	assert.False(t, manager.IsReusedLastBase(), "从未启动时为 false")

	_, err := manager.Start(context.Background())
	require.NoError(t, err)
	assert.False(t, manager.IsReusedLastBase(), "首次启动没有上次记录")
	require.NoError(t, manager.Stop(context.Background()))

	_, err = manager.Start(context.Background())
	require.NoError(t, err)
	assert.True(t, manager.IsReusedLastBase(), "第二次启动沿用上次记录的基准端口")
	require.NoError(t, manager.Stop(context.Background()))
}

func TestIsReusedLastBaseIsFalseWhenFallingBack(t *testing.T) {
	base := pickFreeBase(t)
	manager := newFakeManager(t, "ok", base)

	require.NoError(t, manager.Layout().EnsureDirs())
	require.NoError(t, manager.Layout().SaveInstance(Instance{
		Username: InstanceUsername,
		Password: "existing-password",
		LastBase: 51000,
	}))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	assert.False(t, manager.IsReusedLastBase(), "上次端口被占用回退到其他候选时不算沿用")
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

// prepareCredentialsManager 写好配置并生成实例信息，返回可直接调用 writeCredentials 的 Manager 与实例。
func prepareCredentialsManager(t *testing.T, mode string, binaryPath string) (*Manager, Instance) {
	t.Helper()

	t.Setenv(fakeModeEnv, mode)

	manager, err := NewManager(Options{
		BinaryPath: binaryPath,
		ConfigDir:  filepath.Join(t.TempDir(), "DeskLink", "sunshine"),
	})
	require.NoError(t, err)

	instance, err := manager.Layout().LoadOrCreateInstance()
	require.NoError(t, err)
	require.NoError(t, manager.Layout().WriteConfig(pickFreeBase(t)))

	return manager, instance
}

func TestWriteCredentialsRunsInBinaryDirectory(t *testing.T) {
	manager, instance := prepareCredentialsManager(t, "ok", fakeBinaryPath)

	require.NoError(t, manager.writeCredentials(context.Background(), instance))

	content, err := os.ReadFile(manager.Layout().StateFile())
	require.NoError(t, err)
	assert.NotEmpty(t, content)
	assert.FileExists(t, manager.Layout().AppsFile(), "默认应用清单由可执行文件目录下的 assets 复制而来")

	records := readFakeRecords(t, manager.Layout())
	require.Len(t, records, 1)
	assertSameDirectory(t, filepath.Dir(fakeBinaryPath), records[0].Dir)
}

func TestWriteCredentialsFailsWhenAssetsMissingNextToBinary(t *testing.T) {
	binaryPath, err := installFakeBinary(t.TempDir(), false)
	require.NoError(t, err)

	manager, instance := prepareCredentialsManager(t, "ok", binaryPath)

	err = manager.writeCredentials(context.Background(), instance)

	require.ErrorIs(t, err, ErrCredentialsFailed)
	assert.Contains(t, err.Error(), "Failed to apply config")
	assert.NotContains(t, err.Error(), instance.Password, "错误信息不得包含密码")
	assert.NoFileExists(t, manager.Layout().StateFile())
}

func TestWriteCredentialsFailsWhenCredentialsFileNotWritten(t *testing.T) {
	manager, instance := prepareCredentialsManager(t, "creds-silent", fakeBinaryPath)

	err := manager.writeCredentials(context.Background(), instance)

	require.ErrorIs(t, err, ErrCredentialsFailed)
	assert.Contains(t, err.Error(), "凭据文件未生成")
	assert.NotContains(t, err.Error(), instance.Password, "错误信息不得包含密码")
	assert.NoFileExists(t, manager.Layout().StateFile())
}

func TestWriteCredentialsFailsWhenCredentialsFileEmpty(t *testing.T) {
	manager, instance := prepareCredentialsManager(t, "ok", fakeBinaryPath)

	require.NoError(t, os.WriteFile(manager.Layout().StateFile(), nil, 0o600))

	err := manager.verifyCredentialsFile("")

	require.ErrorIs(t, err, ErrCredentialsFailed)
	assert.NotContains(t, err.Error(), instance.Password)
}

func TestStartSpawnsInBinaryDirectory(t *testing.T) {
	manager := newFakeManager(t, "ok", pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	defer func() {
		_ = manager.Stop(context.Background())
	}()

	records := readFakeRecords(t, manager.Layout())
	require.Len(t, records, 2)

	for _, record := range records {
		assertSameDirectory(t, filepath.Dir(fakeBinaryPath), record.Dir)
	}
}

// assertSameDirectory 解析符号链接后比较两个目录是否相同，兼容 macOS 的 /var 与 /private/var。
func assertSameDirectory(t *testing.T, want string, got string) {
	t.Helper()

	wantResolved, err := filepath.EvalSymlinks(want)
	require.NoError(t, err)

	gotResolved, err := filepath.EvalSymlinks(got)
	require.NoError(t, err)

	assert.Equal(t, wantResolved, gotResolved)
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
	assert.Equal(t, fakePairingID, pairings[0].PairingID)

	require.NoError(t, client.SubmitPin(ctx, SubmitPinRequest{PairingID: pairings[0].PairingID, PIN: "4321", Name: "Control Mac"}))

	pinLog, err := os.ReadFile(filepath.Join(manager.Layout().ConfigDir(), "fake-pins.jsonl"))
	require.NoError(t, err)

	var submitted map[string]string

	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(string(pinLog))), &submitted))
	assert.Equal(t, map[string]string{"pairing_id": fakePairingID, "pin": "4321", "name": "Control Mac"}, submitted)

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

// errFakeService 是假服务控制返回的固定错误。
var errFakeService = errors.New("假服务控制失败")

// fakeServiceControl 记录调用顺序、每次调用时替身的调用记录数与 Start 时刻的配置文件内容，可选拉起测试替身冒充服务进程。
type fakeServiceControl struct {
	mutex          sync.Mutex
	calls          []string
	recordCounts   []int
	layout         Layout
	isServing      bool
	startErr       error
	stopErr        error
	isStopBlocking bool
	configAtStart  string
	hasConfig      bool
	child          *exec.Cmd
	children       []*exec.Cmd
}

// Start 记录调用与此刻的配置文件，isServing 为 true 时用测试二进制替身冒充服务进程。
func (control *fakeServiceControl) Start(_ context.Context) error {
	control.mutex.Lock()
	defer control.mutex.Unlock()

	control.calls = append(control.calls, "start")
	control.recordCounts = append(control.recordCounts, countFakeRecords(control.layout))

	content, err := os.ReadFile(control.layout.ConfigFile())

	control.hasConfig = err == nil
	control.configAtStart = string(content)

	if control.startErr != nil {
		return control.startErr
	}

	if !control.isServing {
		return nil
	}

	return control.spawnChild()
}

// Stop 记录调用并结束替身进程，isStopBlocking 为 true 时阻塞到 ctx 结束。
func (control *fakeServiceControl) Stop(ctx context.Context) error {
	control.mutex.Lock()

	control.calls = append(control.calls, "stop")
	control.recordCounts = append(control.recordCounts, countFakeRecords(control.layout))
	child := control.child
	control.child = nil

	control.mutex.Unlock()

	// 模拟服务停止卡住时仍保留替身进程，交给测试清理时的 Stop 结束，避免进程残留
	if control.isStopBlocking {
		<-ctx.Done()

		control.mutex.Lock()
		control.child = child
		control.mutex.Unlock()

		return ctx.Err()
	}

	if child != nil {
		_ = child.Process.Kill()
		_ = child.Wait()
	}

	return control.stopErr
}

// Name 返回测试用服务名。
func (control *fakeServiceControl) Name() string {
	return "fake-sunshine-service"
}

// countExitedChildren 统计已经退出并被回收的替身进程数。
func (control *fakeServiceControl) countExitedChildren() int {
	control.mutex.Lock()
	defer control.mutex.Unlock()

	exitedCount := 0

	for _, child := range control.children {
		if child.ProcessState != nil {
			exitedCount++
		}
	}

	return exitedCount
}

// spawnChild 写入替身需要的凭据文件后启动测试二进制，行为等同服务被拉起。
func (control *fakeServiceControl) spawnChild() error {
	instance, err := control.layout.LoadOrCreateInstance()

	if err != nil {
		return err
	}

	state, err := json.Marshal(fakeState{Username: instance.Username, Password: instance.Password})

	if err != nil {
		return err
	}

	if err := os.WriteFile(control.layout.StateFile(), state, 0o600); err != nil {
		return err
	}

	binaryPath, err := os.Executable()

	if err != nil {
		return err
	}

	command := exec.Command(binaryPath, control.layout.ConfigFile())
	command.Env = append(os.Environ(), fakeModeEnv+"=ok")

	if err := command.Start(); err != nil {
		return err
	}

	control.child = command
	control.children = append(control.children, command)

	return nil
}

// getCalls 返回调用顺序的副本。
func (control *fakeServiceControl) getCalls() []string {
	control.mutex.Lock()
	defer control.mutex.Unlock()

	return append([]string(nil), control.calls...)
}

// getRecordCounts 返回每次服务控制调用发生时替身调用记录数的副本。
func (control *fakeServiceControl) getRecordCounts() []int {
	control.mutex.Lock()
	defer control.mutex.Unlock()

	return append([]int(nil), control.recordCounts...)
}

// countFakeRecords 统计替身已记录的调用次数，记录文件不存在时为 0。
func countFakeRecords(layout Layout) int {
	content, err := os.ReadFile(filepath.Join(layout.ConfigDir(), "fake-record.jsonl"))

	if err != nil {
		return 0
	}

	return strings.Count(string(content), "\n")
}

// newServiceManager 创建服务模式的 Manager，BinaryPath 留空，端口只允许使用 freeBase。
func newServiceManager(t *testing.T, control *fakeServiceControl, freeBase int) *Manager {
	t.Helper()

	return newServiceManagerWithBinary(t, control, freeBase, "")
}

// newServiceManagerWithBinary 创建服务模式的 Manager，binaryPath 非空时 Manager 会用它执行 --creds。
func newServiceManagerWithBinary(t *testing.T, control *fakeServiceControl, freeBase int, binaryPath string) *Manager {
	t.Helper()

	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")

	manager, err := NewManager(Options{
		BinaryPath:     binaryPath,
		ConfigDir:      configDir,
		StartTimeout:   15 * time.Second,
		StopTimeout:    2 * time.Second,
		ServiceControl: control,
		IsPortSetFree: func(portSet ports.PortSet) bool {
			return portSet.Base == freeBase && IsPortSetFree(portSet)
		},
		CandidateBases: testCandidateBases(),
	})
	require.NoError(t, err)

	control.layout = manager.Layout()

	t.Cleanup(func() {
		_ = control.Stop(context.Background())
	})

	return manager
}

// newServiceManagerWithFakeBinary 创建服务模式的 Manager，BinaryPath 指向测试替身，--creds 按 mode 模式执行。
func newServiceManagerWithFakeBinary(t *testing.T, control *fakeServiceControl, freeBase int, mode string) *Manager {
	t.Helper()

	t.Setenv(fakeModeEnv, mode)

	return newServiceManagerWithBinary(t, control, freeBase, fakeBinaryPath)
}

func TestServiceModeWritesConfigBeforeStartingService(t *testing.T) {
	base := pickFreeBase(t)
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManagerWithFakeBinary(t, control, base, "ok")

	portSet, err := manager.Start(context.Background())
	require.NoError(t, err)

	assert.Equal(t, base, portSet.Base)
	assert.Equal(t, []string{"stop", "start"}, control.getCalls(), "先清掉残留再启动")
	assert.Equal(t, []int{0, 1}, control.getRecordCounts(), "--creds 必须发生在 stop 之后、start 之前")
	assert.True(t, control.hasConfig, "启动服务前 sunshine.conf 必须已存在")
	assert.Contains(t, control.configAtStart, "port = "+strconv.Itoa(base)+"\n")
	assert.Contains(t, control.configAtStart, "bind_address = 127.0.0.1\n")
	assert.True(t, manager.IsRunning())
	require.NoError(t, manager.CheckHealth(context.Background()))

	instance, err := manager.Layout().LoadOrCreateInstance()
	require.NoError(t, err)
	assert.Equal(t, base, instance.LastBase)

	records := readFakeRecords(t, manager.Layout())
	require.Len(t, records, 2, "BinaryPath 非空时恰好执行一次 --creds，其余一条来自服务替身")
	assert.Equal(t, []string{manager.Layout().ConfigFile(), "--creds", instance.Username, instance.Password}, records[0].Args)
	assert.Equal(t, []string{manager.Layout().ConfigFile()}, records[1].Args, "服务由 ServiceControl 拉起，Manager 不直接启动进程")

	require.NoError(t, manager.Stop(context.Background()))
	assert.Equal(t, []string{"stop", "start", "stop"}, control.getCalls())
	assert.False(t, manager.IsRunning())
	require.ErrorIs(t, manager.Stop(context.Background()), ErrNotRunning)
}

func TestServiceModeDoesNotStartServiceWhenCredentialsFail(t *testing.T) {
	control := &fakeServiceControl{}
	manager := newServiceManagerWithFakeBinary(t, control, pickFreeBase(t), "creds-fail")

	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, ErrCredentialsFailed)
	assert.Contains(t, err.Error(), "cannot save credentials")

	instance, loadErr := manager.Layout().LoadOrCreateInstance()
	require.NoError(t, loadErr)
	assert.NotContains(t, err.Error(), instance.Password, "错误信息不得包含密码")
	assert.Equal(t, []string{"stop"}, control.getCalls(), "--creds 失败时只清残留，不启动服务")
	assert.False(t, manager.IsRunning())

	t.Setenv(fakeModeEnv, "ok")

	control.isServing = true

	_, err = manager.Start(context.Background())
	require.NoError(t, err, "--creds 失败后允许重新启动")
	assert.True(t, manager.IsRunning())
}

func TestServiceModeSkipsCredentialsWhenStopResidueFails(t *testing.T) {
	control := &fakeServiceControl{stopErr: errFakeService}
	manager := newServiceManagerWithFakeBinary(t, control, pickFreeBase(t), "ok")

	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, ErrServiceControlFailed)
	assert.Equal(t, []string{"stop"}, control.getCalls())
	assert.Zero(t, countFakeRecords(manager.Layout()), "旧实例没有停掉时不写凭据")
}

func TestServiceModeSkipsCredentialsWhenBinaryPathEmpty(t *testing.T) {
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManager(t, control, pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{"stop", "start"}, control.getCalls())
	assert.Equal(t, []int{0, 0}, control.getRecordCounts(), "BinaryPath 为空时服务启动前没有任何 --creds 调用")
	assert.True(t, manager.IsRunning())

	records := readFakeRecords(t, manager.Layout())
	require.Len(t, records, 1, "只有服务替身自己的一条启动记录")
	assert.Equal(t, []string{manager.Layout().ConfigFile()}, records[0].Args)
}

func TestServiceModeDoesNotStartServiceWhenWriteConfigFails(t *testing.T) {
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManager(t, control, pickFreeBase(t))

	require.NoError(t, manager.Layout().EnsureDirs())
	require.NoError(t, manager.Layout().SaveInstance(Instance{Username: InstanceUsername, Password: "existing-password"}))
	require.NoError(t, os.Mkdir(manager.Layout().ConfigFile(), 0o700), "配置文件位置被目录占用，写入必然失败")

	_, err := manager.Start(context.Background())

	require.Error(t, err)
	assert.Empty(t, control.getCalls(), "写配置失败时既不清残留也不启动服务")
	assert.False(t, manager.IsRunning())
}

func TestServiceModeStartFailureIsWrappedAndStateResets(t *testing.T) {
	control := &fakeServiceControl{startErr: errFakeService}
	manager := newServiceManager(t, control, pickFreeBase(t))

	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, errFakeService)
	require.ErrorIs(t, err, ErrServiceControlFailed)
	assert.Contains(t, err.Error(), "fake-sunshine-service")
	assert.False(t, manager.IsRunning())

	control.startErr = nil
	control.isServing = true

	_, err = manager.Start(context.Background())
	require.NoError(t, err, "启动失败后允许重新启动")
	assert.True(t, manager.IsRunning())
}

func TestServiceModeClearsResidueFailureBlocksStart(t *testing.T) {
	control := &fakeServiceControl{stopErr: errFakeService}
	manager := newServiceManager(t, control, pickFreeBase(t))

	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, errFakeService)
	require.ErrorIs(t, err, ErrServiceControlFailed)
	assert.Equal(t, []string{"stop"}, control.getCalls(), "清残留失败时不启动服务")
	assert.False(t, manager.IsRunning())
}

func TestServiceModeHealthTimeoutStopsServiceAndExplainsLogs(t *testing.T) {
	control := &fakeServiceControl{}
	manager := newServiceManager(t, control, pickFreeBase(t))
	manager.options.StartTimeout = 600 * time.Millisecond

	began := time.Now()
	_, err := manager.Start(context.Background())

	require.ErrorIs(t, err, ErrStartTimeout)
	assert.Contains(t, err.Error(), "fake-sunshine-service")
	assert.Contains(t, err.Error(), "查看 Sunshine 服务日志")
	assert.Contains(t, err.Error(), manager.Layout().LogFile())
	assert.Equal(t, []string{"stop", "start", "stop"}, control.getCalls(), "超时后必须停止服务")
	assert.Less(t, time.Since(began), 5*time.Second)
	assert.False(t, manager.IsRunning())

	instance, loadErr := manager.Layout().LoadOrCreateInstance()
	require.NoError(t, loadErr)
	assert.Zero(t, instance.LastBase, "没有启动成功时不记录端口")
}

func TestServiceModeHonorsContextCancel(t *testing.T) {
	control := &fakeServiceControl{}
	manager := newServiceManager(t, control, pickFreeBase(t))

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	_, err := manager.Start(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, []string{"stop", "start", "stop"}, control.getCalls(), "ctx 到期后同样停止服务")
	assert.False(t, manager.IsRunning())
}

func TestServiceModeRejectsSecondStart(t *testing.T) {
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManager(t, control, pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	_, err = manager.Start(context.Background())

	require.ErrorIs(t, err, ErrAlreadyRunning)
	assert.Equal(t, []string{"stop", "start"}, control.getCalls())
}

func TestServiceModeCheckHealthReportsUnhealthyAfterServiceDies(t *testing.T) {
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManager(t, control, pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(manager.Layout().ConfigDir(), "fake-crash"), nil, 0o600))

	assert.Eventually(t, func() bool {
		return errors.Is(manager.CheckHealth(context.Background()), ErrUnhealthy)
	}, 5*time.Second, 100*time.Millisecond)
}

func TestServiceModeStopFailureIsWrappedAndStateResets(t *testing.T) {
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManager(t, control, pickFreeBase(t))

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	control.stopErr = errFakeService

	err = manager.Stop(context.Background())

	require.ErrorIs(t, err, errFakeService)
	require.ErrorIs(t, err, ErrServiceControlFailed)
	assert.False(t, manager.IsRunning())
}

func TestServiceModeSetOutputNameRestartsServiceWithOutputName(t *testing.T) {
	base := pickFreeBase(t)
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManager(t, control, base)

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	assert.NotContains(t, control.configAtStart, "output_name", "初次启动未指定显示器")

	require.NoError(t, manager.SetOutputName(context.Background(), "69733250"))

	assert.Equal(t, []string{"stop", "start", "stop", "stop", "start"}, control.getCalls(), "重启先停止服务再启动，Start 内部会再清一次残留")
	assert.Contains(t, control.configAtStart, "output_name = 69733250\n", "服务重启时配置必须已含新显示器")
	assert.True(t, manager.IsRunning())
	require.NoError(t, manager.CheckHealth(context.Background()))
}

func TestServiceModeStopHonorsStopTimeout(t *testing.T) {
	control := &fakeServiceControl{isServing: true}
	manager := newServiceManager(t, control, pickFreeBase(t))
	manager.options.StopTimeout = 300 * time.Millisecond

	_, err := manager.Start(context.Background())
	require.NoError(t, err)

	control.isStopBlocking = true

	began := time.Now()
	err = manager.Stop(context.Background())

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(began), 3*time.Second)

	control.isStopBlocking = false
}

func TestServiceModeStopTimeoutLeavesNoFakeProcessAfterCleanup(t *testing.T) {
	control := &fakeServiceControl{isServing: true}

	t.Run("停止超时", func(t *testing.T) {
		manager := newServiceManager(t, control, pickFreeBase(t))
		manager.options.StopTimeout = 300 * time.Millisecond

		_, err := manager.Start(context.Background())
		require.NoError(t, err)

		control.isStopBlocking = true

		require.ErrorIs(t, manager.Stop(context.Background()), context.DeadlineExceeded)

		control.isStopBlocking = false
	})

	control.mutex.Lock()
	child := control.child
	control.mutex.Unlock()

	assert.Nil(t, child, "清理后不再持有替身进程")
	assert.Equal(t, 1, control.countExitedChildren(), "停止超时后替身进程仍要在测试清理时退出，否则 Windows 上删不掉测试二进制")
}

func TestNewManagerServiceModeAllowsEmptyBinaryButValidatesGivenPath(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")
	control := &fakeServiceControl{}

	_, err := NewManager(Options{ConfigDir: configDir, ServiceControl: control})
	require.NoError(t, err)

	_, err = NewManager(Options{BinaryPath: filepath.Join(t.TempDir(), "missing"), ConfigDir: configDir, ServiceControl: control})
	require.ErrorIs(t, err, ErrBinaryInvalid)

	_, err = NewManager(Options{BinaryPath: "sunshine", ConfigDir: configDir, ServiceControl: control})
	require.ErrorIs(t, err, ErrBinaryInvalid)

	_, err = NewManager(Options{ConfigDir: filepath.Join(t.TempDir(), "plain"), ServiceControl: control})
	require.ErrorIs(t, err, ErrConfigDirInvalid)
}

func TestNewManagerWithoutServiceControlStillRequiresBinary(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")

	_, err := NewManager(Options{ConfigDir: configDir})

	require.ErrorIs(t, err, ErrBinaryInvalid)
}

func TestNewManagerAppliesConfigFileOverride(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")
	configFile := filepath.Join(t.TempDir(), "DeskLink", "sunshine", "config", "sunshine.conf")

	manager, err := NewManager(Options{ServiceControl: &fakeServiceControl{}, ConfigDir: configDir, ConfigFile: configFile})

	require.NoError(t, err)
	assert.Equal(t, configFile, manager.Layout().ConfigFile())
	assert.Equal(t, configDir, manager.Layout().ConfigDir())
	assert.Equal(t, filepath.Join(configDir, "sunshine_state.json"), manager.Layout().StateFile(), "状态文件仍在配置目录")
}

func TestNewManagerRejectsInvalidConfigFile(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")

	cases := []struct {
		name       string
		configFile string
	}{
		{name: "相对路径", configFile: "config/sunshine.conf"},
		{name: "不属于 DeskLink", configFile: filepath.Join(t.TempDir(), "sunshine", "config", "sunshine.conf")},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			manager, err := NewManager(Options{ServiceControl: &fakeServiceControl{}, ConfigDir: configDir, ConfigFile: testCase.configFile})

			require.ErrorIs(t, err, ErrConfigDirInvalid)
			assert.Nil(t, manager)
		})
	}
}

func TestServiceModeWritesConfigToConfigFileOverride(t *testing.T) {
	base := pickFreeBase(t)
	root := filepath.Join(t.TempDir(), "DeskLink")
	configDir := filepath.Join(root, "sunshine")
	configFile := filepath.Join(root, "install", "sunshine", "config", "sunshine.conf")
	control := &fakeServiceControl{isServing: true}

	manager, err := NewManager(Options{
		ConfigDir:      configDir,
		ConfigFile:     configFile,
		StartTimeout:   15 * time.Second,
		StopTimeout:    2 * time.Second,
		ServiceControl: control,
		IsPortSetFree: func(portSet ports.PortSet) bool {
			return portSet.Base == base && IsPortSetFree(portSet)
		},
		CandidateBases: testCandidateBases(),
	})
	require.NoError(t, err)

	control.layout = manager.Layout()

	t.Cleanup(func() {
		_ = control.Stop(context.Background())
	})

	_, err = manager.Start(context.Background())
	require.NoError(t, err)

	content, err := os.ReadFile(configFile)
	require.NoError(t, err, "sunshine.exe 读取的位置必须有 conf")
	assert.Contains(t, string(content), "port = "+strconv.Itoa(base)+"\n")
	assert.Contains(t, string(content), "bind_address = 127.0.0.1\n")
	assert.Contains(t, string(content), "file_state = "+filepath.Join(configDir, "sunshine_state.json")+"\n", "状态文件仍写配置目录下的绝对路径")
	assert.Equal(t, string(content), control.configAtStart, "启动服务时 conf 已写好")
	assert.NoFileExists(t, filepath.Join(configDir, "sunshine.conf"), "默认位置不再生成 conf")
	assert.FileExists(t, filepath.Join(configDir, "desklink-instance.json"))
}
