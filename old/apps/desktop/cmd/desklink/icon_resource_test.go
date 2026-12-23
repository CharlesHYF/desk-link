// 校验桌面应用与安装器的 Windows 图标资源文件存在且架构正确
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWindowsIconResourcesMatchTargetArch(t *testing.T) {
	machines := map[string]uint16{
		"amd64": 0x8664,
		"arm64": 0xAA64,
	}
	dirs := []string{
		".",

		filepath.Join("..", "..", "..", "installer", "cmd", "desklink-setup"),
	}

	for _, dir := range dirs {
		for arch, machine := range machines {
			path := filepath.Join(dir, "rsrc_windows_"+arch+".syso")
			content, err := os.ReadFile(path)
			require.NoError(t, err, "缺少 Windows 图标资源，exe 会显示默认图标：%s", path)
			require.Greater(t, len(content), 2)

			assert.Equal(t, machine, binary.LittleEndian.Uint16(content), "资源文件架构不符：%s", path)
			assert.True(t, bytes.Contains(content, []byte(".rsrc")), "资源文件缺少 .rsrc 节：%s", path)
		}
	}
}
