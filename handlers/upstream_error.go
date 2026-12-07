package handlers

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tencent-connect/botgo/errs"
)

// upstreamErrorHints 把官方业务错误码翻译成可执行的中文提示。
// 官方接口返回的 code 与 HTTP 状态码无关（同一个 400 可能是无权限、超时或内容违规），
// 直接透传 "code: 40064004, message: ..." 会让插件作者去猜，这里补一层语义。
var upstreamErrorHints = []struct {
	code int
	text string
}{
	{40064004, "消息发送已超过 2 分钟，官方不允许撤回"},
	{40062003, "机器人无此操作权限（撤回他人消息、禁言、踢人均需群管理员身份）"},
	{40103011, "机器人已在管理端关闭「移除群成员」权限"},
	{40103012, "群主已关闭机器人「移除群成员」权限"},
	{11253, "该接口仍在官方内邀中，当前应用无访问权限（需向平台申请白名单）"},
}

// withUpstreamHint 在保留原始错误的前提下追加官方错误码释义。
// action 是动作名（如 "撤回"、"移出成员"），用于拼出 "撤回失败(40064004)：..."。
// 未命中错误码表时回退为 "action失败：原始错误"，不吞掉任何上游信息。
func withUpstreamHint(err error, action string) string {
	if err == nil {
		return ""
	}
	body, code, traceID := err.Error(), 0, ""
	var sdkErr *errs.Err
	if errors.As(err, &sdkErr) {
		body = sdkErr.Text()
		code = sdkErr.Code()
		traceID = sdkErr.Trace()
	}
	for _, item := range upstreamErrorHints {
		if item.code == code || strings.Contains(body, fmt.Sprint(item.code)) {
			if traceID != "" {
				return fmt.Sprintf("%s失败(%d)：%s trace_id=%s", action, item.code, item.text, traceID)
			}
			return fmt.Sprintf("%s失败(%d)：%s", action, item.code, item.text)
		}
	}
	return fmt.Sprintf("%s失败：%v", action, err)
}
