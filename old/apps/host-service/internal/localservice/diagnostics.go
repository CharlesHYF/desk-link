// LocalService 中诊断信息导出接口的实现，导出内容由注入的导出器生成
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package localservice

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// DiagnosticsExporter 生成诊断信息压缩包，返回压缩包内容与建议的文件名。
type DiagnosticsExporter interface {
	Export(ctx context.Context) ([]byte, string, error)
}

// WithDiagnostics 接入诊断信息导出器，未接入时 ExportDiagnostics 返回 Unimplemented。
func (service *Service) WithDiagnostics(exporter DiagnosticsExporter) *Service {
	service.diagnostics = exporter

	return service
}

func (service *Service) ExportDiagnostics(ctx context.Context, _ *connect.Request[desklinkv1.ExportDiagnosticsRequest]) (*connect.Response[desklinkv1.ExportDiagnosticsResponse], error) {
	if service.diagnostics == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("诊断信息导出尚未启用"))
	}

	archive, suggestedFileName, err := service.diagnostics.Export(ctx)

	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.ExportDiagnosticsResponse{
		Archive:           archive,
		SuggestedFileName: suggestedFileName,
	}), nil
}
