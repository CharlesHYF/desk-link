// 验证 macOS 显式恢复时核验移动后的应用副本
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/appwatch"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

func TestRuntimeMacStartVerifiesMovedBundleOutsideTrash(t *testing.T) {
	layout, err := macdeploy.NewLayout(t.TempDir())
	require.NoError(t, err)

	applications := filepath.Join(layout.Root(), "Applications")
	oldPath := filepath.Join(applications, "DeskLink.app")
	movedPath := filepath.Join(applications, "控制工具", "DeskLink.app")
	contents := filepath.Join(movedPath, "Contents")
	require.NoError(t, os.MkdirAll(contents, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(
		"<plist><dict><key>CFBundleIdentifier</key><string>"+macdeploy.AppBundleID+"</string></dict></plist>",
	), 0o644))

	finder := appwatch.SystemCopyFinder{Layout: layout}
	require.NoError(t, verifyRuntimeMacStartPath(context.Background(), oldPath, finder))

	trashPath := filepath.Join(applications, ".Trash")
	require.NoError(t, os.Mkdir(trashPath, 0o755))
	require.NoError(t, os.Rename(movedPath, filepath.Join(trashPath, "DeskLink.app")))
	require.Error(t, verifyRuntimeMacStartPath(context.Background(), oldPath, finder))
}
