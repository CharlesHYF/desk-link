// 设备 ID 与验证码格式规则、校验值算法与固定密码参数范围的测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package authproof

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testKDFParams 是项目当前使用的 argon2id 参数。
var testKDFParams = KDFParams{
	Salt:        bytes.Repeat([]byte{7}, 16),
	MemoryKiB:   19 * 1024,
	Iterations:  2,
	Parallelism: 1,
	KeyLength:   32,
}

func TestNormalizeCodeAcceptsSpacesDashesAndLowercase(t *testing.T) {
	normalized, isValid := NormalizeCode(" pc4w-kyft ")

	assert.True(t, isValid)
	assert.Equal(t, "PC4WKYFT", normalized)

	for _, invalid := range []string{"PC4WKYF", "PC4WKYFTT", "PC4WKYF0", "PC4WKYFI", "Passw0rdLong"} {
		_, isValid = NormalizeCode(invalid)
		assert.False(t, isValid, invalid)
	}
}

func TestNormalizeDeviceCodeAllowsSpacesAndRequiresNineDigits(t *testing.T) {
	normalized, isValid := NormalizeDeviceCode("541 995 352")

	assert.True(t, isValid)
	assert.Equal(t, "541995352", normalized)

	for _, invalid := range []string{"54199535", "5419953520", "041995352", "54199535a", ""} {
		_, isValid = NormalizeDeviceCode(invalid)
		assert.False(t, isValid, invalid)
	}
}

func TestFormatDeviceCodeGroupsThreeDigits(t *testing.T) {
	assert.Equal(t, "541 995 352", FormatDeviceCode("541995352"))
	assert.Equal(t, "12345", FormatDeviceCode("12345"))
}

func TestProofsBindEveryTranscriptField(t *testing.T) {
	transcript := Transcript{
		ChallengeID:    "challenge",
		Nonce:          []byte("nonce"),
		HostDeviceCode: "541995352",
		ClientID:       "client",
		ChannelBinding: "FINGERPRINT",
	}
	salt := []byte("salt")
	digest := DigestCode("PC4WKYFT")
	expected := ComputeCodeProof(digest, salt, transcript)

	assert.Len(t, expected, ProofSize)
	assert.True(t, IsProofEqual(expected, ComputeCodeProof(digest, salt, transcript)))

	variants := []Transcript{transcript, transcript, transcript, transcript, transcript}
	variants[0].ChallengeID = "other"
	variants[1].Nonce = []byte("other")
	variants[2].HostDeviceCode = "100000000"
	variants[3].ClientID = "other"
	variants[4].ChannelBinding = ""

	for _, variant := range variants {
		assert.False(t, IsProofEqual(expected, ComputeCodeProof(digest, salt, variant)))
	}

	assert.False(t, IsProofEqual(expected, ComputeCodeProof(digest, []byte("other"), transcript)))
	assert.False(t, IsProofEqual(expected, ComputeCodeProof(DigestCode("PC4WKYFU"), salt, transcript)))
	assert.False(t, IsProofEqual(expected, ComputePasswordProof(digest[:], salt, transcript)), "两种方式的校验值互不通用")
	assert.False(t, IsProofEqual(expected, expected[:ProofSize-1]))
}

func TestFieldBoundariesAreLengthPrefixed(t *testing.T) {
	first := Transcript{ChallengeID: "ab", ClientID: "c"}
	second := Transcript{ChallengeID: "a", ClientID: "bc"}
	digest := DigestCode("PC4WKYFT")

	assert.False(t, IsProofEqual(ComputeCodeProof(digest, nil, first), ComputeCodeProof(digest, nil, second)))
}

func TestDerivePasswordHashRejectsParamsOutsideRange(t *testing.T) {
	hash, err := DerivePasswordHash("Passw0rdLong", testKDFParams)
	require.NoError(t, err)
	assert.Len(t, hash, 32)

	mutations := []func(params *KDFParams){
		func(params *KDFParams) { params.Salt = []byte{1} },
		func(params *KDFParams) { params.MemoryKiB = 1024 },
		func(params *KDFParams) { params.MemoryKiB = 1024 * 1024 },
		func(params *KDFParams) { params.Iterations = 1 },
		func(params *KDFParams) { params.Iterations = 100 },
		func(params *KDFParams) { params.Parallelism = 0 },
		func(params *KDFParams) { params.KeyLength = 16 },
	}

	for _, mutate := range mutations {
		params := testKDFParams
		mutate(&params)

		_, err = DerivePasswordHash("Passw0rdLong", params)
		require.ErrorIs(t, err, ErrInvalidKDFParams)
	}
}
