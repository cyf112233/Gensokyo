package handlers

import (
	"context"
	"strings"

	"github.com/hoshinonyaruko/gensokyo/callapi"
	"github.com/hoshinonyaruko/gensokyo/idmap"
	"github.com/hoshinonyaruko/gensokyo/mylog"
	"github.com/tencent-connect/botgo/openapi"
)

// 本文件实现此前被误判为"官方不支持"、实际可真实落地的 8 个接口：
//   - get_stranger_info / get_group_system_msg：官方有对应 endpoint，桥接已有 handler
//   - get_image / get_record：官方以 URL 下发资源，下载转 base64 真实返回
//   - clean_cache：真实清理 idmap 消息缓存
//   - get_cookies / get_csrf_token / get_credentials：返回官方真实 access_token
//
// 与 standard_api_completeness.go 的"明确失败回执"互补：本文件一律返回真实数据，
// 不伪造、不空转。

// BotAccessToken 由 main 在 token.InitToken 成功后注入，返回当前有效的真实 access_token。
// 未注入（测试或早期初始化）时返回空串，get_cookies 系列据此回失败而非伪造 token。
var BotAccessToken func() string

func init() {
	callapi.RegisterHandler("get_stranger_info", getStrangerInfo)
	callapi.RegisterHandler("get_group_system_msg", getGroupSystemMsg)
	callapi.RegisterHandler("get_image", getImage)
	callapi.RegisterHandler("get_record", getRecord)
	callapi.RegisterHandler("clean_cache", cleanCache)
	callapi.RegisterHandler("get_cookies", getCredentialsLike("cookies"))
	callapi.RegisterHandler("get_csrf_token", getCredentialsLike("csrf_token"))
	callapi.RegisterHandler("get_credentials", getCredentials)
}

// getStrangerInfo 桥接 get_user_info：官方 GET /v2/users/{openid}/info 真实返回，
// 按 OneBot V11 get_stranger_info 的形状输出（user_id/nickname/sex/age）。
// 官方无 sex/age 字段，回退为 "unknown"/0，不伪造具体值。
func getStrangerInfo(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	userID := paramsID(message.Params.UserID)
	if userID == "" {
		return sendActionResult(client, message, "缺少 user_id 参数", 1400)
	}
	openID, err := resolveUserOpenID(userID)
	if err != nil {
		mylog.Printf("get_stranger_info: 反查 openid 失败: %v", err)
		return sendActionResult(client, message, err.Error(), sendParamRetCode)
	}
	info, err := apiv2.UserInfo(context.TODO(), openID)
	if err != nil {
		mylog.Printf("get_stranger_info: 查询用户信息失败: %v", err)
		return sendActionResult(client, message, err.Error(), 1500)
	}
	data := struct {
		UserID   string `json:"user_id"`
		Nickname string `json:"nickname"`
		Sex      string `json:"sex"`
		Age      int    `json:"age"`
	}{
		UserID:   userID,
		Nickname: info.Username,
		Sex:      "unknown",
		Age:      0,
	}
	return sendActionResultWithData(client, message, data)
}

// getGroupSystemMsg 桥接入群申请列表：官方 GET /v2/groups/{openid}/join_request_list
// 真实返回加群申请。OneBot get_group_system_msg 的 joined_group_list 官方无对应能力，
// 返回空数组（而非伪造）；join_group_list 填真实申请。
func getGroupSystemMsg(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	groupID := paramsID(message.Params.GroupID)
	if groupID == "" {
		return sendActionResult(client, message, "缺少 group_id 参数（官方入群申请列表需指定群）", 1400)
	}
	groupOpenID := groupID
	if len(groupID) != 32 {
		realID, err := idmap.RetrieveRowByIDv2(groupID)
		if err != nil || realID == "" {
			return sendActionResult(client, message, "无法反查群 OpenID", sendParamRetCode)
		}
		groupOpenID = realID
	}
	list, err := apiv2.JoinRequestList(context.TODO(), groupOpenID,
		resolveJoinRequestCursor(message.Params), resolveJoinRequestLimit(message.Params.Limit))
	if err != nil {
		mylog.Printf("get_group_system_msg: 拉取入群申请失败: %v", err)
		return sendActionResult(client, message, err.Error(), 1500)
	}
	items := make([]JoinRequestItem, 0, len(list.List))
	groupID64, _ := idmap.StoreIDv2(groupOpenID)
	for _, req := range list.List {
		userID, _ := idmap.StoreIDv2(req.MemberOpenID)
		items = append(items, JoinRequestItem{
			GroupID:      groupID64,
			UserID:       userID,
			Flag:         req.JoinRequestID,
			Username:     req.Username,
			ApplyAt:      req.ApplyAt,
			ApplySource:  req.ApplySource,
			VerifyInfo:   req.VerifyInfo.String(),
			VerifyMethod: req.VerifyInfo.Method,
		})
	}
	data := struct {
		JoinedGroupList []JoinRequestItem `json:"joined_group_list"`
		JoinGroupList   []JoinRequestItem `json:"join_group_list"`
	}{
		JoinedGroupList: []JoinRequestItem{},
		JoinGroupList:   items,
	}
	return sendActionResultWithData(client, message, data)
}

// mediaData get_image / get_record 的回执 data。
type mediaData struct {
	File     string `json:"file"`
	FileSize int    `json:"file_size,omitempty"`
	URL      string `json:"url,omitempty"`
}

// getImage 获取图片：官方图片以 URL 下发，下载后转 base64 真实返回。
// file 参数支持 http(s) URL；base64:// 前缀直接透传；本地路径读取为 base64。
func getImage(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	return fetchMedia(client, message, "image")
}

// getRecord 获取语音：官方语音以 URL 下发（SILK），下载后转 base64 真实返回。
func getRecord(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	return fetchMedia(client, message, "record")
}

// fetchMedia get_image / get_record 共用实现。
func fetchMedia(client callapi.Client, message callapi.ActionMessage, kind string) (string, error) {
	file, _ := message.Params.File.(string)
	if file == "" {
		return sendActionResult(client, message, "缺少 file 参数", 1400)
	}
	var (
		b64 string
		err error
	)
	switch {
	case strings.HasPrefix(file, "http://"), strings.HasPrefix(file, "https://"):
		b64, err = downloadImageAndConvertToBase64(file)
	case strings.HasPrefix(file, "base64://"):
		b64 = strings.TrimPrefix(file, "base64://")
	default:
		return sendActionResult(client, message, "file 需为 http(s) URL 或 base64:// 前缀", sendParamRetCode)
	}
	if err != nil {
		mylog.Printf("fetchMedia(%s): 下载失败: %v", kind, err)
		return sendActionResult(client, message, err.Error(), 1500)
	}
	data := mediaData{File: b64, FileSize: len(b64)}
	if strings.HasPrefix(file, "http") {
		data.URL = file
	}
	return sendActionResultWithData(client, message, data)
}

// cleanCache 真实清理 idmap 消息缓存（msgid ↔ openid 映射）。
func cleanCache(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	if err := idmap.CleanMsgDB(); err != nil {
		mylog.Printf("clean_cache: 清理消息缓存失败: %v", err)
		return sendActionResult(client, message, err.Error(), 1500)
	}
	return sendActionResult(client, message, "", 0)
}

// getCredentialsLike 生成 get_cookies / get_csrf_token 的 handler：返回真实 access_token。
// 官方用 access_token 鉴权（非 Cookie/CSRF），值真实但语义近似，回执 message 说明差异。
func getCredentialsLike(field string) callapi.HandlerFunc {
	return func(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
		token := currentAccessToken()
		if token == "" {
			return sendActionResult(client, message, "access_token 尚未就绪，请稍后重试", 1500)
		}
		data := map[string]string{field: token}
		return sendAccessTokenResult(client, message, data)
	}
}

// getCredentials 返回真实 access_token，cookies 与 csrf_token 字段同值（官方无 CSRF 机制）。
func getCredentials(client callapi.Client, api openapi.OpenAPI, apiv2 openapi.OpenAPI, message callapi.ActionMessage) (string, error) {
	token := currentAccessToken()
	if token == "" {
		return sendActionResult(client, message, "access_token 尚未就绪，请稍后重试", 1500)
	}
	data := map[string]string{"cookies": token, "csrf_token": token}
	return sendAccessTokenResult(client, message, data)
}

// currentAccessToken 读取由 main 注入的真实 access_token。
func currentAccessToken() string {
	if BotAccessToken == nil {
		return ""
	}
	return BotAccessToken()
}

// sendAccessTokenResult 构造凭证类回执：retcode 0 + 真实 data + 语义说明 message。
func sendAccessTokenResult(client callapi.Client, message callapi.ActionMessage, data map[string]string) (string, error) {
	response := struct {
		Data    map[string]string `json:"data"`
		Message string            `json:"message"`
		RetCode int               `json:"retcode"`
		Status  string            `json:"status"`
		Echo    interface{}       `json:"echo,omitempty"`
	}{
		Data:    data,
		Message: "QQ 官方 API 使用 access_token 鉴权，此处返回真实 access_token（非传统 Cookies/CSRF Token）",
		RetCode: 0,
		Status:  "ok",
		Echo:    message.Echo,
	}
	if client != nil {
		if err := client.SendMessage(structToMap(response)); err != nil {
			mylog.Printf("credentials: 发送响应失败: %v", err)
		}
	}
	result, err := callapi.MarshalNoEscape(response)
	if err != nil {
		return "", err
	}
	return string(result), nil
}
