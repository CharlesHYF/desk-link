// Sunshine 包测试共用的目录、端口与替身辅助函数
// 创建日期：2026-12-04
// 修改日期：2026-12-13

package sunshine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// reserveBaseChildEnv 非空时测试二进制作为另一个测试进程运行，锁定一个基准端口后等待标准输入关闭。
const reserveBaseChildEnv = "DESKLINK_TEST_RESERVE_BASE_CHILD"

// firstTestCandidateBase 是测试候选基准端口的起点，避开其他进程出站连接随机占用的临时端口。
const firstTestCandidateBase = 21989

// linuxEphemeralPortStart 是 Linux 默认临时端口段的起点，macOS 与 Windows 的起点 49152 更高。
const linuxEphemeralPortStart = 32768

// errNoReservableBase 表示全部候选基准端口都被其他测试进程锁定或端口被占用。
var errNoReservableBase = errors.New("没有可锁定的空闲候选基准端口")

// newTestLayout 在临时目录的 DeskLink/sunshine 下创建配置目录布局。
func newTestLayout(t *testing.T) Layout {
	t.Helper()

	layout, err := NewLayout(filepath.Join(t.TempDir(), "DeskLink", "sunshine"))
	require.NoError(t, err)

	return layout
}

// pickFreeBase 返回本进程锁定且整组端口真实空闲的候选基准端口，测试结束时释放锁。
func pickFreeBase(t *testing.T) int {
	t.Helper()

	base, release, err := reserveFreeBase()

	if errors.Is(err, errNoReservableBase) {
		t.Skip("本机没有空闲的候选端口组")
	}

	require.NoError(t, err)
	t.Cleanup(release)

	return base
}

// testCandidateBases 返回测试使用的候选基准端口，间隔与数量同 ports.CandidateBases，整组端口低于各系统临时端口段。
func testCandidateBases() []int {
	bases := make([]int, 0, ports.CandidateCount)

	for index := range ports.CandidateCount {
		bases = append(bases, firstTestCandidateBase+index*ports.CandidateStep)
	}

	return bases
}

// reserveFreeBase 按候选顺序锁定第一个未被其他测试进程锁定且整组端口空闲的基准端口，返回释放锁的函数。
// 并行运行的测试进程都从同一组候选里选端口，只探测空闲会在替身监听前被另一个进程选中同一组。
func reserveFreeBase() (int, func(), error) {
	for _, base := range testCandidateBases() {
		portSet, err := ports.DerivePortSet(base)

		if err != nil {
			return 0, nil, err
		}

		release, isLocked, err := lockTestBase(base)

		if err != nil {
			return 0, nil, err
		}

		if !isLocked {
			continue
		}

		if IsPortSetFree(portSet) {
			return base, release, nil
		}

		release()
	}

	return 0, nil, errNoReservableBase
}

// getTestBaseLockPath 返回基准端口在系统临时目录下的锁文件路径，同一用户的全部测试进程共用。
func getTestBaseLockPath(base int) string {
	return filepath.Join(os.TempDir(), "desklink-sunshine-test-base-"+strconv.Itoa(base)+".lock")
}

// newFakeManager 用带 assets/apps.json 的测试二进制副本作为 Sunshine 替身创建 Manager，端口只允许使用 freeBase。
// 用例结束时停止替身进程，断言失败提前返回时也不会残留进程占用端口。
func newFakeManager(t *testing.T, mode string, freeBase int) *Manager {
	t.Helper()

	t.Setenv(fakeModeEnv, mode)

	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")

	manager, err := NewManager(Options{
		BinaryPath:   fakeBinaryPath,
		ConfigDir:    configDir,
		StartTimeout: 15 * time.Second,
		StopTimeout:  2 * time.Second,
		IsPortSetFree: func(portSet ports.PortSet) bool {
			return portSet.Base == freeBase && IsPortSetFree(portSet)
		},
		CandidateBases: testCandidateBases(),
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = manager.Stop(context.Background())
	})

	return manager
}

// readFakeRecords 读取替身记录的每次调用。
func readFakeRecords(t *testing.T, layout Layout) []fakeRecord {
	t.Helper()

	file, err := os.Open(filepath.Join(layout.ConfigDir(), "fake-record.jsonl"))
	require.NoError(t, err)

	defer func() {
		_ = file.Close()
	}()

	var records []fakeRecord

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		var record fakeRecord

		require.NoError(t, json.Unmarshal(scanner.Bytes(), &record))

		records = append(records, record)
	}

	return records
}

// derivePortSetForTest 推导端口组，供不方便直接引用 ports 的测试使用。
func derivePortSetForTest(base int) (ports.PortSet, error) {
	return ports.DerivePortSet(base)
}

// itoa 把端口转换为字符串。
func itoa(port int) string {
	return strconv.Itoa(port)
}

// runReserveBaseChild 锁定一个候选基准端口并把它写到标准输出，标准输入关闭后释放锁并退出。
func runReserveBaseChild() int {
	base, release, err := reserveFreeBase()

	if err != nil {
		fmt.Fprintln(os.Stderr, "锁定基准端口失败", err)

		return 1
	}

	defer release()

	fmt.Println(base)

	_, _ = io.Copy(io.Discard, os.Stdin)

	return 0
}

func TestPickFreeBaseSkipsBaseReservedByAnotherProcess(t *testing.T) {
	executablePath, err := os.Executable()
	require.NoError(t, err)

	command := exec.Command(executablePath)
	command.Env = append(os.Environ(), reserveBaseChildEnv+"=1")

	childInput, err := command.StdinPipe()
	require.NoError(t, err)

	childOutput, err := command.StdoutPipe()
	require.NoError(t, err)

	require.NoError(t, command.Start())

	t.Cleanup(func() {
		_ = childInput.Close()
		_ = command.Wait()
	})

	line, err := bufio.NewReader(childOutput).ReadString('\n')
	require.NoError(t, err)

	childBase, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)

	// 子进程已选定基准端口但还没有替身监听，模拟并行测试进程启动替身前的时间段
	base := pickFreeBase(t)

	assert.NotEqual(t, childBase, base, "其他测试进程已选定的基准端口不得再被选中")
}

func TestPickFreeBaseStaysBelowEphemeralPortRange(t *testing.T) {
	portSet, err := ports.DerivePortSet(pickFreeBase(t))
	require.NoError(t, err)

	assert.Less(t, portSet.TCP[3], linuxEphemeralPortStart, "测试端口组落入临时端口段时，其他进程的出站连接会占用其中端口")
}

func TestNewFakeManagerStopsProcessAfterTestEnds(t *testing.T) {
	var started *runningInstance

	t.Cleanup(func() {
		if started != nil && !started.isExited() {
			abortProcess(started)
		}
	})

	t.Run("启动后没有调用停止", func(t *testing.T) {
		manager := newFakeManager(t, "ok", pickFreeBase(t))

		_, err := manager.Start(context.Background())
		require.NoError(t, err)

		started = manager.current
	})

	require.NotNil(t, started)
	assert.True(t, started.isExited(), "用例结束后替身进程必须已退出，不得残留占用端口")
}
