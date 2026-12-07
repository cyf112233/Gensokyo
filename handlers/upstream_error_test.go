package handlers

import (
	"errors"
	"strings"
	"testing"

	"github.com/tencent-connect/botgo/errs"
)

// TestActionIDStringFormatsNumbers actionIDString 必须把 JSON 数字还原成十进制整数字符串，
// 不能出现 fmt.Sprint(float64) 的科学计数法（1.234e+09），否则下游 idmap 反查必然失败。
func TestActionIDStringFormatsNumbers(t *testing.T) {
	cases := []struct {
		name string
		in   interface{}
		want string
	}{
		{"big float64", float64(1234567890), "1234567890"},
		{"float64 integral", float64(499967399), "499967399"},
		{"int64", int64(1234567890), "1234567890"},
		{"int", 42, "42"},
		{"uint64", uint64(1234567890), "1234567890"},
		{"string trimmed", " 123 ", "123"},
		{"nil", nil, ""},
	}
	for _, c := range cases {
		if got := actionIDString(c.in); got != c.want {
			t.Errorf("%s: actionIDString(%v) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// TestWithUpstreamHint 官方错误码要翻译成可执行提示，未知码保留原始信息不吞掉。
func TestWithUpstreamHint(t *testing.T) {
	raw := errors.New(`code:400, text:{"message":"消息超过撤回时限","code":40064004}`)
	got := withUpstreamHint(raw, "撤回")
	if !strings.Contains(got, "40064004") || !strings.Contains(got, "2 分钟") {
		t.Errorf("40064004 应翻译为 2 分钟时限: %q", got)
	}

	unknown := errors.New("dial tcp: connection refused")
	got = withUpstreamHint(unknown, "撤回")
	if !strings.Contains(got, "撤回失败") || !strings.Contains(got, "connection refused") {
		t.Errorf("未知错误应保留原文: %q", got)
	}

	if withUpstreamHint(nil, "撤回") != "" {
		t.Errorf("nil error 应返回空串")
	}
}

// TestWithUpstreamHintUsesSDKCode 错误通过 botgo errs.Err 返回时按结构体 code 匹配，
// 即使 Text() 里没有数字也能命中。
func TestWithUpstreamHintUsesSDKCode(t *testing.T) {
	sdkErr := errs.New(11253, "应用无接口访问权限", "trace-123")
	got := withUpstreamHint(sdkErr, "移出成员")
	if !strings.Contains(got, "11253") || !strings.Contains(got, "内邀") {
		t.Errorf("SDK code 11253 应命中内邀提示: %q", got)
	}
	if !strings.Contains(got, "trace-123") {
		t.Errorf("trace_id 应保留: %q", got)
	}
}
