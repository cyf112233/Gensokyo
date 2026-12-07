package handlers

import (
	"context"
	"fmt"

	"github.com/hoshinonyaruko/gensokyo/callapi"
	"github.com/hoshinonyaruko/gensokyo/config"
	"github.com/hoshinonyaruko/gensokyo/echo"
	"github.com/hoshinonyaruko/gensokyo/idmap"
	"github.com/hoshinonyaruko/gensokyo/internal/domain/identity"
	"github.com/hoshinonyaruko/gensokyo/mylog"
	"github.com/tencent-connect/botgo/openapi"
)

func init() {
	callapi.RegisterHandler("delete_msg", DeleteMsg)
}

// 配置读取的注入缝：与 delete_group_msg.go 的做法一致，
// 让单测能覆盖 string_ob11 / memory_msgid 的不同组合而不改全局配置单例。
var (
	deleteMsgGetStringOb11  = config.GetStringOb11
	deleteMsgGetMemoryMsgid = config.GetMemoryMsgid
)

// DeleteMsg 撤回群消息或 C2C 消息。
//
// 与 OneBot V11 一致，message_id 是唯一必填参数：group_id / user_id 缺省时，
// 按入站时记录的 message_id → 会话上下文自动推断（见 idmap.StoreMsgContext）。
// 显式提供 group_id 走群撤回，只提供 user_id 走 C2C 撤回；两者都给时以群为准。
// message_id 无法反查且不在会话缓存内属参数错误（1400）；上游撤回失败回 1500
// 并带官方错误码释义——撤回失败不再回 retcode:0。
func DeleteMsg(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	// message_id 为外部输入，缺失或类型不符时无法定位消息，直接返回错误
	msgID, ok := message.Params.MessageID.(string)
	if !ok || msgID == "" {
		mylog.Printf("delete_msg: message_id 缺失或类型错误，跳过撤回: %#v", message.Params.MessageID)
		return sendActionResult(client, message, "message_id 缺失或类型错误", sendParamRetCode)
	}

	groupID := actionIDString(message.Params.GroupID)
	userID := actionIDString(message.Params.UserID)
	// OneBot 客户端常用 0 表示「无」；callapi 会把数字 0 归一成字符串 "0"，
	// 若不按缺失处理就会拿 "0" 去反查群，导致标准单聊撤回失败。
	if groupID == "0" {
		groupID = ""
	}
	if userID == "0" {
		userID = ""
	}

	// 虚拟 message_id → 真实 ID（string_ob11 模式下原样使用）
	realMsgID := msgID
	if !deleteMsgGetStringOb11() {
		if deleteMsgGetMemoryMsgid() {
			realMsgID, _ = echo.GetCacheIDFromMemoryByRowID(msgID)
		} else {
			var err error
			realMsgID, err = idmap.RetrieveRowByCachev2(msgID)
			if err != nil {
				mylog.Printf("delete_msg: message_id 反查真实 ID 失败: %v", err)
			}
		}
		// 纯数字必为虚拟号，反查失败就无法定位消息；非数字视为上游原始 ID，原样使用
		if realMsgID == "" {
			if isNumericID(msgID) {
				mylog.Printf("delete_msg: 虚拟 message_id=%s 无法反查真实 ID", msgID)
				return sendActionResult(client, message, "message_id 无法反查，可能已过期（官方仅允许 2 分钟内撤回）", sendParamRetCode)
			}
			realMsgID = msgID
		}
	}

	// 入站时记录的会话上下文优先：显式参数与上下文冲突时以上下文为准，
	// 避免拿群号去撤单聊消息（误撤他人消息）。
	if kind, openID, found := idmap.GetMsgContext(realMsgID); found {
		switch kind {
		case "group":
			if userID != "" {
				mylog.Printf("delete_msg: message_id=%s 属于群聊，忽略显式 user_id=%s", realMsgID, userID)
			}
			groupID, userID = openID, ""
		case "c2c":
			if groupID != "" {
				mylog.Printf("delete_msg: message_id=%s 属于单聊，忽略显式 group_id=%s", realMsgID, groupID)
			}
			userID, groupID = openID, ""
		default:
			mylog.Printf("delete_msg: message_id=%s 的会话类型无法识别: %s", realMsgID, kind)
			return sendActionResult(client, message, "message_id 对应的会话类型无法识别", sendParamRetCode)
		}
		mylog.Printf("delete_msg: 由 message_id 确定会话 kind=%s openid=%s", kind, openID)
	}

	if groupID == "" && userID == "" {
		mylog.Printf("delete_msg: group_id/user_id 均缺失且无法由 message_id=%s 推断会话", realMsgID)
		hint := "delete_msg 需要 group_id 或 user_id（该 message_id 不在可撤回缓存内，无法推断会话）"
		if config.GetLotusValue() {
			// 会话上下文目前只写本地 idmap；Lotus 多实例下请求可能落到非入站实例
			hint += "；Lotus 多实例请显式传 group_id/user_id"
		}
		return sendActionResult(client, message, hint, sendParamRetCode)
	}

	var retractErr error
	if groupID != "" {
		groupOpenID, err := resolveRetractOpenID(groupID, "group_id")
		if err != nil {
			mylog.Printf("delete_msg: %v", err)
			return sendActionResult(client, message, err.Error(), sendParamRetCode)
		}
		// 必须以反查后的 group_openid 调上游：虚拟号不是合法的 group_openid（上游回 404 11001 不支持的调用）
		retractErr = api.RetractGroupMessage(context.TODO(), groupOpenID, realMsgID, openapi.RetractMessageOptionHidetip)
		if retractErr != nil {
			mylog.Printf("delete_msg 群消息撤回失败: group_id=%s group_openid=%s message_id=%s err=%v", groupID, groupOpenID, realMsgID, retractErr)
		}
	} else {
		userOpenID, err := resolveRetractOpenID(userID, "user_id")
		if err != nil {
			mylog.Printf("delete_msg: %v", err)
			return sendActionResult(client, message, err.Error(), sendParamRetCode)
		}
		retractErr = api.RetractC2CMessage(context.TODO(), userOpenID, realMsgID, openapi.RetractMessageOptionHidetip)
		if retractErr != nil {
			mylog.Printf("delete_msg C2C 消息撤回失败: user_id=%s user_openid=%s message_id=%s err=%v", userID, userOpenID, realMsgID, retractErr)
		}
	}

	if retractErr != nil {
		// 撤回失败带官方错误码释义；sendFailureMessage 的「审核中可能已发出」提示只适用于发送，不追加
		return sendActionResult(client, message, withUpstreamHint(retractErr, "撤回"), sendFailRetCode)
	}

	mylog.Printf("delete_msg 撤回成功: group_id=%s user_id=%s message_id=%s", groupID, userID, realMsgID)
	return sendActionResult(client, message, "", 0)
}

// resolveRetractOpenID 把撤回接口的入参还原为 QQ 官方 OpenID：
// 已是 OpenID 则原样返回，虚拟号按 idmap 反查；反查失败属参数/映射问题（1400）。
func resolveRetractOpenID(value, field string) (string, error) {
	if identity.IsOpenID(value) {
		return value, nil
	}
	openID, err := idmap.RetrieveRowByIDv2(value)
	if err != nil {
		return "", fmt.Errorf("无法反查 %s 的 OpenID: %w", field, err)
	}
	if openID == "" {
		return "", fmt.Errorf("无法反查 %s 的 OpenID: %s 无映射", field, value)
	}
	return openID, nil
}
