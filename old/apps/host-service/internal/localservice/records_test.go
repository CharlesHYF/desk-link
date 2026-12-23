// LocalService 连接记录接口的测试，使用真实的记录存储
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package localservice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// newRecordsClient 创建接入了记录存储的本地服务客户端，store 为 nil 时不接入。
func newRecordsClient(t *testing.T, store RecordStore) desklinkv1connect.LocalServiceClient {
	t.Helper()

	service := New(&fakeNode{}, hostinfo.NewProvider("work-mac"), session.NewManager(), nil)

	if store != nil {
		service.WithRecords(store)
	}

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(service))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)
}

// seedRecords 写入四条不同方向与结果的记录，开始时间依次递增。
func seedRecords(t *testing.T) *records.Store {
	t.Helper()

	store, err := records.New(records.Options{})
	require.NoError(t, err)

	baseTime := time.Now().Add(-time.Hour)
	seeds := []records.Record{
		{PeerName: "a", Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS},
		{PeerName: "b", Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED, Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD},
		{PeerName: "c", Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED, Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS},
		{PeerName: "d", Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED},
	}

	for index, seed := range seeds {
		seed.StartedAtUnixMs = baseTime.Add(time.Duration(index) * time.Minute).UnixMilli()

		_, err := store.Append(seed)
		require.NoError(t, err)
	}

	return store
}

func TestListConnectionRecordsFiltersSortsAndLimits(t *testing.T) {
	client := newRecordsClient(t, seedRecords(t))

	testCases := []struct {
		name      string
		request   *desklinkv1.ListConnectionRecordsRequest
		wantNames []string
	}{
		{"不筛选", &desklinkv1.ListConnectionRecordsRequest{}, []string{"d", "c", "b", "a"}},
		{"按方向", &desklinkv1.ListConnectionRecordsRequest{Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED}, []string{"c", "b"}},
		{"按结果", &desklinkv1.ListConnectionRecordsRequest{Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS}, []string{"c", "a"}},
		{"方向与结果", &desklinkv1.ListConnectionRecordsRequest{Direction: desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED}, []string{"d"}},
		{"限制条数", &desklinkv1.ListConnectionRecordsRequest{Limit: 2}, []string{"d", "c"}},
		{"没有匹配", &desklinkv1.ListConnectionRecordsRequest{Result: desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT}, nil},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			response, err := client.ListConnectionRecords(context.Background(), connect.NewRequest(testCase.request))
			require.NoError(t, err)

			var gotNames []string

			for _, record := range response.Msg.GetRecords() {
				gotNames = append(gotNames, record.GetPeerName())
			}

			assert.Equal(t, testCase.wantNames, gotNames)
		})
	}
}

func TestListConnectionRecordsReturnsAllFields(t *testing.T) {
	store, err := records.New(records.Options{})
	require.NoError(t, err)

	recordID, err := store.Append(records.Record{
		StartedAtUnixMs: time.Now().UnixMilli(),
		Direction:       desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED,
		PeerName:        "work-mac",
		Method:          desklinkv1.ConnectionMethod_CONNECTION_METHOD_FIXED_PASSWORD,
		Link:            desklinkv1.ConnectionLink_CONNECTION_LINK_RELAY,
		RegionName:      "东京",
		IsInProgress:    true,
		Result:          desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS,
	})
	require.NoError(t, err)

	response, err := newRecordsClient(t, store).ListConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ListConnectionRecordsRequest{}))
	require.NoError(t, err)

	require.Len(t, response.Msg.GetRecords(), 1)

	record := response.Msg.GetRecords()[0]

	assert.Equal(t, recordID, record.GetRecordId())
	assert.Equal(t, "work-mac", record.GetPeerName())
	assert.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_FIXED_PASSWORD, record.GetMethod())
	assert.Equal(t, desklinkv1.ConnectionLink_CONNECTION_LINK_RELAY, record.GetLink())
	assert.Equal(t, "东京", record.GetRegionName())
	assert.True(t, record.GetIsInProgress())
}

func TestClearConnectionRecordsEmptiesList(t *testing.T) {
	client := newRecordsClient(t, seedRecords(t))

	_, err := client.ClearConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ClearConnectionRecordsRequest{}))
	require.NoError(t, err)

	response, err := client.ListConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ListConnectionRecordsRequest{}))
	require.NoError(t, err)
	assert.Empty(t, response.Msg.GetRecords())
}

func TestConnectionRecordsAreUnimplementedWithoutStore(t *testing.T) {
	client := newRecordsClient(t, nil)

	_, err := client.ListConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ListConnectionRecordsRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.ClearConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ClearConnectionRecordsRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)
}
