package handlers

// 回归：机器人自己发出的消息（"正在检查/正在下载"等提示）此前未在出站时记录
// message_id → 会话上下文，导致 jmbot 仅凭 message_id 调 delete_msg 时反查不到会话、
// 返回 1400。本文件钉住：出站回执补记上下文后，仅凭 message_id 即可撤回。

import (
	"testing"

	"github.com/hoshinonyaruko/gensokyo/callapi"
	"github.com/hoshinonyaruko/gensokyo/idmap"
)

// TestRememberOutboundMsgContextGroup 群出站：补记后 DeleteMsg 仅凭 message_id 推断为群撤回。
func TestRememberOutboundMsgContextGroup(t *testing.T) {
	const realMsgID = "ROBOT1.0_OUTBOUND_CTX_GROUP"
	// send_group_msg 回执前 Params.GroupID 已被覆写为真实 group_openid
	msg := &callapi.ActionMessage{
		Action: "send_group_msg",
		Params: callapi.ParamsContent{GroupID: deleteMsgGroupOpenID},
	}
	rememberOutboundMsgContext(realMsgID, msg)

	kind, openID, ok := idmap.GetMsgContext(realMsgID)
	if !ok || kind != "group" || openID != deleteMsgGroupOpenID {
		t.Fatalf("出站群上下文未记录: kind=%q openID=%q ok=%v", kind, openID, ok)
	}

	api := &deleteMsgTestAPI{}
	client := &contractTestClient{}
	raw, err := DeleteMsg(client, api, nil, callapi.ActionMessage{
		Action: "delete_msg",
		Params: callapi.ParamsContent{MessageID: deleteMsgMessageID(t, realMsgID)},
		Echo:   "outbound-ctx-group",
	})
	if err != nil {
		t.Fatalf("DeleteMsg: %v", err)
	}
	if api.groupCalls != 1 || api.c2cCalls != 0 {
		t.Fatalf("应推断为群撤回: group=%d c2c=%d", api.groupCalls, api.c2cCalls)
	}
	if api.groupID != deleteMsgGroupOpenID || api.messageID != realMsgID {
		t.Errorf("撤回入参错误: group=%q msg=%q", api.groupID, api.messageID)
	}
	assertDeleteMsgOK(t, client, raw, "outbound-ctx-group")
}

// TestRememberOutboundMsgContextC2C 私聊出站：补记后 DeleteMsg 仅凭 message_id 推断为 C2C 撤回。
func TestRememberOutboundMsgContextC2C(t *testing.T) {
	const realMsgID = "ROBOT1.0_OUTBOUND_CTX_C2C"
	msg := &callapi.ActionMessage{
		Action: "send_private_msg",
		Params: callapi.ParamsContent{UserID: deleteMsgUserOpenID},
	}
	rememberOutboundMsgContext(realMsgID, msg)

	kind, openID, ok := idmap.GetMsgContext(realMsgID)
	if !ok || kind != "c2c" || openID != deleteMsgUserOpenID {
		t.Fatalf("出站私聊上下文未记录: kind=%q openID=%q ok=%v", kind, openID, ok)
	}

	api := &deleteMsgTestAPI{}
	client := &contractTestClient{}
	raw, err := DeleteMsg(client, api, nil, callapi.ActionMessage{
		Action: "delete_msg",
		Params: callapi.ParamsContent{MessageID: deleteMsgMessageID(t, realMsgID)},
		Echo:   "outbound-ctx-c2c",
	})
	if err != nil {
		t.Fatalf("DeleteMsg: %v", err)
	}
	if api.c2cCalls != 1 || api.groupCalls != 0 {
		t.Fatalf("应推断为 C2C 撤回: group=%d c2c=%d", api.groupCalls, api.c2cCalls)
	}
	if api.userID != deleteMsgUserOpenID || api.messageID != realMsgID {
		t.Errorf("撤回入参错误: user=%q msg=%q", api.userID, api.messageID)
	}
	assertDeleteMsgOK(t, client, raw, "outbound-ctx-c2c")
}

// TestRememberOutboundMsgContextNoTarget 无 group_id/user_id 时不记录（保持 delete_msg 参数校验语义）。
func TestRememberOutboundMsgContextNoTarget(t *testing.T) {
	const realMsgID = "ROBOT1.0_OUTBOUND_CTX_NONE"
	msg := &callapi.ActionMessage{Action: "send_group_msg", Params: callapi.ParamsContent{}}
	rememberOutboundMsgContext(realMsgID, msg)
	if _, _, ok := idmap.GetMsgContext(realMsgID); ok {
		t.Errorf("无会话目标时不应记录上下文: %s", realMsgID)
	}
}
