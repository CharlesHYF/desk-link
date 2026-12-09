// 验证已安装 Windows Sunshine 服务不能误用其他程序路径
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package sunshine

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMatchesWindowsSunshineServiceBinary(t *testing.T) {
	installedPath := `C:\Program Files\DeskLink\sunshine\tools\sunshinesvc.exe`
	require.True(t, matchesWindowsServiceBinary(`C:\program files\DESKLINK\sunshine\tools\SunshineSvc.exe`, installedPath))
	require.False(t, matchesWindowsServiceBinary(`C:\Program Files\Sunshine\tools\sunshinesvc.exe`, installedPath))
	require.False(t, matchesWindowsServiceBinary(`sunshinesvc.exe`, installedPath))
	require.False(t, matchesWindowsServiceBinary("", installedPath))
}
