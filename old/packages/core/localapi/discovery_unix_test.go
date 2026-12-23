//go:build !windows

// 本地接口发现文件在类 Unix 系统上的属组与权限测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package localapi

import (
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteDiscoveryWithAccessKeepsGroupAndModeAcrossRestarts(t *testing.T) {
	group, err := user.LookupGroupId(strconv.Itoa(os.Getgid()))
	require.NoError(t, err)

	access := DiscoveryAccess{Mode: 0o640, GroupName: group.Name}
	path := filepath.Join(t.TempDir(), DiscoveryFileName)

	for restart := 0; restart < 3; restart++ {
		require.NoError(t, WriteDiscoveryWithAccess(path, Discovery{Address: "127.0.0.1:50000", Token: "token-" + strconv.Itoa(restart)}, access))

		info, statErr := os.Stat(path)
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm(), "第 %d 次启动后权限应保持 0640", restart)

		stat, isUnixStat := info.Sys().(*syscall.Stat_t)
		require.True(t, isUnixStat)
		assert.Equal(t, strconv.Itoa(int(stat.Gid)), group.Gid, "第 %d 次启动后属组应保持", restart)
	}
}
