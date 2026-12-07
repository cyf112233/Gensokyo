package handlers

import (
	"github.com/hoshinonyaruko/gensokyo/callapi"
	"github.com/tencent-connect/botgo/openapi"
)

// 本文件收口 OneBot V11 标准 API 与 README 声明的扩展 API 中、官方 QQ 机器人
// 根本不提供对应能力的一批 action。它们此前未注册 handler，调用会落到分发层的
// 1404「未知 action」；现统一注册并给出明确失败回执（retcode 100），遵循项目的
// 「假数据诚实化」原则：不伪造成功、不让客户端空等超时。
//
// 与 set_group_card / set_group_whole_ban 的既有口径一致：retcode 100 + status failed
// + data:null + message 说明官方为何无法实现。

// unsupportedActions 记录 action → 官方能力缺失说明。
// 新增一条即完成一个接口的「实现」（有明确回执，而非 1404 未知 action）。
var unsupportedActions = map[string]string{
	// ---- OneBot V11 公开 API：官方无对应能力 ----
	"get_msg":                 "QQ 官方 API 不提供按 message_id 拉取历史消息内容的接口，get_msg 无法实现",
	"get_forward_msg":         "QQ 官方 API 不提供合并转发消息内容拉取接口，get_forward_msg 无法实现",
	"send_like":               "QQ 官方 API 不提供好友点赞接口，send_like 无法实现",
	"set_group_anonymous_ban": "QQ 官方 API 不支持群匿名，也没有匿名用户禁言接口，set_group_anonymous_ban 无法实现",
	"set_group_admin":         "QQ 官方 API 不提供设置/取消群管理员接口，set_group_admin 无法实现",
	"set_group_anonymous":     "QQ 官方 API 不支持群匿名聊天开关，set_group_anonymous 无法实现",
	"set_group_name":          "QQ 官方 API 不提供修改群名称接口，set_group_name 无法实现",
	"set_group_leave":         "QQ 官方 API 不提供机器人主动退群/解散群接口，set_group_leave 无法实现",
	"set_group_special_title": "QQ 官方 API 不提供设置群专属头衔接口，set_group_special_title 无法实现",
	"set_friend_add_request":  "QQ 官方 API 不提供处理好友申请接口，set_friend_add_request 无法实现",
	"get_stranger_info":       "QQ 官方 API 不提供陌生人信息查询接口，get_stranger_info 无法实现；可用 get_user_info 查询已知 openid 的用户",
	"get_group_honor_info":    "QQ 官方 API 不提供群荣誉（龙王/群聊之火等）查询接口，get_group_honor_info 无法实现",
	"get_cookies":             "QQ 官方 API 使用 access_token 鉴权，不提供 Cookies，get_cookies 无法实现",
	"get_csrf_token":          "QQ 官方 API 使用 access_token 鉴权，不提供 CSRF Token，get_csrf_token 无法实现",
	"get_credentials":         "QQ 官方 API 使用 access_token 鉴权，不提供 Cookies/CSRF 凭证，get_credentials 无法实现",
	"get_record":              "QQ 官方 API 语音以 URL 形式下发，不提供本地语音文件，get_record 无法实现",
	"get_image":               "QQ 官方 API 图片以 URL 形式下发，不提供本地图片文件，get_image 无法实现",
	"set_restart":             "Gensokyo 不自行退出进程，重启交由外部进程管理器（systemd/Docker 等）负责，set_restart 不执行",
	"clean_cache":             "缓存由 Gensokyo 按 msgid_ttl_seconds 等配置自动管理，不提供手动清理，clean_cache 无需执行",
	"set_group_portrait":      "QQ 官方 API 不提供设置群头像接口，set_group_portrait 无法实现",
	// ---- README 声明的扩展 API：官方无对应能力 ----
	".get_word_slices":           "QQ 官方 API 不提供中文分词接口，.get_word_slices 无法实现",
	".ocr_image":                 "QQ 官方 API 不提供图片 OCR 接口，.ocr_image 无法实现",
	"get_group_system_msg":       "QQ 官方 API 不提供群系统消息接口，get_group_system_msg 无法实现；入群申请请用 get_group_join_request_list",
	"get_group_file_system_info": "QQ 官方 API 不提供群文件系统信息接口，get_group_file_system_info 无法实现",
	"get_group_root_files":       "QQ 官方 API 不提供群文件列表接口，get_group_root_files 无法实现",
	"get_group_files_by_folder":  "QQ 官方 API 不提供群子目录文件列表接口，get_group_files_by_folder 无法实现",
	"get_group_file_url":         "QQ 官方 API 不提供群文件下载链接接口，get_group_file_url 无法实现",
}

func init() {
	for action, reason := range unsupportedActions {
		callapi.RegisterHandler(action, unsupportedHandler(reason))
	}

	// 官方支持的能力：图片/语音收发本 Fork 已实现，检查接口如实回 yes。
	callapi.RegisterHandler("can_send_image", canSendImage)
	callapi.RegisterHandler("can_send_record", canSendRecord)
}

// unsupportedHandler 生成一个只返回明确失败回执的 handler。
func unsupportedHandler(reason string) callapi.HandlerFunc {
	return func(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
		return sendActionResult(client, message, reason, 100)
	}
}

// canSendImage 检查是否可以发送图片：Gensokyo 支持 CQ:image、Markdown 图片与富媒体图片。
func canSendImage(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	return sendActionResultWithData(client, message, map[string]bool{"yes": true})
}

// canSendRecord 检查是否可以发送语音：Gensokyo 支持 CQ:record（SILK v3）。
func canSendRecord(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	return sendActionResultWithData(client, message, map[string]bool{"yes": true})
}
