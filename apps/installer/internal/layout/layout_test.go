// 安装目录布局与所有权判定的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package layout

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestRoots 返回位于临时目录下的系统目录根。
func newTestRoots(t *testing.T) Roots {
	t.Helper()

	base := t.TempDir()

	return Roots{
		ProgramFiles:   filepath.Join(base, "Program Files"),
		ProgramData:    filepath.Join(base, "ProgramData"),
		CommonPrograms: filepath.Join(base, "Programs"),
		CommonDesktop:  filepath.Join(base, "Desktop"),
	}
}

// newWindowsRoots 返回 Windows 风格的系统目录根，在任何系统上都按反斜杠规则拼接。
func newWindowsRoots() Roots {
	return Roots{
		ProgramFiles:   `C:\Program Files`,
		ProgramData:    `C:\ProgramData`,
		CommonPrograms: `C:\ProgramData\Microsoft\Windows\Start Menu\Programs`,
		CommonDesktop:  `C:\Users\Public\Desktop`,
	}
}

func TestNewUsesDefaultInstallDir(t *testing.T) {
	roots := newTestRoots(t)

	layout, err := New(roots, "")
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(roots.ProgramFiles, "DeskLink"), layout.InstallDir())
}

func TestNewUsesDefaultInstallDirWithWindowsRoots(t *testing.T) {
	layout, err := New(newWindowsRoots(), "")
	require.NoError(t, err)

	assert.Equal(t, `C:\Program Files\DeskLink`, layout.InstallDir())
}

func TestNewRejectsIncompleteRoots(t *testing.T) {
	roots := newTestRoots(t)
	roots.CommonDesktop = ""

	_, err := New(roots, "")

	require.ErrorIs(t, err, ErrRootsInvalid)
	assert.Contains(t, err.Error(), "CommonDesktop")
}

func TestNormalizeInstallDir(t *testing.T) {
	tests := []struct {
		name   string
		chosen string
		want   string
	}{
		{name: "追加产品子目录", chosen: `D:\Apps`, want: `D:\Apps\DeskLink`},
		{name: "已是 DeskLink 目录", chosen: `D:\Apps\DeskLink`, want: `D:\Apps\DeskLink`},
		{name: "目录名以 DeskLink 开头", chosen: `D:\Apps\DeskLink-Beta`, want: `D:\Apps\DeskLink-Beta`},
		{name: "大小写不敏感", chosen: `D:\Apps\desklink`, want: `D:\Apps\desklink`},
		{name: "去掉末尾分隔符", chosen: `D:\Apps\`, want: `D:\Apps\DeskLink`},
		{name: "正斜杠转为反斜杠", chosen: `D:/Apps/Tools`, want: `D:\Apps\Tools\DeskLink`},
		{name: "盘符下一级目录", chosen: `E:\Games`, want: `E:\Games\DeskLink`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := NormalizeInstallDir(testCase.chosen)

			require.NoError(t, err)
			assert.Equal(t, testCase.want, got)
		})
	}
}

func TestNormalizeInstallDirUsesHostPath(t *testing.T) {
	base := t.TempDir()

	got, err := NormalizeInstallDir(base)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(base, "DeskLink"), got)
}

func TestNormalizeInstallDirRejectsInvalid(t *testing.T) {
	tests := []struct {
		name   string
		chosen string
	}{
		{name: "空串", chosen: ""},
		{name: "只有空白", chosen: "   "},
		{name: "相对路径", chosen: `Apps\DeskLink`},
		{name: "盘符相对路径", chosen: `D:Apps`},
		{name: "含父目录", chosen: `D:\Apps\..\Windows`},
		{name: "含父目录正斜杠", chosen: `D:/Apps/../Windows`},
		{name: "盘符根", chosen: `D:\`},
		{name: "盘符根正斜杠", chosen: `D:/`},
		{name: "只有盘符", chosen: `D:`},
		{name: "网络路径", chosen: `\\server\share\DeskLink`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NormalizeInstallDir(testCase.chosen)

			assert.ErrorIs(t, err, ErrInstallDirInvalid)
		})
	}
}

func TestNewNormalizesChosenInstallDir(t *testing.T) {
	layout, err := New(newWindowsRoots(), `D:\Apps`)
	require.NoError(t, err)

	assert.Equal(t, `D:\Apps\DeskLink`, layout.InstallDir())

	_, err = New(newWindowsRoots(), `Apps`)
	assert.ErrorIs(t, err, ErrInstallDirInvalid)
}

func TestLayoutPathsWithWindowsRoots(t *testing.T) {
	layout, err := New(newWindowsRoots(), "")
	require.NoError(t, err)

	assert.Equal(t, `C:\Program Files\DeskLink\desklink.exe`, layout.DesktopExe())
	assert.Equal(t, `C:\Program Files\DeskLink\desk-link.exe`, layout.CoreServiceExe())
	assert.Equal(t, `C:\Program Files\DeskLink\sunshine`, layout.SunshineDir())
	assert.Equal(t, `C:\Program Files\DeskLink\sunshine\tools`, layout.SunshineToolsDir())
	assert.Equal(t, `C:\Program Files\DeskLink\sunshine\tools\sunshinesvc.exe`, layout.SunshineServiceExe())
	assert.Equal(t, `C:\Program Files\DeskLink\sunshine\sunshine.exe`, layout.SunshineExe())
	assert.Equal(t, `C:\Program Files\DeskLink\moonlight`, layout.MoonlightDir())
	assert.Equal(t, `C:\Program Files\DeskLink\moonlight\Moonlight.exe`, layout.MoonlightExe())
	assert.Equal(t, `C:\Program Files\DeskLink\desklink.ico`, layout.IconFile())
	assert.Equal(t, `C:\Program Files\DeskLink\uninstall.exe`, layout.UninstallerExe())
	assert.Equal(t, `C:\Program Files\DeskLink\desklink-install.json`, layout.MarkerFile())
	assert.Equal(t, `C:\ProgramData\DeskLink`, layout.DataDir())
	assert.Equal(t, `C:\ProgramData\DeskLink\sunshine`, layout.SunshineConfigDir())
	assert.Equal(t, `C:\ProgramData\DeskLink\sunshine\sunshine.conf`, layout.SunshineConfigFile())
	assert.Equal(t, `C:\ProgramData\DeskLink\logs`, layout.LogsDir())
	assert.Equal(t, `C:\ProgramData\Microsoft\Windows\Start Menu\Programs\DeskLink`, layout.StartMenuDir())
	assert.Equal(t, `C:\ProgramData\Microsoft\Windows\Start Menu\Programs\DeskLink\DeskLink.lnk`, layout.StartMenuShortcut())
	assert.Equal(t, `C:\ProgramData\Microsoft\Windows\Start Menu\Programs\DeskLink\卸载 DeskLink.lnk`, layout.UninstallShortcut())
	assert.Equal(t, `C:\Users\Public\Desktop\DeskLink.lnk`, layout.DesktopShortcut())
}

func TestDataDirIgnoresInstallDir(t *testing.T) {
	layout, err := New(newWindowsRoots(), `D:\Apps`)
	require.NoError(t, err)

	assert.Equal(t, `C:\ProgramData\DeskLink`, layout.DataDir())
	assert.Equal(t, `D:\Apps\DeskLink\desklink.exe`, layout.DesktopExe())
}

func TestLayoutPathsWithHostRoots(t *testing.T) {
	roots := newTestRoots(t)

	layout, err := New(roots, "")
	require.NoError(t, err)

	installDir := filepath.Join(roots.ProgramFiles, "DeskLink")
	dataDir := filepath.Join(roots.ProgramData, "DeskLink")

	assert.Equal(t, filepath.Join(installDir, "sunshine", "tools", "sunshinesvc.exe"), layout.SunshineServiceExe())
	assert.Equal(t, filepath.Join(dataDir, "sunshine", "sunshine.conf"), layout.SunshineConfigFile())
	assert.Equal(t, filepath.Join(roots.CommonPrograms, "DeskLink", "DeskLink.lnk"), layout.StartMenuShortcut())
	assert.Equal(t, filepath.Join(roots.CommonDesktop, "DeskLink.lnk"), layout.DesktopShortcut())
}

func TestUninstallStringIsQuoted(t *testing.T) {
	layout, err := New(newWindowsRoots(), "")
	require.NoError(t, err)

	assert.Equal(t, `"C:\Program Files\DeskLink\uninstall.exe" --uninstall`, layout.UninstallString())
}

func TestServicesOrderAndCommands(t *testing.T) {
	layout, err := New(newWindowsRoots(), "")
	require.NoError(t, err)

	services := layout.Services()
	require.Len(t, services, 2)

	assert.Equal(t, "desk-link-sunshine", services[0].Name)
	assert.Equal(t, layout.SunshineServiceExe(), services[0].BinaryPath)
	assert.Empty(t, services[0].Args, "sunshinesvc 不转交服务参数，配置文件位置由 sunshine.exe 目录决定")
	assert.Equal(t, "DeskLink Sunshine", services[0].DisplayName)
	assert.NotEmpty(t, services[0].Description)

	assert.Equal(t, "desk-link", services[1].Name)
	assert.Equal(t, layout.CoreServiceExe(), services[1].BinaryPath)
	assert.Empty(t, services[1].Args)
	assert.Equal(t, "DeskLink", services[1].DisplayName)
}

func TestServicesStartTypes(t *testing.T) {
	layout, err := New(newWindowsRoots(), "")
	require.NoError(t, err)

	services := layout.Services()
	require.Len(t, services, 2)

	assert.Equal(t, ServiceSunshineName, services[0].Name)
	assert.Equal(t, ServiceStartManual, services[0].StartType, "desk-link-sunshine 必须手动启动，由 desk-link 写好配置后启停")

	assert.Equal(t, ServiceCoreName, services[1].Name)
	assert.Equal(t, ServiceStartAutomatic, services[1].StartType)
}

func TestFirewallRulesOnlyAllowOwnPrograms(t *testing.T) {
	layout, err := New(newWindowsRoots(), "")
	require.NoError(t, err)

	rules := layout.FirewallRules()
	require.Len(t, rules, 2)

	assert.Equal(t, "DeskLink Service", rules[0].Name)
	assert.Equal(t, layout.CoreServiceExe(), rules[0].ProgramPath)
	assert.Equal(t, "DeskLink Desktop", rules[1].Name)
	assert.Equal(t, layout.DesktopExe(), rules[1].ProgramPath)

	for _, rule := range rules {
		assert.True(t, IsOwnedFirewallRuleName(rule.Name))
		assert.NotContains(t, rule.ProgramPath, "sunshine")
		assert.NotContains(t, rule.ProgramPath, layout.SunshineDir())
	}
}

func TestIsOwnedServiceName(t *testing.T) {
	assert.True(t, IsOwnedServiceName("desk-link"))
	assert.True(t, IsOwnedServiceName("desk-link-sunshine"))

	assert.False(t, IsOwnedServiceName("SunshineService"))
	assert.False(t, IsOwnedServiceName("Tailscale"))
	assert.False(t, IsOwnedServiceName("desk-link-other"))
	assert.False(t, IsOwnedServiceName("Desk-Link"))
	assert.False(t, IsOwnedServiceName(""))
}

func TestIsOwnedFirewallRuleName(t *testing.T) {
	assert.True(t, IsOwnedFirewallRuleName("DeskLink Service"))
	assert.True(t, IsOwnedFirewallRuleName("DeskLink Desktop"))
	assert.True(t, IsOwnedFirewallRuleName("DeskLink"))

	assert.False(t, IsOwnedFirewallRuleName("desklink service"))
	assert.False(t, IsOwnedFirewallRuleName("Sunshine"))
	assert.False(t, IsOwnedFirewallRuleName("My DeskLink"))
	assert.False(t, IsOwnedFirewallRuleName(""))
}

func TestIsOwnedDir(t *testing.T) {
	assert.True(t, IsOwnedDir(`C:\Program Files\DeskLink`))
	assert.True(t, IsOwnedDir(`C:\ProgramData\DeskLink\`))
	assert.True(t, IsOwnedDir(`D:\Apps\desklink-beta`))

	assert.False(t, IsOwnedDir(`C:\Program Files\Sunshine`))
	assert.False(t, IsOwnedDir(`C:\Program Files\DeskLink\sunshine`))
	assert.False(t, IsOwnedDir(`D:\`))
	assert.False(t, IsOwnedDir(""))
	assert.False(t, IsOwnedDir("/"))
}

func TestSunshineServiceExeParentTwoLevelsUpHoldsSunshineExe(t *testing.T) {
	layout, err := New(newWindowsRoots(), "")
	require.NoError(t, err)

	workingDir := layout.SunshineServiceExe()

	for range 2 {
		workingDir = windowsParentDir(workingDir)
	}

	assert.Equal(t, layout.SunshineDir(), workingDir, "sunshinesvc 以去掉两级后的目录作为工作目录，必须是 sunshine.exe 所在目录")
	assert.Equal(t, workingDir+`\sunshine.exe`, layout.SunshineExe())
}

// windowsParentDir 返回盘符路径去掉最后一级后的目录，模拟 sunshinesvc 去掉文件名与所在目录。
func windowsParentDir(path string) string {
	lastSeparator := strings.LastIndex(path, `\`)

	return path[:lastSeparator]
}

func TestIsUninstallerExeMatchesFileNameIgnoringCase(t *testing.T) {
	testCases := []struct {
		name          string
		exePath       string
		isUninstaller bool
	}{
		{name: "安装目录内的卸载程序", exePath: filepath.Join("DeskLink", "uninstall.exe"), isUninstaller: true},
		{name: "大小写不同", exePath: filepath.Join("DeskLink", "Uninstall.EXE"), isUninstaller: true},
		{name: "安装包", exePath: filepath.Join("Downloads", "DeskLink-Setup-1.0.0.exe"), isUninstaller: false},
		{name: "卸载临时副本", exePath: filepath.Join("Temp", "DeskLink-Uninstall-42.exe"), isUninstaller: false},
		{name: "空路径", exePath: "", isUninstaller: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.isUninstaller, IsUninstallerExe(testCase.exePath))
		})
	}
}
