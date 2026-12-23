// LocalService 诊断信息导出接口的测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package localservice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// fakeExporter 返回预设的导出结果。
type fakeExporter struct {
	archive  []byte
	fileName string
	err      error
}

func (exporter *fakeExporter) Export(_ context.Context) ([]byte, string, error) {
	return exporter.archive, exporter.fileName, exporter.err
}

func newDiagnosticsClient(t *testing.T, exporter DiagnosticsExporter) desklinkv1connect.LocalServiceClient {
	t.Helper()

	service := New(&fakeNode{}, hostinfo.NewProvider("work-mac"), session.NewManager(), nil)

	if exporter != nil {
		service.WithDiagnostics(exporter)
	}

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(service))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)
}

func TestExportDiagnosticsIsUnimplementedWithoutExporter(t *testing.T) {
	client := newDiagnosticsClient(t, nil)

	_, err := client.ExportDiagnostics(context.Background(), connect.NewRequest(&desklinkv1.ExportDiagnosticsRequest{}))

	requireConnectCode(t, err, connect.CodeUnimplemented)
}

func TestExportDiagnosticsReturnsArchiveAndFileName(t *testing.T) {
	client := newDiagnosticsClient(t, &fakeExporter{archive: []byte("zip-bytes"), fileName: "desklink-diagnostics.zip"})

	response, err := client.ExportDiagnostics(context.Background(), connect.NewRequest(&desklinkv1.ExportDiagnosticsRequest{}))
	require.NoError(t, err)

	assert.Equal(t, []byte("zip-bytes"), response.Msg.GetArchive())
	assert.Equal(t, "desklink-diagnostics.zip", response.Msg.GetSuggestedFileName())
}

func TestExportDiagnosticsMapsExporterErrorToInternal(t *testing.T) {
	client := newDiagnosticsClient(t, &fakeExporter{err: errors.New("磁盘已满")})

	_, err := client.ExportDiagnostics(context.Background(), connect.NewRequest(&desklinkv1.ExportDiagnosticsRequest{}))

	requireConnectCode(t, err, connect.CodeInternal)
}
