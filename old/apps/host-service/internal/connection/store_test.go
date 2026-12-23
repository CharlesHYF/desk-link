// 设备记录 JSON 存储的读写、原子替换与损坏文件处理测试
// 创建日期：2026-12-05
// 修改日期：2026-12-10

package connection

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func newTestStore(t *testing.T) (*deviceStore, string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "state", "connection.json")

	return newDeviceStore(path, slog.New(slog.DiscardHandler)), path
}

func TestStoreTreatsMissingFileAsEmpty(t *testing.T) {
	store, _ := newTestStore(t)

	require.Equal(t, deviceRecord{}, store.getRecord("nodeABC"))
}

func TestStoreWritesDocumentedJsonWithOwnerOnlyPermission(t *testing.T) {
	store, path := newTestStore(t)

	require.NoError(t, store.updateRecord("nodeABC", func(record *deviceRecord) {
		record.IsPaired = true
	}))

	content, err := os.ReadFile(path)

	require.NoError(t, err)
	require.JSONEq(t, `{"devices":{"nodeABC":{"is_paired":true}}}`, string(content))

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)

		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestStoreReloadsRecordsFromFile(t *testing.T) {
	store, path := newTestStore(t)

	require.NoError(t, store.updateRecord("nodeABC", func(record *deviceRecord) {
		record.IsPaired = true
	}))

	reloaded := newDeviceStore(path, slog.New(slog.DiscardHandler))

	require.Equal(t, deviceRecord{IsPaired: true}, reloaded.getRecord("nodeABC"))
}

func TestStoreIgnoresLegacyLoopbackBase(t *testing.T) {
	_, path := newTestStore(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(`{"devices":{"nodeABC":{"loopback_base":44989,"is_paired":true}}}`), 0o600))

	reloaded := newDeviceStore(path, slog.New(slog.DiscardHandler))

	require.Equal(t, deviceRecord{IsPaired: true}, reloaded.getRecord("nodeABC"))
}

func TestStoreLeavesNoTempFilesAfterRepeatedWrites(t *testing.T) {
	store, path := newTestStore(t)

	for index := range 5 {
		require.NoError(t, store.updateRecord("nodeABC", func(record *deviceRecord) {
			record.IsPaired = index%2 == 0
		}))
	}

	entries, err := os.ReadDir(filepath.Dir(path))

	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "connection.json", entries[0].Name())
}

func TestStoreKeepsOldFileWhenReplaceFails(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "connection.json")

	require.NoError(t, os.Mkdir(path, 0o700))

	store := newDeviceStore(path, slog.New(slog.DiscardHandler))
	err := store.updateRecord("nodeABC", func(record *deviceRecord) {
		record.IsPaired = true
	})

	require.Error(t, err)

	entries, readErr := os.ReadDir(directory)

	require.NoError(t, readErr)
	require.Len(t, entries, 1, "替换失败后不应遗留临时文件")
}

func TestStoreTreatsCorruptFileAsEmptyAndRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connection.json")

	require.NoError(t, os.WriteFile(path, []byte(`{"devices": {broken`), 0o600))

	logBuffer := &bytes.Buffer{}
	store := newDeviceStore(path, slog.New(slog.NewTextHandler(logBuffer, nil)))

	require.Equal(t, deviceRecord{}, store.getRecord("nodeABC"))
	require.Contains(t, logBuffer.String(), "已损坏")

	require.NoError(t, store.updateRecord("nodeABC", func(record *deviceRecord) {
		record.IsPaired = true
	}))

	content, err := os.ReadFile(path)

	require.NoError(t, err)
	require.JSONEq(t, `{"devices":{"nodeABC":{"is_paired":true}}}`, string(content))
}

func TestStoreKeepsOtherDevicesWhenUpdatingOne(t *testing.T) {
	store, _ := newTestStore(t)

	require.NoError(t, store.updateRecord("first", func(record *deviceRecord) {
		record.IsPaired = true
	}))
	require.NoError(t, store.updateRecord("second", func(record *deviceRecord) {
		record.PeerFingerprint = "AB"
	}))

	require.True(t, store.getRecord("first").IsPaired)
	require.Equal(t, "AB", store.getRecord("second").PeerFingerprint)
}

func TestStoreWithoutPathOnlyKeepsRecordsInMemory(t *testing.T) {
	store := newDeviceStore("", slog.New(slog.DiscardHandler))

	require.NoError(t, store.updateRecord("nodeABC", func(record *deviceRecord) {
		record.IsPaired = true
	}))
	require.True(t, store.getRecord("nodeABC").IsPaired)
}

func TestStoreConcurrentUpdatesAreRaceFree(t *testing.T) {
	store, path := newTestStore(t)

	var group sync.WaitGroup

	for index := range 20 {
		group.Add(1)

		go func() {
			defer group.Done()

			deviceID := "device-" + strconv.Itoa(index%4)

			require.NoError(t, store.updateRecord(deviceID, func(record *deviceRecord) {
				record.IsPaired = true
			}))
			_ = store.getRecord(deviceID)
		}()
	}

	group.Wait()

	reloaded := newDeviceStore(path, slog.New(slog.DiscardHandler))

	for index := range 4 {
		require.True(t, reloaded.getRecord("device-"+strconv.Itoa(index)).IsPaired)
	}
}
