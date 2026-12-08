// 接收目录校验策略的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package filerecv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsPathWithinHandlesWindowsPaths(t *testing.T) {
	testCases := []struct {
		name              string
		parent            string
		child             string
		isCaseInsensitive bool
		isWithin          bool
	}{
		{name: "子目录忽略大小写", parent: `C:\Users\bob`, child: `c:\USERS\Bob\Downloads`, isCaseInsensitive: true, isWithin: true},
		{name: "子目录", parent: `C:\Users\bob`, child: `C:\Users\bob\Downloads`, isCaseInsensitive: true, isWithin: true},
		{name: "目录自身", parent: `C:\Users\bob`, child: `C:\Users\bob`, isCaseInsensitive: true, isWithin: true},
		{name: "末尾带分隔符", parent: `C:\Users\bob\`, child: `C:\Users\bob\x`, isCaseInsensitive: true, isWithin: true},
		{name: "系统目录", parent: `C:\Users\bob`, child: `C:\Windows\System32`, isCaseInsensitive: true, isWithin: false},
		{name: "其他用户目录", parent: `C:\Users\bob`, child: `C:\Users\alice\x`, isCaseInsensitive: true, isWithin: false},
		{name: "名称前缀相同的兄弟目录", parent: `C:\Users\bob`, child: `C:\Users\bobby`, isCaseInsensitive: true, isWithin: false},
		{name: "上级目录", parent: `C:\Users\bob`, child: `C:\Users`, isCaseInsensitive: true, isWithin: false},
		{name: "大小写敏感时大小写不同", parent: "/home/bob", child: "/home/Bob/x", isCaseInsensitive: false, isWithin: false},
		{name: "大小写敏感时子目录", parent: "/home/bob", child: "/home/bob/x", isCaseInsensitive: false, isWithin: true},
		{name: "父路径为空", parent: "", child: `C:\Users\bob`, isCaseInsensitive: true, isWithin: false},
	}

	for _, testCase := range testCases {
		assert.Equal(t, testCase.isWithin, isPathWithin(testCase.parent, testCase.child, testCase.isCaseInsensitive), testCase.name)
	}
}

func TestOpenReceiveRootAcceptsDirectoryWithoutPrivilege(t *testing.T) {
	root, err := openReceiveRoot(t.TempDir(), directoryPolicy{})

	require.NoError(t, err)
	assert.NoError(t, root.Close())
}

func TestOpenReceiveRootReportsMissingDirectoryAndFile(t *testing.T) {
	directory := t.TempDir()
	filePath := filepath.Join(directory, "occupied")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))

	_, missingErr := openReceiveRoot(filepath.Join(directory, "missing"), directoryPolicy{})
	_, fileErr := openReceiveRoot(filePath, directoryPolicy{})

	assert.Error(t, missingErr)
	assert.Error(t, fileErr)
}
