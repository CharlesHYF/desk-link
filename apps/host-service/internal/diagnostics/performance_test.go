// 测量重复导出固定大小日志的处理开销
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package diagnostics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func BenchmarkExportUnchangedLogs(benchmark *testing.B) {
	logDir := benchmark.TempDir()
	logLine := "2026-12-08T10:20:30 level=INFO msg=pair owner@example.com from 100.64.1.23 code=654321 listen=127.0.0.1:47980\n"
	content := []byte(strings.Repeat(logLine, (1024*1024)/len(logLine)))
	for _, name := range []string{"desk-link.log", "desk-link.log.1"} {
		require.NoError(benchmark, os.WriteFile(filepath.Join(logDir, name), content, 0o600))
	}

	collector := NewCollector(Options{
		LogDir: logDir,
		SystemInfo: func(context.Context) (SystemInfo, error) {
			return SystemInfo{}, nil
		},
	})
	_, _, err := collector.Export(benchmark.Context())
	require.NoError(benchmark, err)
	benchmark.ReportAllocs()

	for benchmark.Loop() {
		_, _, err := collector.Export(benchmark.Context())
		require.NoError(benchmark, err)
	}
}
