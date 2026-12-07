package handlers

import (
	"encoding/json"
	"testing"

	"github.com/hoshinonyaruko/gensokyo/callapi"
)

// TestUnsupportedActionsRegistered 验证此前缺失的标准/扩展 action 都已注册 handler，
// 经分发层调用不再落到 1404「未知 action」。
func TestUnsupportedActionsRegistered(t *testing.T) {
	client := &contractTestClient{}
	for action, reason := range unsupportedActions {
		raw := callapi.CallAPIFromDict(client, nil, nil, callapi.ActionMessage{
			Action: action,
			Echo:   "echo-" + action,
		})
		var got map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Errorf("%s 回执非 JSON: %v (%s)", action, err, raw)
			continue
		}
		if got["retcode"] != float64(100) {
			t.Errorf("%s retcode: got %v, want 100 (%s)", action, got["retcode"], raw)
		}
		if got["status"] != "failed" {
			t.Errorf("%s status: got %v, want failed", action, got["status"])
		}
		if got["data"] != nil {
			t.Errorf("%s data 应为 null: %v", action, got["data"])
		}
		if got["echo"] != "echo-"+action {
			t.Errorf("%s echo 未原样回显: %v", action, got["echo"])
		}
		if got["message"] != reason {
			t.Errorf("%s message: got %q, want %q", action, got["message"], reason)
		}
	}
}

// TestCanSendChecks 验证 can_send_image / can_send_record 如实回 yes:true。
func TestCanSendChecks(t *testing.T) {
	client := &contractTestClient{}
	for _, action := range []string{"can_send_image", "can_send_record"} {
		raw := callapi.CallAPIFromDict(client, nil, nil, callapi.ActionMessage{
			Action: action,
			Echo:   action,
		})
		var got map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &got); err != nil {
			t.Errorf("%s 回执非 JSON: %v", action, err)
			continue
		}
		if got["retcode"] != float64(0) || got["status"] != "ok" {
			t.Errorf("%s 应成功: %s", action, raw)
		}
		data, _ := got["data"].(map[string]interface{})
		if data == nil || data["yes"] != true {
			t.Errorf("%s 应回 yes:true: %s", action, raw)
		}
	}
}

// TestUnsupportedActionsCount 锁定补齐范围：27 个明确失败 + 2 个检查接口 = 29 个缺口。
func TestUnsupportedActionsCount(t *testing.T) {
	if len(unsupportedActions) != 27 {
		t.Errorf("unsupportedActions 数量: got %d, want 27", len(unsupportedActions))
	}
}
