// LocalService 中连接记录查询与清空接口的实现
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package localservice

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// RecordStore 是本地接口依赖的连接记录存储，由 records.Store 实现。
type RecordStore interface {
	List(filter records.Filter, limit int) []records.Record
	Clear() error
}

// WithRecords 接入连接记录存储，未接入时连接记录接口返回 Unimplemented。
func (service *Service) WithRecords(store RecordStore) *Service {
	service.records = store

	return service
}

func (service *Service) ListConnectionRecords(_ context.Context, request *connect.Request[desklinkv1.ListConnectionRecordsRequest]) (*connect.Response[desklinkv1.ListConnectionRecordsResponse], error) {
	if service.records == nil {
		return nil, newRecordsUnimplemented()
	}

	filter := records.Filter{
		Direction: request.Msg.GetDirection(),
		Result:    request.Msg.GetResult(),
	}
	response := &desklinkv1.ListConnectionRecordsResponse{}

	for _, record := range service.records.List(filter, int(request.Msg.GetLimit())) {
		response.Records = append(response.Records, record.ToProto())
	}

	return connect.NewResponse(response), nil
}

func (service *Service) ClearConnectionRecords(_ context.Context, _ *connect.Request[desklinkv1.ClearConnectionRecordsRequest]) (*connect.Response[desklinkv1.ClearConnectionRecordsResponse], error) {
	if service.records == nil {
		return nil, newRecordsUnimplemented()
	}

	if err := service.records.Clear(); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.ClearConnectionRecordsResponse{}), nil
}

// newRecordsUnimplemented 创建连接记录存储未接入的错误。
func newRecordsUnimplemented() error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("连接记录功能尚未启用"))
}
