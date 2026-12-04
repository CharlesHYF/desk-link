// Sunshine 包测试共用的目录、端口与替身辅助函数
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package sunshine

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// newTestLayout 在临时目录的 DeskLink/sunshine 下创建配置目录布局。
func newTestLayout(t *testing.T) Layout {
	t.Helper()

	layout, err := NewLayout(filepath.Join(t.TempDir(), "DeskLink", "sunshine"))
	require.NoError(t, err)

	return layout
}

// pickFreeBase 返回第一个整组端口真实空闲的候选基准端口。
func pickFreeBase(t *testing.T) int {
	t.Helper()

	for _, base := range ports.CandidateBases() {
		portSet, err := ports.DerivePortSet(base)
		require.NoError(t, err)

		if IsPortSetFree(portSet) {
			return base
		}
	}

	t.Skip("本机没有空闲的候选端口组")

	return 0
}

// newFakeManager 用测试二进制作为 Sunshine 替身创建 Manager，端口只允许使用 freeBase。
func newFakeManager(t *testing.T, mode string, freeBase int) *Manager {
	t.Helper()

	t.Setenv(fakeModeEnv, mode)

	binaryPath, err := os.Executable()
	require.NoError(t, err)

	configDir := filepath.Join(t.TempDir(), "DeskLink", "sunshine")

	manager, err := NewManager(Options{
		BinaryPath:   binaryPath,
		ConfigDir:    configDir,
		StartTimeout: 15 * time.Second,
		StopTimeout:  2 * time.Second,
		IsPortSetFree: func(portSet ports.PortSet) bool {
			return portSet.Base == freeBase && IsPortSetFree(portSet)
		},
	})
	require.NoError(t, err)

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
