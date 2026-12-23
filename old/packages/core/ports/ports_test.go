// Sunshine 弹性端口推导与选择的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package ports

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDerivePortSet(t *testing.T) {
	cases := []struct {
		name    string
		base    int
		wantTCP [4]int
		wantUDP [3]int
		wantErr error
	}{
		{
			name:    "Sunshine 标准基准端口",
			base:    StandardBase,
			wantTCP: [4]int{47984, 47989, 47990, 48010},
			wantUDP: [3]int{47998, 47999, 48000},
		},
		{
			name:    "第一个候选基准端口",
			base:    FirstCandidateBase,
			wantTCP: [4]int{41984, 41989, 41990, 42010},
			wantUDP: [3]int{41998, 41999, 42000},
		},
		{
			name:    "最小合法基准端口",
			base:    MinBase,
			wantTCP: [4]int{1024, 1029, 1030, 1050},
			wantUDP: [3]int{1038, 1039, 1040},
		},
		{
			name:    "最大合法基准端口",
			base:    MaxBase,
			wantTCP: [4]int{65509, 65514, 65515, 65535},
			wantUDP: [3]int{65523, 65524, 65525},
		},
		{
			name:    "低于范围",
			base:    MinBase - 1,
			wantErr: ErrBaseOutOfRange,
		},
		{
			name:    "高于范围",
			base:    MaxBase + 1,
			wantErr: ErrBaseOutOfRange,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DerivePortSet(tc.base)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.base, got.Base)
			assert.Equal(t, tc.wantTCP, got.TCP)
			assert.Equal(t, tc.wantUDP, got.UDP)
		})
	}
}

func TestCandidateBases(t *testing.T) {
	bases := CandidateBases()

	require.Len(t, bases, CandidateCount)
	assert.Equal(t, 41989, bases[0])
	assert.Equal(t, 42089, bases[1])
	assert.Equal(t, 43889, bases[len(bases)-1])

	// 相邻候选端口组不重叠：上一组最大端口 P+21 小于下一组最小端口 P'-5
	for index := 1; index < len(bases); index++ {
		previous, err := DerivePortSet(bases[index-1])
		require.NoError(t, err)
		current, err := DerivePortSet(bases[index])
		require.NoError(t, err)
		assert.Less(t, previous.TCP[3], current.TCP[0])
	}
}

func TestSelectPortSet(t *testing.T) {
	cases := []struct {
		name         string
		previousBase int
		busyBases    []int
		wantBase     int
		wantErr      error
	}{
		{
			name:         "没有上次记录时取第一个候选",
			previousBase: 0,
			wantBase:     41989,
		},
		{
			name:         "上次端口组空闲时沿用",
			previousBase: 43589,
			wantBase:     43589,
		},
		{
			name:         "上次端口组被占用时取第一个空闲候选",
			previousBase: 41989,
			busyBases:    []int{41989, 42089},
			wantBase:     42189,
		},
		{
			name:         "上次记录超出范围时忽略并取候选",
			previousBase: 70000,
			wantBase:     41989,
		},
		{
			name:         "只剩最后一个候选空闲",
			previousBase: 0,
			busyBases:    busyRange(41989, 43789),
			wantBase:     43889,
		},
		{
			name:         "全部候选都被占用",
			previousBase: 0,
			busyBases:    busyRange(41989, 43889),
			wantErr:      ErrNoFreePortSet,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			busy := make(map[int]bool)

			for _, base := range tc.busyBases {
				busy[base] = true
			}

			isFree := func(set PortSet) bool {
				return !busy[set.Base]
			}

			got, err := SelectPortSet(tc.previousBase, isFree)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.wantBase, got.Base)
		})
	}
}

func TestSelectPortSetFromUsesGivenCandidates(t *testing.T) {
	isFree := func(set PortSet) bool {
		return set.Base != 42089
	}

	got, err := SelectPortSetFrom(0, []int{42089, 42189}, isFree)
	require.NoError(t, err)
	assert.Equal(t, 42189, got.Base)

	_, err = SelectPortSetFrom(0, []int{42089}, isFree)
	require.ErrorIs(t, err, ErrNoFreePortSet)
}

// busyRange 返回从 first 到 last（含）按 CandidateStep 递增的基准端口。
func busyRange(first int, last int) []int {
	bases := make([]int, 0)

	for base := first; base <= last; base += CandidateStep {
		bases = append(bases, base)
	}

	return bases
}
