// winsys 跨平台纯函数与非 Windows 占位实现的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package winsys

import (
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildServiceCommandLine(t *testing.T) {
	cases := []struct {
		name       string
		binaryPath string
		args       []string
		want       string
	}{
		{
			name:       "含空格的路径加引号",
			binaryPath: `C:\Program Files\DeskLink\desk-link.exe`,
			want:       `"C:\Program Files\DeskLink\desk-link.exe"`,
		},
		{
			name:       "不含空格的路径不加引号",
			binaryPath: `C:\DeskLink\desk-link.exe`,
			want:       `C:\DeskLink\desk-link.exe`,
		},
		{
			name:       "路径与含空格的参数各自转义",
			binaryPath: `C:\Program Files\DeskLink\sunshinesvc.exe`,
			args:       []string{"--config", `C:\ProgramData\Desk Link\sunshine.conf`, "--quiet"},
			want:       `"C:\Program Files\DeskLink\sunshinesvc.exe" --config "C:\ProgramData\Desk Link\sunshine.conf" --quiet`,
		},
		{
			name:       "空参数保留为空引号",
			binaryPath: `C:\a.exe`,
			args:       []string{""},
			want:       `C:\a.exe ""`,
		},
		{
			name:       "参数内的引号被转义",
			binaryPath: `C:\a.exe`,
			args:       []string{`say "hi"`},
			want:       `C:\a.exe "say \"hi\""`,
		},
		{
			name:       "结尾反斜杠在加引号时加倍",
			binaryPath: `C:\Program Files\DeskLink\`,
			want:       `"C:\Program Files\DeskLink\\"`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, buildServiceCommandLine(testCase.binaryPath, testCase.args))
		})
	}
}

func TestParseServiceBinaryPath(t *testing.T) {
	cases := []struct {
		name        string
		commandLine string
		want        string
	}{
		{name: "带引号与参数", commandLine: `"C:\Program Files\DeskLink\desk-link.exe" --service`, want: `C:\Program Files\DeskLink\desk-link.exe`},
		{name: "无引号带参数", commandLine: `C:\DeskLink\desk-link.exe --service`, want: `C:\DeskLink\desk-link.exe`},
		{name: "只有路径", commandLine: `C:\DeskLink\desk-link.exe`, want: `C:\DeskLink\desk-link.exe`},
		{name: "引号未闭合", commandLine: `"C:\Program Files\a.exe`, want: `C:\Program Files\a.exe`},
		{name: "空字符串", commandLine: "", want: ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, parseServiceBinaryPath(testCase.commandLine))
		})
	}
}

func TestBuildServiceCommandLineRoundTripsBinaryPath(t *testing.T) {
	binaryPath := `C:\Program Files\DeskLink\desk-link.exe`
	commandLine := buildServiceCommandLine(binaryPath, []string{"--a", "b c"})

	assert.Equal(t, binaryPath, parseServiceBinaryPath(commandLine))
}

func TestBuildUninstallValues(t *testing.T) {
	entry := UninstallEntry{
		KeyName:         "DeskLink",
		DisplayName:     "DeskLink",
		DisplayVersion:  "1.0.0",
		DisplayIcon:     `C:\Program Files\DeskLink\desklink.exe,0`,
		Publisher:       "DeskLink 项目",
		UninstallString: `"C:\Program Files\DeskLink\uninstall.exe"`,
		InstallLocation: `C:\Program Files\DeskLink`,
		EstimatedSizeKB: 123456,
	}

	values := buildUninstallValues(entry)

	assert.Equal(t, map[string]string{
		"DisplayName":     "DeskLink",
		"DisplayVersion":  "1.0.0",
		"DisplayIcon":     `C:\Program Files\DeskLink\desklink.exe,0`,
		"Publisher":       "DeskLink 项目",
		"UninstallString": `"C:\Program Files\DeskLink\uninstall.exe"`,
		"InstallLocation": `C:\Program Files\DeskLink`,
	}, values.Strings)
	assert.Equal(t, map[string]uint32{
		"EstimatedSize": 123456,
		"NoModify":      1,
		"NoRepair":      1,
	}, values.DWords)
}

func TestBuildUninstallValuesOmitsEmptyFields(t *testing.T) {
	values := buildUninstallValues(UninstallEntry{KeyName: "DeskLink", DisplayName: "DeskLink"})

	assert.Equal(t, map[string]string{"DisplayName": "DeskLink"}, values.Strings)
	assert.Equal(t, map[string]uint32{"NoModify": 1, "NoRepair": 1}, values.DWords)
}

func TestParseUninstallValuesRestoresEntry(t *testing.T) {
	entry := UninstallEntry{
		KeyName:         "DeskLink",
		DisplayName:     "DeskLink",
		DisplayVersion:  "1.0.0",
		DisplayIcon:     `C:\x.exe,0`,
		Publisher:       "DeskLink 项目",
		UninstallString: `C:\u.exe`,
		InstallLocation: `C:\Program Files\DeskLink`,
		EstimatedSizeKB: 42,
	}

	assert.Equal(t, entry, parseUninstallValues(entry.KeyName, buildUninstallValues(entry)))
}

func TestValidateUninstallEntry(t *testing.T) {
	cases := []struct {
		name    string
		entry   UninstallEntry
		wantErr string
	}{
		{name: "合法", entry: UninstallEntry{KeyName: "DeskLink", DisplayName: "DeskLink"}},
		{name: "键名为空", entry: UninstallEntry{DisplayName: "DeskLink"}, wantErr: "键名不能为空"},
		{name: "键名含反斜杠", entry: UninstallEntry{KeyName: `Desk\Link`, DisplayName: "DeskLink"}, wantErr: "路径分隔符"},
		{name: "键名含斜杠", entry: UninstallEntry{KeyName: "Desk/Link", DisplayName: "DeskLink"}, wantErr: "路径分隔符"},
		{name: "显示名为空", entry: UninstallEntry{KeyName: "DeskLink"}, wantErr: "显示名不能为空"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateUninstallEntry(testCase.entry)

			if testCase.wantErr == "" {
				assert.NoError(t, err)

				return
			}

			require.Error(t, err)
			assert.Contains(t, err.Error(), testCase.wantErr)
		})
	}
}

func TestIsFileInUse(t *testing.T) {
	assert.False(t, IsFileInUse(nil))
	assert.True(t, IsFileInUse(ErrFileInUse))
	assert.True(t, IsFileInUse(fmt.Errorf("删除 a.dll 失败: %w", ErrFileInUse)))
	assert.True(t, IsFileInUse(fmt.Errorf("外层: %w", fmt.Errorf("内层: %w", ErrFileInUse))))
	assert.False(t, IsFileInUse(errors.New("其他错误")))
	assert.False(t, IsFileInUse(ErrAccessDenied))
	assert.False(t, IsFileInUse(&fs.PathError{Op: "remove", Path: "a.dll", Err: fs.ErrNotExist}))
}

func TestIsPathUnderDir(t *testing.T) {
	cases := []struct {
		name string
		path string
		dir  string
		want bool
	}{
		{name: "直接子文件", path: `C:\Program Files\DeskLink\desklink.exe`, dir: `C:\Program Files\DeskLink`, want: true},
		{name: "深层子文件", path: `C:\Program Files\DeskLink\bin\x\a.exe`, dir: `C:\Program Files\DeskLink`, want: true},
		{name: "大小写不同", path: `c:\program files\desklink\A.EXE`, dir: `C:\Program Files\DeskLink`, want: true},
		{name: "目录带末尾分隔符", path: `C:\Program Files\DeskLink\a.exe`, dir: `C:\Program Files\DeskLink\`, want: true},
		{name: "正斜杠写法", path: `C:/Program Files/DeskLink/a.exe`, dir: `C:\Program Files\DeskLink`, want: true},
		{name: "同名前缀的兄弟目录", path: `C:\Program Files\DeskLink2\a.exe`, dir: `C:\Program Files\DeskLink`, want: false},
		{name: "目录自身不算", path: `C:\Program Files\DeskLink`, dir: `C:\Program Files\DeskLink`, want: false},
		{name: "无关路径", path: `C:\Windows\System32\cmd.exe`, dir: `C:\Program Files\DeskLink`, want: false},
		{name: "路径为空", path: "", dir: `C:\Program Files\DeskLink`, want: false},
		{name: "目录为空", path: `C:\a.exe`, dir: "", want: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, IsPathUnderDir(testCase.path, testCase.dir))
		})
	}
}

func TestIsUserProfileSID(t *testing.T) {
	assert.True(t, isUserProfileSID("S-1-5-21-111-222-333-1001"))
	assert.True(t, isUserProfileSID("S-1-12-1-111-222-333-444"))
	assert.False(t, isUserProfileSID("S-1-5-18"))
	assert.False(t, isUserProfileSID("S-1-5-19"))
	assert.False(t, isUserProfileSID("S-1-5-20"))
	assert.False(t, isUserProfileSID(""))
}

func TestIsLoadedUserHiveName(t *testing.T) {
	assert.True(t, isLoadedUserHiveName("S-1-5-21-111-222-333-1001"))
	assert.True(t, isLoadedUserHiveName("S-1-12-1-111-222-333-444"))
	assert.False(t, isLoadedUserHiveName("S-1-5-21-111-222-333-1001_Classes"))
	assert.False(t, isLoadedUserHiveName("S-1-5-18"))
	assert.False(t, isLoadedUserHiveName(".DEFAULT"))
	assert.False(t, isLoadedUserHiveName(""))
}

func TestNewSystemReturnsUnsupportedPlatformOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("仅在非 Windows 平台验证占位实现")
	}

	system, err := NewSystem()

	require.ErrorIs(t, err, ErrUnsupportedPlatform)
	assert.Nil(t, system.Services)
	assert.Nil(t, system.Firewall)
	assert.Nil(t, system.Registry)
	assert.Nil(t, system.Shortcuts)
	assert.Nil(t, system.Processes)
	assert.Nil(t, system.Info)
	assert.Nil(t, system.Files)
}

func TestElevationHelpersOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("仅在非 Windows 平台验证占位实现")
	}

	assert.False(t, IsElevated())
	require.ErrorIs(t, RelaunchElevated("setup.exe", []string{"--silent"}), ErrUnsupportedPlatform)
	require.ErrorIs(t, LaunchUnelevated("desklink.exe", nil), ErrUnsupportedPlatform)
}
