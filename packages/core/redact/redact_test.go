// 校验文本脱敏对邮箱、IP、私钥、密钥串与凭据字段的处理
// 创建日期：2026-12-08
// 修改日期：2026-12-08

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
