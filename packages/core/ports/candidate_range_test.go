// 候选端口范围不进入系统动态端口段的回归测试
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package ports

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dynamicPortRangeStart 是 Windows 与 macOS 系统动态端口段的起点。
const dynamicPortRangeStart = 49152

func TestCandidatePortsStayBelowDynamicPortRange(t *testing.T) {
	cases := []struct {
		name  string
		bases []int
	}{
		{name: "被控端候选", bases: CandidateBases()},
		{name: "控制端回环候选", bases: LoopbackCandidateBases()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Len(t, tc.bases, CandidateCount)

			for _, base := range tc.bases {
				portSet, err := DerivePortSet(base)
				require.NoError(t, err)

				assert.Less(t, portSet.TCP[3], dynamicPortRangeStart, "基准 %d 的 P+21 落入动态端口段", base)
				assert.Less(t, portSet.UDP[2], dynamicPortRangeStart, "基准 %d 的 P+11 落入动态端口段", base)
			}
		})
	}
}

func TestHostAndLoopbackCandidateRangesDoNotOverlap(t *testing.T) {
	hostBases := CandidateBases()
	loopbackBases := LoopbackCandidateBases()

	hostLast, err := DerivePortSet(hostBases[len(hostBases)-1])
	require.NoError(t, err)
	loopbackFirst, err := DerivePortSet(loopbackBases[0])
	require.NoError(t, err)

	assert.Less(t, hostLast.TCP[3], loopbackFirst.TCP[0])
}

func TestCandidateRangesAvoidStandardPortsAndRemoteAPIPort(t *testing.T) {
	standardSet, err := DerivePortSet(StandardBase)
	require.NoError(t, err)

	allBases := append(CandidateBases(), LoopbackCandidateBases()...)

	for _, base := range allBases {
		portSet, err := DerivePortSet(base)
		require.NoError(t, err)

		assert.Less(t, portSet.TCP[3], RemoteAPIPort, "基准 %d 的 P+21 与 RemoteAPIPort 重叠或越过", base)
		assert.Less(t, portSet.TCP[3], standardSet.TCP[0], "基准 %d 的 P+21 与标准端口组重叠或越过", base)
	}
}
