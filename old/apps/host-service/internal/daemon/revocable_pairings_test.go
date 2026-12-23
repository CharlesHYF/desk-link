// 待取消配对记录与服务重启、关停时清理残留连接码配对的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-08

package daemon

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// newDiscardLogger 创建不输出内容的日志器。
func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// readStoredRevocations 读取记录文件里的待取消配对编号。
func readStoredRevocations(t *testing.T, path string) []string {
	t.Helper()

	return newRevocablePairingStore(newDiscardLogger(), path).List()
}

func TestRevocablePairingStorePersistsAcrossReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", RevocablePairingsFileName)
	store := newRevocablePairingStore(newDiscardLogger(), path)

	require.NoError(t, store.Add("uuid-a", "uuid-b", "uuid-a", ""))
	require.NoError(t, store.Remove("uuid-b"))
	require.NoError(t, store.Remove("uuid-missing"))

	assert.Equal(t, []string{"uuid-a"}, readStoredRevocations(t, path), "重新读取文件后只剩未取消的编号")

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)

		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "记录文件只有所有者可读写")
	}

	entries, err := os.ReadDir(filepath.Dir(path))

	require.NoError(t, err)
	assert.Len(t, entries, 1, "原子写入后不留临时文件")
}

func TestRevocablePairingStoreSavesWhileFileIsBeingRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), RevocablePairingsFileName)
	store := newRevocablePairingStore(newDiscardLogger(), path)
	require.NoError(t, store.Add("uuid-seed"))

	var isReading atomic.Bool
	isReading.Store(true)
	readerDone := make(chan struct{})

	// Windows 上读取方打开记录文件期间改名覆盖会被拒绝，并发读取用来复现这种冲突
	go func() {
		defer close(readerDone)

		for isReading.Load() {
			_, _ = os.ReadFile(path)
		}
	}()

	for index := 0; index < 200; index++ {
		assert.NoError(t, store.Add("uuid-reading"), "读取方打开文件时添加记录仍要保存成功")
		assert.NoError(t, store.Remove("uuid-reading"), "读取方打开文件时删除记录仍要保存成功")
	}

	isReading.Store(false)
	<-readerDone

	assert.Equal(t, []string{"uuid-seed"}, readStoredRevocations(t, path), "并发读取结束后文件内容与内存记录一致")
}

func TestRevocablePairingStoreWithoutPathKeepsMemoryOnly(t *testing.T) {
	store := newRevocablePairingStore(newDiscardLogger(), "")

	require.NoError(t, store.Add("uuid-a"))
	assert.Equal(t, []string{"uuid-a"}, store.List())

	require.NoError(t, store.Remove("uuid-a"))
	assert.Empty(t, store.List())
}

func TestRevocablePairingStoreBacksUpCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), RevocablePairingsFileName)
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	output := &syncBuffer{}
	store := newRevocablePairingStore(slog.New(slog.NewTextHandler(output, nil)), path)

	assert.Empty(t, store.List(), "损坏的记录不产生任何待取消编号")
	assert.True(t, containsText(output, "已损坏"))

	backup, err := os.ReadFile(path + corruptFileSuffix)

	require.NoError(t, err)
	assert.Equal(t, "{not json", string(backup), "损坏的文件原样保留")

	require.NoError(t, store.Add("uuid-new"))
	assert.Equal(t, []string{"uuid-new"}, readStoredRevocations(t, path), "之后的记录写入新文件")
}

func TestCodeSessionPairingIsRecordedAfterPinSubmission(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-code-session"},
	}
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openCodeSession(t)

	assert.Empty(t, readStoredRevocations(t, fixture.options.RevocablePairingsPath), "提交 PIN 前没有待取消配对")

	fixture.submitCodeSessionPin(t, response, "Control Mac")

	assert.Equal(t, []string{"uuid-code-session"}, readStoredRevocations(t, fixture.options.RevocablePairingsPath), "提交 PIN 后立即写入记录文件")

	fixture.endCodeSession(t, response)

	assert.Empty(t, readStoredRevocations(t, fixture.options.RevocablePairingsPath), "会话结束取消成功后删除记录")
}

func TestSameAccountSessionPairingIsNotRecorded(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-same-account"},
	}
	stop := fixture.runFixture(t)

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().SubmitPairingPin(t.Context(), withSessionToken(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  response.GetSessionId(),
		Pin:        "1234",
		ClientName: "Control Mac",
	}, response.GetSessionToken()))

	require.NoError(t, err)
	assert.Empty(t, readStoredRevocations(t, fixture.options.RevocablePairingsPath), "同账号会话的配对不写入待取消记录")

	stop()

	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs(), "服务停止时进行中的同账号会话保留配对")
}

func TestStopServiceDuringCodeSessionRevokesItsPairing(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-same-account-control-mac"},
	}
	fixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-code-session"},
	}
	stop := fixture.runFixture(t)

	response := fixture.openCodeSession(t)
	fixture.submitCodeSessionPin(t, response, "Control Mac")

	stop()

	assert.Equal(t, []string{"uuid-code-session"}, fixture.instance.api.getUnpairedUUIDs(), "服务正常停止时先结束连接码会话并取消它新增的配对，同名的同账号配对保留")
	assert.Equal(t, 1, fixture.instance.api.getCloseCount(), "停止服务时关闭进行中的串流")
	assert.Empty(t, readStoredRevocations(t, fixture.options.RevocablePairingsPath), "取消成功后记录清空")
}

func TestRestartRevokesPairingLeftByFailedRevocation(t *testing.T) {
	firstFixture := newStreamFixture(t)
	firstFixture.options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	firstFixture.options.IsLANForwardingEnabled = true
	firstFixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-same-account-control-mac"},
	}
	firstFixture.instance.api.pairedAfterSubmit = []sunshine.PairedClient{
		{Name: "Control Mac", UUID: "uuid-code-session"},
	}
	firstFixture.instance.api.setUnpairError(errors.New("Sunshine 拒绝"))
	stopFirst := firstFixture.runFixture(t)

	response := firstFixture.openCodeSession(t)
	firstFixture.submitCodeSessionPin(t, response, "Control Mac")

	stopFirst()

	assert.Empty(t, firstFixture.instance.api.getUnpairedUUIDs(), "第一次运行里取消配对全部失败")
	assert.Equal(t, []string{"uuid-code-session"}, readStoredRevocations(t, firstFixture.options.RevocablePairingsPath), "取消失败的编号保留在记录文件里")

	firstFixture.instance.api.setUnpairError(nil)

	secondFixture := newStreamFixture(t)
	secondFixture.options.RevocablePairingsPath = firstFixture.options.RevocablePairingsPath
	secondFixture.instance.api = firstFixture.instance.api
	stopSecond := secondFixture.runFixture(t)
	defer stopSecond()

	waitUntil(t, "重启后取消残留配对", func() bool { return len(secondFixture.instance.api.getUnpairedUUIDs()) == 1 })

	assert.Equal(t, []string{"uuid-code-session"}, secondFixture.instance.api.getUnpairedUUIDs(), "重启后只取消记录里的配对，同账号配对不受影响")
	waitUntil(t, "取消后清空记录", func() bool {
		return len(readStoredRevocations(t, secondFixture.options.RevocablePairingsPath)) == 0
	})
}

func TestStartRevokesRecordedPairingsBeforeServing(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Office Mac", UUID: "uuid-same-account-office-mac"},
		{Name: "Office Mac", UUID: "uuid-leftover"},
	}
	require.NoError(t, newRevocablePairingStore(newDiscardLogger(), fixture.options.RevocablePairingsPath).Add("uuid-leftover", "uuid-already-gone"))

	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "启动后取消残留配对", func() bool { return len(fixture.instance.api.getUnpairedUUIDs()) == 1 })

	assert.Equal(t, []string{"uuid-leftover"}, fixture.instance.api.getUnpairedUUIDs(), "同名的同账号配对保留，Sunshine 里已不存在的编号不重复取消")
	waitUntil(t, "取消后清空记录", func() bool {
		return len(readStoredRevocations(t, fixture.options.RevocablePairingsPath)) == 0
	})
}

func TestStartKeepsRecordWhenRevocationFails(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Office Mac", UUID: "uuid-leftover"},
	}
	fixture.instance.api.setUnpairError(errors.New("Sunshine 拒绝"))
	require.NoError(t, newRevocablePairingStore(newDiscardLogger(), fixture.options.RevocablePairingsPath).Add("uuid-leftover"))

	stop := fixture.runFixture(t)
	waitUntil(t, "启动时记录取消失败", func() bool { return containsText(fixture.output, "取消残留的连接码配对失败") })
	stop()

	assert.Equal(t, []string{"uuid-leftover"}, readStoredRevocations(t, fixture.options.RevocablePairingsPath), "取消失败的编号保留，下次启动重试")
}

func TestStartWithCorruptRecordKeepsAllPairings(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.pairedClients = []sunshine.PairedClient{
		{Name: "Office Mac", UUID: "uuid-same-account-office-mac"},
	}
	require.NoError(t, os.WriteFile(fixture.options.RevocablePairingsPath, []byte("not json"), 0o600))

	stop := fixture.runFixture(t)
	waitUntil(t, "启动时记录文件损坏的日志", func() bool { return containsText(fixture.output, "已损坏") })
	stop()

	assert.Empty(t, fixture.instance.api.getUnpairedUUIDs(), "记录文件损坏时不取消任何配对")
	assert.Equal(t, 0, fixture.instance.api.getUnpairAllCount(), "记录文件损坏时也不取消全部配对")

	_, err := os.Stat(fixture.options.RevocablePairingsPath + corruptFileSuffix)

	assert.NoError(t, err, "损坏的记录文件被备份")
}
