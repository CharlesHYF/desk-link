// 配置目录布局、配置渲染、实例凭据与端口探测的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-11

package sunshine

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

func TestNewLayout(t *testing.T) {
	base := t.TempDir()

	cases := []struct {
		name    string
		dir     string
		wantErr bool
	}{
		{name: "标准 DeskLink 目录", dir: filepath.Join(base, "DeskLink", "sunshine")},
		{name: "目录名小写 desklink", dir: filepath.Join(base, "desklink", "sunshine")},
		{name: "目录名带后缀", dir: filepath.Join(base, "DeskLink-data", "sunshine")},
		{name: "空路径", dir: "", wantErr: true},
		{name: "相对路径", dir: "DeskLink/sunshine", wantErr: true},
		{name: "含 .. 段", dir: filepath.Join(base, "DeskLink", "..", "sunshine"), wantErr: true},
		{name: "用户自己的 Sunshine 配置目录", dir: filepath.Join(base, ".config", "sunshine"), wantErr: true},
		{name: "用户自己的 Sunshine 安装目录", dir: filepath.Join(base, "Sunshine", "config"), wantErr: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			layout, err := NewLayout(testCase.dir)

			if testCase.wantErr {
				require.ErrorIs(t, err, ErrConfigDirInvalid)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, filepath.Clean(testCase.dir), layout.ConfigDir())
		})
	}
}

func TestHasInstanceSegmentAcceptsWindowsPath(t *testing.T) {
	assert.True(t, hasInstanceSegment(`C:\ProgramData\DeskLink\sunshine`))
	assert.False(t, hasInstanceSegment(`C:\Program Files\Sunshine\config`))
	assert.True(t, hasParentSegment(`C:\ProgramData\DeskLink\..\Sunshine`))
}

func TestLayoutPathsAreInsideConfigDir(t *testing.T) {
	layout := newTestLayout(t)

	paths := []string{
		layout.ConfigFile(),
		layout.StateFile(),
		layout.AppsFile(),
		layout.KeyFile(),
		layout.CertFile(),
		layout.LogFile(),
		layout.InstanceFile(),
		layout.HomeDir(),
	}

	for _, path := range paths {
		assert.True(t, filepath.IsAbs(path), path)
		assert.True(t, strings.HasPrefix(path, layout.ConfigDir()+string(filepath.Separator)), path)
	}
}

func TestRenderConfig(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfig(48989)
	require.NoError(t, err)

	assert.Contains(t, content, "port = 48989\n")
	assert.Contains(t, content, "bind_address = 127.0.0.1\n")
	assert.Contains(t, content, "address_family = ipv4\n")
	assert.Contains(t, content, "origin_web_ui_allowed = pc\n")
	assert.Contains(t, content, "upnp = off\n")
	assert.Contains(t, content, "ping_timeout = 30000\n", "高延迟链路上 RTSP 握手超过 Sunshine 默认的 10 秒会被丢弃启动会话")
	assert.Contains(t, content, "file_state = "+layout.StateFile()+"\n")
	assert.Contains(t, content, "credentials_file = "+layout.StateFile()+"\n")
	assert.Contains(t, content, "pkey = "+layout.KeyFile()+"\n")
	assert.Contains(t, content, "cert = "+layout.CertFile()+"\n")
	assert.Contains(t, content, "log_path = "+layout.LogFile()+"\n")
	assert.Contains(t, content, "file_apps = "+layout.AppsFile()+"\n")
	assert.NotContains(t, content, "0.0.0.0")
}

func TestRenderConfigRejectsBaseOutOfRange(t *testing.T) {
	layout := newTestLayout(t)

	for _, base := range []int{0, 1028, 65515} {
		_, err := layout.RenderConfig(base)

		require.ErrorIs(t, err, ports.ErrBaseOutOfRange, base)
	}
}

func TestRenderConfigRejectsNewlineInPath(t *testing.T) {
	layout := Layout{configDir: "/data/DeskLink/sun\nshine"}

	_, err := layout.RenderConfig(48989)

	require.ErrorIs(t, err, ErrConfigDirInvalid)
}

func TestWriteConfigCreatesDirsAndReplacesAtomically(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, layout.WriteConfig(48989))
	require.NoError(t, layout.WriteConfig(49089))

	content, err := os.ReadFile(layout.ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(content), "port = 49089\n")
	assert.NotContains(t, string(content), "port = 48989\n")

	entries, err := os.ReadDir(layout.ConfigDir())
	require.NoError(t, err)

	for _, entry := range entries {
		assert.False(t, strings.HasSuffix(entry.Name(), ".part"), "残留临时文件 %s", entry.Name())
	}

	for _, dir := range []string{filepath.Dir(layout.CertFile()), layout.HomeDir()} {
		info, err := os.Stat(dir)
		require.NoError(t, err)
		assert.True(t, info.IsDir())
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(layout.ConfigFile())
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestWriteConfigDoesNotWriteWhenBaseInvalid(t *testing.T) {
	layout := newTestLayout(t)

	require.ErrorIs(t, layout.WriteConfig(80), ports.ErrBaseOutOfRange)

	_, err := os.Stat(layout.ConfigFile())
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestLoadOrCreateInstanceGeneratesAndReusesCredentials(t *testing.T) {
	layout := newTestLayout(t)

	first, err := layout.LoadOrCreateInstance()
	require.NoError(t, err)

	assert.Equal(t, InstanceUsername, first.Username)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{32}$`), first.Password)
	assert.Equal(t, 0, first.LastBase)

	second, err := layout.LoadOrCreateInstance()
	require.NoError(t, err)
	assert.Equal(t, first, second)

	if runtime.GOOS != "windows" {
		info, err := os.Stat(layout.InstanceFile())
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestLoadOrCreateInstanceGeneratesDifferentPasswordPerInstance(t *testing.T) {
	first, err := newTestLayout(t).LoadOrCreateInstance()
	require.NoError(t, err)

	second, err := newTestLayout(t).LoadOrCreateInstance()
	require.NoError(t, err)

	assert.NotEqual(t, first.Password, second.Password)
}

func TestSaveInstanceKeepsLastBase(t *testing.T) {
	layout := newTestLayout(t)

	instance, err := layout.LoadOrCreateInstance()
	require.NoError(t, err)

	instance.LastBase = 49189
	require.NoError(t, layout.SaveInstance(instance))

	reloaded, err := layout.LoadOrCreateInstance()
	require.NoError(t, err)
	assert.Equal(t, 49189, reloaded.LastBase)
	assert.Equal(t, instance.Password, reloaded.Password)
}

func TestLoadOrCreateInstanceRejectsBrokenFileWithoutOverwriting(t *testing.T) {
	layout := newTestLayout(t)
	require.NoError(t, layout.EnsureDirs())

	cases := map[string]string{
		"JSON 损坏":  "{not json",
		"缺少密码":     `{"username":"desklink","password":"","lastBase":0}`,
		"缺少用户名":    `{"username":"","password":"abc","lastBase":0}`,
		"空文件":      "",
		"字段类型错误":   `{"username":1}`,
		"顶层是数组":    "[]",
		"只有端口没有凭据": `{"lastBase":48989}`,
	}

	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(layout.InstanceFile(), []byte(content), 0o600))

			_, err := layout.LoadOrCreateInstance()
			require.Error(t, err)

			after, readErr := os.ReadFile(layout.InstanceFile())
			require.NoError(t, readErr)
			assert.Equal(t, content, string(after))
		})
	}
}

func TestIsPortSetFree(t *testing.T) {
	base := pickFreeBase(t)
	portSet, err := ports.DerivePortSet(base)
	require.NoError(t, err)

	assert.True(t, IsPortSetFree(portSet))
}

func TestIsPortSetFreeDetectsOccupiedPorts(t *testing.T) {
	base := pickFreeBase(t)
	portSet, err := ports.DerivePortSet(base)
	require.NoError(t, err)

	t.Run("回环 TCP 被占用", func(t *testing.T) {
		listener, err := net.Listen("tcp", net.JoinHostPort(LoopbackHost, strconv.Itoa(portSet.TCP[3])))
		require.NoError(t, err)

		defer func() {
			_ = listener.Close()
		}()

		assert.False(t, IsPortSetFree(portSet))
	})

	t.Run("通配地址 TCP 被占用", func(t *testing.T) {
		listener, err := net.Listen("tcp", ":"+strconv.Itoa(portSet.TCP[0]))
		require.NoError(t, err)

		defer func() {
			_ = listener.Close()
		}()

		assert.False(t, IsPortSetFree(portSet))
	})

	t.Run("回环 UDP 被占用", func(t *testing.T) {
		connection, err := net.ListenPacket("udp", net.JoinHostPort(LoopbackHost, strconv.Itoa(portSet.UDP[2])))
		require.NoError(t, err)

		defer func() {
			_ = connection.Close()
		}()

		assert.False(t, IsPortSetFree(portSet))
	})

	assert.True(t, IsPortSetFree(portSet), "释放后应恢复空闲")
}

func TestWithConfigFileOverridesOnlyConfigFile(t *testing.T) {
	base := t.TempDir()
	layout := newTestLayout(t)
	overridePath := filepath.Join(base, "DeskLink", "sunshine", "config", "sunshine.conf")

	overridden, err := layout.WithConfigFile(overridePath)

	require.NoError(t, err)
	assert.Equal(t, overridePath, overridden.ConfigFile())
	assert.Equal(t, layout.ConfigDir(), overridden.ConfigDir())
	assert.Equal(t, layout.StateFile(), overridden.StateFile())
	assert.Equal(t, layout.AppsFile(), overridden.AppsFile())
	assert.Equal(t, layout.KeyFile(), overridden.KeyFile())
	assert.Equal(t, layout.CertFile(), overridden.CertFile())
	assert.Equal(t, layout.LogFile(), overridden.LogFile())
	assert.Equal(t, layout.InstanceFile(), overridden.InstanceFile())
	assert.Equal(t, filepath.Join(layout.ConfigDir(), "sunshine.conf"), layout.ConfigFile(), "原布局不受影响")
}

func TestWithConfigFileRejectsInvalidPath(t *testing.T) {
	base := t.TempDir()
	layout := newTestLayout(t)

	cases := []struct {
		name string
		path string
	}{
		{name: "空路径", path: ""},
		{name: "相对路径", path: "DeskLink/sunshine/config/sunshine.conf"},
		{name: "含 .. 段", path: filepath.Join(base, "DeskLink", "..", "sunshine.conf")},
		{name: "不含 DeskLink 目录段", path: filepath.Join(base, "Sunshine", "config", "sunshine.conf")},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := layout.WithConfigFile(testCase.path)

			require.ErrorIs(t, err, ErrConfigDirInvalid)
		})
	}
}
