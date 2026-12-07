package handlers

import (
	"encoding/json"
	"testing"

	"github.com/hoshinonyaruko/gensokyo/callapi"
)

// TestRealtimeActionsRegistered 验证 8 个真实接口都已注册，调用不再落到 1404。
func TestRealtimeActionsRegistered(t *testing.T) {
	client := &contractTestClient{}
	actions := []string{
		"get_stranger_info", "get_group_system_msg", "get_image", "get_record",
		"clean_cache", "get_cookies", "get_csrf_token", "get_credentials",
	}
	for _, action := range actions {
		raw := callapi.CallAPIFromDict(client, nil, nil, callapi.ActionMessage{
			Action: action,
			Echo:   "echo-" + action,
		})
		var got map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Errorf("%s 回执非 JSON: %v (%s)", action, err, raw)
			continue
		}
		if got["retcode"] == float64(1404) {
			t.Errorf("%s 仍返回 1404 未知 action: %s", action, raw)
		}
		if _, ok := got["echo"]; !ok {
			t.Errorf("%s 缺少 echo: %s", action, raw)
		}
	}
}

// TestGetImageRealtime 验证 get_image 真实下载并转 base64。
func TestGetImageRealtime(t *testing.T) {
	client := &contractTestClient{}

	// base64:// 前缀：直接透传
	raw := callapi.CallAPIFromDict(client, nil, nil, callapi.ActionMessage{
		Action: "get_image",
		Params: callapi.ParamsContent{File: "base64://QUJD"},
		Echo:   "img",
	})
	var got map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("回执非 JSON: %v (%s)", err, raw)
	}
	if got["retcode"] != float64(0) {
		t.Fatalf("应成功: %s", raw)
	}
	data, _ := got["data"].(map[string]interface{})
	if data == nil || data["file"] != "QUJD" {
		t.Errorf("file 应透传 base64: %s", raw)
	}

	// 缺少 file：参数错误
	raw = callapi.CallAPIFromDict(client, nil, nil, callapi.ActionMessage{Action: "get_image"})
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("回执非 JSON: %v", err)
	}
	if got["retcode"] != float64(1400) {
		t.Errorf("缺 file 应回 1400: %s", raw)
	}
}

// TestCredentialsRealtime 验证 get_cookies 系列返回真实注入的 token。
func TestCredentialsRealtime(t *testing.T) {
	client := &contractTestClient{}
	const fakeToken = "real-access-token-from-official"
	old := BotAccessToken
	BotAccessToken = func() string { return fakeToken }
	defer func() { BotAccessToken = old }()

	cases := map[string]string{
		"get_cookies":     "cookies",
		"get_csrf_token":  "csrf_token",
		"get_credentials": "cookies", // 同时含 csrf_token
	}
	for action, field := range cases {
		raw := callapi.CallAPIFromDict(client, nil, nil, callapi.ActionMessage{Action: action, Echo: action})
		var got map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Errorf("%s 回执非 JSON: %v", action, err)
			continue
		}
		if got["retcode"] != float64(0) {
			t.Errorf("%s 应成功: %s", action, raw)
		}
		data, _ := got["data"].(map[string]interface{})
		if data == nil || data[field] != fakeToken {
			t.Errorf("%s 应返回真实 token: %s", action, raw)
		}
	}
}

// TestCredentialsNoToken 验证 token 未注入时不伪造、回失败。
func TestCredentialsNoToken(t *testing.T) {
	client := &contractTestClient{}
	old := BotAccessToken
	BotAccessToken = nil
	defer func() { BotAccessToken = old }()

	raw := callapi.CallAPIFromDict(client, nil, nil, callapi.ActionMessage{Action: "get_cookies"})
	var got map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("回执非 JSON: %v", err)
	}
	if got["retcode"] == float64(0) {
		t.Errorf("token 未注入时不应伪造成功: %s", raw)
	}
}
