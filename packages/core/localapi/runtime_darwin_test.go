// 核验生命周期文件的静态权限边界
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import (
	"os"
	"syscall"
	"testing"
)

type testRuntimeFileInfo struct {
	os.FileInfo
	gid  uint32
	mode os.FileMode
}

func (info testRuntimeFileInfo) Sys() any {
	return &syscall.Stat_t{Uid: 0, Gid: info.gid}
}

func (info testRuntimeFileInfo) Mode() os.FileMode {
	return info.mode
}

func TestRuntimeFileAccessMatchesReadScope(t *testing.T) {
	for _, fixture := range []struct {
		name string
		gid  uint32
		mode os.FileMode
	}{
		{DiscoveryFileName, 80, 0644},
		{runtimeStopResultFileName, 20, 0640},
		{runtimeIntentFileName, 80, 0640},
	} {
		info := testRuntimeFileInfo{gid: fixture.gid, mode: fixture.mode}
		if verifyRuntimePathTrust(fixture.name, info) == nil {
			t.Errorf("权限检查接受了超出读取范围的 %s gid=%d mode=%04o", fixture.name, fixture.gid, fixture.mode)
		}
	}
}

func TestRuntimeFileAccessAcceptsActualAdminAndPrivateModes(t *testing.T) {
	adminGID, err := getRuntimeAdminGID()
	if err != nil {
		t.Fatal(err)
	}

	allowed := []struct {
		name string
		gid  uint32
		mode os.FileMode
	}{
		{DiscoveryFileName, adminGID, 0o640},
		{runtimeStopResultFileName, adminGID, 0o440},
		{runtimeStopResultFileName, 0, 0o600},
		{runtimeIntentFileName, 0, 0o600},
	}
	for _, fixture := range allowed {
		if err := verifyRuntimePathTrust(fixture.name, testRuntimeFileInfo{gid: fixture.gid, mode: fixture.mode}); err != nil {
			t.Errorf("%s 的受控读取配置被拒绝: %v", fixture.name, err)
		}
	}

	if err := verifyRuntimePathTrust(t.TempDir(), testRuntimeFileInfo{mode: os.ModeDir | 0o755}); err == nil {
		t.Fatal("临时测试路径的非受信父级必须被拒绝")
	}
}
