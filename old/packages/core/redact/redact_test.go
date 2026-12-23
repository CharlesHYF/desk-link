// 校验文本脱敏对邮箱、IP、私钥、密钥串与凭据字段的处理
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package redact

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMaskEmail(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "普通邮箱", input: "alice@example.com", want: "a***@example.com"},
		{name: "单字符本地部分", input: "a@example.com", want: "a***@example.com"},
		{name: "没有 @", input: "alice", want: "***"},
		{name: "空串", input: "", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, MaskEmail(test.input))
		})
	}
}

func TestMaskIP(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "IPv4", input: "100.64.1.23", want: "100.64.1.x"},
		{name: "IPv6", input: "fd7a:115c:a1e0::1234", want: "fd7a:115c:a1e0::x"},
		{name: "无法解析", input: "not-an-ip", want: "not-an-ip"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, MaskIP(test.input))
		})
	}
}

func TestRedactText(t *testing.T) {
	pemBlock := "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7\nabcdef\n-----END PRIVATE KEY-----"

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "邮箱", input: "login alice@example.com ok", want: "login a***@example.com ok"},
		{name: "IPv4 保留端口", input: "peer 100.64.1.23:47989 up", want: "peer 100.64.1.x:47989 up"},
		{name: "IPv6", input: "addr fd7a:115c:a1e0::1234 up", want: "addr fd7a:115c:a1e0::x up"},
		{name: "IPv6 带冒号结尾", input: "addr fd7a:115c:a1e0::1234: failed", want: "addr fd7a:115c:a1e0::x: failed"},
		{name: "PEM 私钥块", input: "before\n" + pemBlock + "\nafter", want: "before\n[已移除私钥]\nafter"},
		{name: "PEM 私钥块没有结束行", input: "before\n-----BEGIN RSA PRIVATE KEY-----\nMIIE", want: "before\n[已移除私钥]"},
		{name: "tskey", input: "key tskey-auth-kAbC123-xyz789 end", want: "key [已移除密钥] end"},
		{name: "nodekey", input: "node nodekey:0123456789abcdef0123 end", want: "node [已移除密钥] end"},
		{name: "privkey", input: "privkey:0123456789abcdef0123", want: "[已移除密钥]"},
		{name: "code 等号", input: "pair code=123456 done", want: "pair code=*** done"},
		{name: "大小写不敏感", input: "PIN=4321 Password=abc12345", want: "PIN=*** Password=***"},
		{name: "JSON 密码", input: `{"password":"abc12345","name":"x"}`, want: `{"password":"***","name":"x"}`},
		{name: "JSON 冒号后有空格", input: `{"token": "abc"}`, want: `{"token": "***"}`},
		{name: "引号值含空格", input: `secret="a b c" tail`, want: `secret="***" tail`},
		{name: "驼峰字段名", input: `{"temporaryCode":"123456"}`, want: `{"temporaryCode":"***"}`},
		{name: "credential 与 secret", input: "credential=abc secret=def", want: "credential=*** secret=***"},
		{name: "设备名保持原样", input: "device work-mac connected", want: "device work-mac connected"},
		{name: "回环地址保持原样", input: "listen 127.0.0.1:47980", want: "listen 127.0.0.1:47980"},
		{name: "IPv6 回环保持原样", input: "listen ::1", want: "listen ::1"},
		{name: "时间不是 IPv6", input: "at 12:30:45 done", want: "at 12:30:45 done"},
		{name: "非法 IPv4 保持原样", input: "version 999.1.1.1", want: "version 999.1.1.1"},
		{name: "空串", input: "", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, RedactText(test.input))
		})
	}
}

func TestRedactTextHandlesMultipleSecretsInOneLine(t *testing.T) {
	input := "alice@example.com from 100.64.1.23 code=111111 password=abc12345"
	want := "a***@example.com from 100.64.1.x code=*** password=***"

	assert.Equal(t, want, RedactText(input))
}

func TestRedactTextIsIdempotent(t *testing.T) {
	input := "a fd7a:115c:a1e0::1234 b 100.64.1.23 c alice@example.com d code=123456"
	once := RedactText(input)

	assert.Equal(t, once, RedactText(once))
}

// 以下常量是测试用的配对参数十六进制值，长度与格式接近 Moonlight 实际请求。
const (
	testPairingSalt      = "3fb3e35f0a1b2c3d4e5f60718293a4b5"
	testClientChallenge  = "49ca825b00112233445566778899aabb"
	testServerChallenge  = "7d06ab65ccddeeff0011223344556677"
	testClientSecret     = "c98dec7e8899aabbccddeeff00112233"
	testClientCert       = "2d2d2d2d2d424547494e204345525449"
	testRemoteInputKey   = "0f1e2d3c4b5a69788796a5b4c3d2e1f0"
	testPairingUniqueID  = "a2bf2351c0ffee00"
	testPairingRequestID = "4d3661a2-1111-2222-3333-444455556666"
)

func TestRedactTextMasksPairingParametersInMoonlightRequests(t *testing.T) {
	requestPrefix := `Qt Info: Executing request: "http://[::1]:41989/pair?uniqueid=` + testPairingUniqueID + `&uuid=` + testPairingRequestID + `&devicename=roth&updateState=1`

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "getservercert 的 salt 与 clientcert",
			input: requestPrefix + `&phrase=getservercert&salt=` + testPairingSalt + `&clientcert=` + testClientCert + `"`,
			want:  requestPrefix + `&phrase=getservercert&salt=***&clientcert=***"`,
		},
		{
			name:  "clientchallenge",
			input: requestPrefix + `&clientchallenge=` + testClientChallenge + `"`,
			want:  requestPrefix + `&clientchallenge=***"`,
		},
		{
			name:  "serverchallengeresp",
			input: requestPrefix + `&serverchallengeresp=` + testServerChallenge + `"`,
			want:  requestPrefix + `&serverchallengeresp=***"`,
		},
		{
			name:  "clientpairingsecret",
			input: requestPrefix + `&clientpairingsecret=` + testClientSecret + `&updateState=1`,
			want:  requestPrefix + `&clientpairingsecret=***&updateState=1`,
		},
		{
			name:  "launch 的 rikey 保留 rikeyid",
			input: `Executing request: "https://[::1]:41984/launch?uniqueid=` + testPairingUniqueID + `&appid=1&rikey=` + testRemoteInputKey + `&rikeyid=12345"`,
			want:  `Executing request: "https://[::1]:41984/launch?uniqueid=` + testPairingUniqueID + `&appid=1&rikey=***&rikeyid=12345"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, RedactText(test.input))
		})
	}
}

func TestRedactTextMasksPairingParametersInSunshineDebugLog(t *testing.T) {
	input := "[2026-12-11 15:45:15.123]: Debug: uniqueid -- " + testPairingUniqueID + "\n" +
		"[2026-12-11 15:45:15.123]: Debug: devicename -- roth\n" +
		"[2026-12-11 15:45:15.123]: Debug: phrase -- getservercert\n" +
		"[2026-12-11 15:45:15.123]: Debug: salt -- " + testPairingSalt + "\n" +
		"[2026-12-11 15:45:15.123]: Debug: clientcert -- " + testClientCert + "\n" +
		"[2026-12-11 15:45:16.123]: Debug: clientchallenge -- " + testClientChallenge + "\n" +
		"[2026-12-11 15:45:17.123]: Debug: serverchallengeresp -- " + testServerChallenge + "\n" +
		"[2026-12-11 15:45:18.123]: Debug: clientpairingsecret -- " + testClientSecret + "\n" +
		"[2026-12-11 15:45:19.123]: Debug: rikey -- " + testRemoteInputKey + "\n"
	want := "[2026-12-11 15:45:15.123]: Debug: uniqueid -- " + testPairingUniqueID + "\n" +
		"[2026-12-11 15:45:15.123]: Debug: devicename -- roth\n" +
		"[2026-12-11 15:45:15.123]: Debug: phrase -- getservercert\n" +
		"[2026-12-11 15:45:15.123]: Debug: salt -- ***\n" +
		"[2026-12-11 15:45:15.123]: Debug: clientcert -- ***\n" +
		"[2026-12-11 15:45:16.123]: Debug: clientchallenge -- ***\n" +
		"[2026-12-11 15:45:17.123]: Debug: serverchallengeresp -- ***\n" +
		"[2026-12-11 15:45:18.123]: Debug: clientpairingsecret -- ***\n" +
		"[2026-12-11 15:45:19.123]: Debug: rikey -- ***\n"

	assert.Equal(t, want, RedactText(input))
}

func TestRedactTextMasksPairingValuesInResponseXML(t *testing.T) {
	input := "<root><paired>1</paired><challengeresponse>" + testServerChallenge + "</challengeresponse><pairingsecret>" + testClientSecret + "</pairingsecret></root>"
	want := "<root><paired>1</paired><challengeresponse>***</challengeresponse><pairingsecret>***</pairingsecret></root>"

	assert.Equal(t, want, RedactText(input))
}

func TestRedactTextKeepsPairingLocatorFields(t *testing.T) {
	input := `/pair?uniqueid=` + testPairingUniqueID + `&uuid=` + testPairingRequestID + `&devicename=roth&updateState=1&phrase=pairchallenge`

	assert.Equal(t, input, RedactText(input))
}

func TestRedactTextMasksPairingParametersIdempotently(t *testing.T) {
	input := `/pair?salt=` + testPairingSalt + `&clientpairingsecret=` + testClientSecret + `" serverchallenge -- ` + testServerChallenge
	once := RedactText(input)

	assert.Equal(t, once, RedactText(once))
	assert.NotContains(t, once, testPairingSalt)
	assert.NotContains(t, once, testClientSecret)
	assert.NotContains(t, once, testServerChallenge)
}
