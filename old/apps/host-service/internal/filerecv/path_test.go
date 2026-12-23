// 上传相对路径校验的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package filerecv

import (
	"testing"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRelativePathAcceptsValidPaths(t *testing.T) {
	testCases := []struct {
		name         string
		rawPath      string
		wantSegments []string
	}{
		{name: "单个文件", rawPath: "a.txt", wantSegments: []string{"a.txt"}},
		{name: "子目录", rawPath: "photos/2026/a.jpg", wantSegments: []string{"photos", "2026", "a.jpg"}},
		{name: "反斜杠转换为斜杠", rawPath: "photos\\a.jpg", wantSegments: []string{"photos", "a.jpg"}},
		{name: "去掉当前目录段", rawPath: "./photos/./a.jpg", wantSegments: []string{"photos", "a.jpg"}},
		{name: "合并连续斜杠", rawPath: "photos/" + "/a.jpg", wantSegments: []string{"photos", "a.jpg"}},
		{name: "中文与空格", rawPath: "我的 照片/图 1.png", wantSegments: []string{"我的 照片", "图 1.png"}},
		{name: "点开头的文件", rawPath: ".gitignore", wantSegments: []string{".gitignore"}},
		{name: "包含两个点的文件名", rawPath: "a..b.txt", wantSegments: []string{"a..b.txt"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			segments, err := parseRelativePath(testCase.rawPath)

			require.NoError(t, err)
			assert.Equal(t, testCase.wantSegments, segments)
		})
	}
}

func TestParseRelativePathRejectsInvalidPaths(t *testing.T) {
	testCases := []struct {
		name    string
		rawPath string
	}{
		{name: "空路径", rawPath: ""},
		{name: "只有斜杠段", rawPath: "./"},
		{name: "上级目录", rawPath: "../x"},
		{name: "中间的上级目录", rawPath: "a/../../x"},
		{name: "反斜杠上级目录", rawPath: "..\\x"},
		{name: "单独的上级目录", rawPath: ".."},
		{name: "unix 绝对路径", rawPath: "/etc/passwd"},
		{name: "网络共享路径", rawPath: "\\\\server\\share\\a.txt"},
		{name: "盘符反斜杠", rawPath: "C:\\Windows\\a.txt"},
		{name: "盘符斜杠", rawPath: "C:/Windows/a.txt"},
		{name: "盘符相对路径", rawPath: "C:a.txt"},
		{name: "备用数据流", rawPath: "a.txt:stream"},
		{name: "包含 NUL", rawPath: "a\x00.txt"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := parseRelativePath(testCase.rawPath)

			assert.ErrorIs(t, err, remoteapi.ErrUploadInvalid)
		})
	}
}
