// 连接记录存储的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-09

package records

import (
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// testClock 是可手动推进的假时钟。
type testClock struct {
	current time.Time
}

func (clock *testClock) now() time.Time {
	return clock.current
}

func (clock *testClock) advance(duration time.Duration) {
	clock.current = clock.current.Add(duration)
}

func newTestClock() *testClock {
	return &testClock{current: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
}

func newSuccessRecord(startedAt time.Time) Record {
	return Record{
		StartedAtUnixMs: startedAt.UnixMilli(),
		Direction:       desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED,
		PeerName:        "work-mac",
		Method:          desklinkv1.ConnectionMethod_CONNECTION_METHOD_SAME_ACCOUNT,
		Link:            desklinkv1.ConnectionLink_CONNECTION_LINK_DIRECT,
		IsInProgress:    true,
		Result:          desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS,
	}
}

func writeRecordsFile(t *testing.T, path string, storedRecords []Record) {
	t.Helper()

	content, err := json.Marshal(storedFile{Version: storeFileVersion, Records: storedRecords})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, content, 0o600))
}

func TestAppendKeepsOnlyNewestMaxRecordCount(t *testing.T) {
	clock := newTestClock()
	store, err := New(Options{Now: clock.now})
	require.NoError(t, err)

	for index := 0; index < MaxRecordCount+1; index++ {
		record := newSuccessRecord(clock.now())
		record.PeerName = "peer-" + strconv.Itoa(index)

		_, err := store.Append(record)
		require.NoError(t, err)

		clock.advance(time.Millisecond)
	}

	listed := store.List(Filter{}, 0)

	require.Len(t, listed, MaxRecordCount)
	assert.Equal(t, "peer-"+strconv.Itoa(MaxRecordCount), listed[0].PeerName)
	assert.Equal(t, "peer-1", listed[len(listed)-1].PeerName, "最旧的一条应被删除")
}

func TestLoadKeepsOnlyNewestMaxRecordCount(t *testing.T) {
	clock := newTestClock()
	path := filepath.Join(t.TempDir(), FileName)
	stored := make([]Record, 0, MaxRecordCount+1)

	for index := 0; index < MaxRecordCount+1; index++ {
		stored = append(stored, Record{
			RecordID:        strconv.Itoa(index),
			StartedAtUnixMs: clock.now().Add(time.Duration(index) * time.Second).UnixMilli(),
			Result:          desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD,
		})
	}

	writeRecordsFile(t, path, stored)

	store, err := New(Options{Path: path, Now: clock.now})
	require.NoError(t, err)

	listed := store.List(Filter{}, 0)

	require.Len(t, listed, MaxRecordCount)
	assert.Equal(t, strconv.Itoa(MaxRecordCount), listed[0].RecordID)
	assert.Equal(t, "1", listed[len(listed)-1].RecordID)
}

func TestAppendDeletesRecordsOlderThanMaxRecordAge(t *testing.T) {
	clock := newTestClock()
	store, err := New(Options{Now: clock.now})
	require.NoError(t, err)

	oldRecord := newSuccessRecord(clock.now())
	oldRecord.PeerName = "old"
	_, err = store.Append(oldRecord)
	require.NoError(t, err)

	clock.advance(MaxRecordAge + time.Hour)

	newRecord := newSuccessRecord(clock.now())
	newRecord.PeerName = "new"
	_, err = store.Append(newRecord)
	require.NoError(t, err)

	listed := store.List(Filter{}, 0)

	require.Len(t, listed, 1)
	assert.Equal(t, "new", listed[0].PeerName)
}

func TestLoadDeletesRecordsOlderThanMaxRecordAge(t *testing.T) {
	clock := newTestClock()
	path := filepath.Join(t.TempDir(), FileName)

	writeRecordsFile(t, path, []Record{
		{RecordID: "old", StartedAtUnixMs: clock.now().Add(-MaxRecordAge - time.Minute).UnixMilli()},
		{RecordID: "recent", StartedAtUnixMs: clock.now().Add(-MaxRecordAge + time.Minute).UnixMilli()},
	})

	store, err := New(Options{Path: path, Now: clock.now})
	require.NoError(t, err)

	listed := store.List(Filter{}, 0)

	require.Len(t, listed, 1)
	assert.Equal(t, "recent", listed[0].RecordID)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(content), "old", "清理结果应写回文件")
}

func TestClearEmptiesListAndFile(t *testing.T) {
	clock := newTestClock()
	path := filepath.Join(t.TempDir(), FileName)
	store, err := New(Options{Path: path, Now: clock.now})
	require.NoError(t, err)

	_, err = store.Append(newSuccessRecord(clock.now()))
	require.NoError(t, err)
	require.NoError(t, store.Clear())

	assert.Empty(t, store.List(Filter{}, 0))

	reloaded, err := New(Options{Path: path, Now: clock.now})
	require.NoError(t, err)
	assert.Empty(t, reloaded.List(Filter{}, 0))
}

func TestCorruptFileDoesNotFailNewAndIsBackedUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	store, err := New(Options{Path: path})

	require.NoError(t, err)
	assert.Empty(t, store.List(Filter{}, 0))

	backup, err := os.ReadFile(path + corruptFileSuffix)
	require.NoError(t, err)
	assert.Equal(t, "{not json", string(backup))

	_, err = store.Append(newSuccessRecord(time.Now()))
	require.NoError(t, err)
	assert.Len(t, store.List(Filter{}, 0), 1)
}

func TestLeftoverInProgressRecordIsMarkedNetworkLostOnLoad(t *testing.T) {
	clock := newTestClock()
	path := filepath.Join(t.TempDir(), FileName)
	store, err := New(Options{Path: path, Now: clock.now})
	require.NoError(t, err)

	recordID, err := store.Append(newSuccessRecord(clock.now()))
	require.NoError(t, err)

	restarted, err := New(Options{Path: path, Now: clock.now})
	require.NoError(t, err)

	listed := restarted.List(Filter{}, 0)

	require.Len(t, listed, 1)
	assert.Equal(t, recordID, listed[0].RecordID)
	assert.False(t, listed[0].IsInProgress)
	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST, listed[0].EndReason)
}

func TestFinishFillsDurationAndClearsInProgress(t *testing.T) {
	clock := newTestClock()
	store, err := New(Options{Now: clock.now})
	require.NoError(t, err)

	recordID, err := store.Append(newSuccessRecord(clock.now()))
	require.NoError(t, err)

	require.NoError(t, store.Finish(recordID, clock.now().Add(90*time.Second), desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED))

	listed := store.List(Filter{}, 0)

	require.Len(t, listed, 1)
	assert.Equal(t, int64(90000), listed[0].DurationMs)
	assert.False(t, listed[0].IsInProgress)
	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, listed[0].EndReason)
}

func TestFinishKeepsFirstReasonWhenCalledTwice(t *testing.T) {
	clock := newTestClock()
	store, err := New(Options{Now: clock.now})
	require.NoError(t, err)

	recordID, err := store.Append(newSuccessRecord(clock.now()))
	require.NoError(t, err)

	require.NoError(t, store.Finish(recordID, clock.now().Add(time.Second), desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED))
	require.NoError(t, store.Finish(recordID, clock.now().Add(time.Hour), desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST))

	listed := store.List(Filter{}, 0)

	assert.Equal(t, int64(1000), listed[0].DurationMs)
	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, listed[0].EndReason)
}

func TestFinishUnknownRecordReturnsNotFound(t *testing.T) {
	store, err := New(Options{})
	require.NoError(t, err)

	err = store.Finish("missing", time.Now(), desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST)

	assert.ErrorIs(t, err, ErrRecordNotFound)
}

func TestAppendFailureRecordIsNeverInProgress(t *testing.T) {
	clock := newTestClock()
	store, err := New(Options{Now: clock.now})
	require.NoError(t, err)

	record := newSuccessRecord(clock.now())
	record.Result = desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD
	record.DurationMs = 5000
	_, err = store.Append(record)
	require.NoError(t, err)

	listed := store.List(Filter{}, 0)

	assert.False(t, listed[0].IsInProgress)
	assert.Zero(t, listed[0].DurationMs)
}

func TestListFiltersSortsAndLimits(t *testing.T) {
	clock := newTestClock()
	store, err := New(Options{Now: clock.now})
	require.NoError(t, err)

	type seed struct {
		name      string
		direction desklinkv1.ConnectionDirection
		result    desklinkv1.ConnectionResult
		offset    time.Duration
	}

	seeds := []seed{
		{"control-success", desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS, 3 * time.Second},
		{"controlled-wrong", desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED, desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD, 1 * time.Second},
		{"controlled-success", desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED, desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS, 2 * time.Second},
		{"control-locked", desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED, 4 * time.Second},
	}

	for _, entry := range seeds {
		_, err := store.Append(Record{
			StartedAtUnixMs: clock.now().Add(entry.offset).UnixMilli(),
			Direction:       entry.direction,
			PeerName:        entry.name,
			Result:          entry.result,
		})
		require.NoError(t, err)
	}

	testCases := []struct {
		name      string
		filter    Filter
		limit     int
		wantNames []string
	}{
		{"不筛选按时间倒序", Filter{}, 0, []string{"control-locked", "control-success", "controlled-success", "controlled-wrong"}},
		{"只看控制", Filter{Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL}, 0, []string{"control-locked", "control-success"}},
		{"只看被控", Filter{Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED}, 0, []string{"controlled-success", "controlled-wrong"}},
		{"只看成功", Filter{Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS}, 0, []string{"control-success", "controlled-success"}},
		{"方向与结果同时筛选", Filter{Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED, Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS}, 0, []string{"controlled-success"}},
		{"限制条数", Filter{}, 2, []string{"control-locked", "control-success"}},
		{"条数大于总数", Filter{}, 10, []string{"control-locked", "control-success", "controlled-success", "controlled-wrong"}},
		{"没有匹配", Filter{Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT}, 0, nil},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var gotNames []string

			for _, record := range store.List(testCase.filter, testCase.limit) {
				gotNames = append(gotNames, record.PeerName)
			}

			assert.Equal(t, testCase.wantNames, gotNames)
		})
	}
}

func TestStoredFileHasOwnerOnlyPermissionAndNoTempFiles(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, FileName)
	store, err := New(Options{Path: path})
	require.NoError(t, err)

	_, err = store.Append(newSuccessRecord(time.Now()))
	require.NoError(t, err)

	// Windows 不支持 Unix 权限位，os.Stat 对可写文件恒返回 0o666
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	entries, err := os.ReadDir(directory)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "原子写入后不应残留临时文件")
}

func TestHandleSessionEndFinishesRecordWithMappedReason(t *testing.T) {
	testCases := []struct {
		name       string
		reason     session.EndReason
		wantReason desklinkv1.ConnectionEndReason
	}{
		{"控制端结束", session.EndReasonControllerEnded, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED},
		{"租约过期", session.EndReasonNetworkLost, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST},
		{"本机断开", session.EndReasonHostLocalEnded, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_HOST_LOCAL_ENDED},
		{"关闭被控", session.EndReasonRemoteControlDisabled, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_REMOTE_CONTROL_DISABLED},
		{"未指定按本机断开", session.EndReasonUnspecified, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_HOST_LOCAL_ENDED},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			clock := newTestClock()
			store, err := New(Options{Now: clock.now})
			require.NoError(t, err)

			recordID, err := store.Append(newSuccessRecord(clock.now()))
			require.NoError(t, err)
			clock.advance(2 * time.Second)

			store.HandleSessionEnd(session.Session{ID: "session-1", RecordID: recordID, EndReason: testCase.reason})

			listed := store.List(Filter{}, 0)

			assert.Equal(t, testCase.wantReason, listed[0].EndReason)
			assert.Equal(t, int64(2000), listed[0].DurationMs)
			assert.False(t, listed[0].IsInProgress)
		})
	}
}

func TestHandleSessionReplacedFinishesOldRecordAsControllerEnded(t *testing.T) {
	clock := newTestClock()
	store, err := New(Options{Now: clock.now})
	require.NoError(t, err)

	recordID, err := store.Append(newSuccessRecord(clock.now()))
	require.NoError(t, err)
	clock.advance(time.Second)

	store.HandleSessionReplaced(session.Session{ID: "old", RecordID: recordID}, session.Session{ID: "new"})

	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, store.List(Filter{}, 0)[0].EndReason)
}

func TestHandleSessionEndIgnoresSessionWithoutRecord(t *testing.T) {
	store, err := New(Options{})
	require.NoError(t, err)

	assert.NotPanics(t, func() {
		store.HandleSessionEnd(session.Session{ID: "no-record"})
		store.HandleSessionEnd(session.Session{ID: "cleared", RecordID: "missing"})
	})
}

func TestResolvePeerNamePrefersDeviceName(t *testing.T) {
	assert.Equal(t, "work-mac", ResolvePeerName(" work-mac ", "100.64.0.1"))
	assert.Equal(t, "100.64.0.1", ResolvePeerName("  ", "100.64.0.1"))
	assert.Equal(t, "", ResolvePeerName("", ""))
}

func TestFindPeerLinkMapsKindAndRegion(t *testing.T) {
	links := []tailnet.PeerLink{
		{Address: mustParseAddr("100.64.0.1"), LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindDirect}},
		{Address: mustParseAddr("100.64.0.2"), LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionName: "东京"}},
		{Address: mustParseAddr("100.64.0.3"), LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindOffline}},
	}

	testCases := []struct {
		name       string
		address    string
		wantLink   desklinkv1.ConnectionLink
		wantRegion string
	}{
		{"直连", "100.64.0.1", desklinkv1.ConnectionLink_CONNECTION_LINK_DIRECT, ""},
		{"中继带区域", "100.64.0.2", desklinkv1.ConnectionLink_CONNECTION_LINK_RELAY, "东京"},
		{"离线未知", "100.64.0.3", desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""},
		{"找不到", "100.64.0.9", desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""},
		{"地址无效", "not-an-ip", desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			link, region := FindPeerLink(links, testCase.address)

			assert.Equal(t, testCase.wantLink, link)
			assert.Equal(t, testCase.wantRegion, region)
		})
	}
}

func mustParseAddr(text string) netip.Addr {
	return netip.MustParseAddr(text)
}
