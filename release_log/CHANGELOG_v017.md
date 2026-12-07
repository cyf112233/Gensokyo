# Changelog — Release017

> 自 Release016 以来的所有变更。

---

## ✨ 新功能 / 变更

### 文件消息收敛为腾讯上传链路：不再向外提供文件链接

- **修改**：`handlers/file_upload_remote.go`（新增）把 `url_file` / `url_files` / `unknown_file` 三个分支从「构造 `RichMediaMessage.URL` 交给腾讯拉取」改为「自取字节 → 走官方上传链路」：`>5MB` 分片上传（`upload_prepare` → 预签名 PUT → `upload_part_finish` → `merge`），`≤5MB` 走官方 `file_data` 直传。两条子路径的地址均由腾讯下发，程序不再提供任何文件外链。
- **修改**：`handlers/send_group_msg.go` 群聊与私聊共 6 处文件分支统一收口到 `fileMessageFromURLBranch`；失败返回 `错误: 上传文件失败`，不再降级为外链直传。
- **修改**：`imagehosting/selffetch.go` 新增 `FetchBytesWithLimit(raw, maxBytes, timeout, reject)`，供文件自取放宽到 200MB / 5 分钟；`FetchBytes` 委托实现，行为不变。
- **修改**：`handlers/shortlived_image.go` 新增注入缝 `fetchFileBytes`（复用 `isPrivateOrLoopback` 逐跳 SSRF 防护）。
- **影响**：文件发送不再受「外链必须公网 https」约束，200MB 大文件获得真实分块上传能力；cloudflared / 反代场景无需再为文件单独暴露公网地址。
- **测试**：新增 `handlers/file_upload_remote_test.go`（小文件直传、大文件分片、SSRF 拒绝、失败不降级、file_name 优先）；`go build ./...` / `go vet ./...` / `go test ./...`（27 包）全通过。

### 图床对外地址解耦：新增 public_url（cloudflared / 反代场景）

- **修改**：`structs/structs.go` / `config/config.go` / `template/config_template.go` 新增配置 `public_url`（含协议的基础地址，如 `https://xxx.trycloudflare.com`），并新增 `config.GetPublicURL()`。
- **修改**：`server/uploadpic.go` 图片、语音两个 handler 在 `public_url` 非空时，用 `publicChannelTempURL` 返回 `public_url + /channel_temp/<file>`，与本地监听端口解耦；留空完全回退旧逻辑。
- **修改**：`images/upload_api.go` 的 `originalUploadBehavior` / `originalUploadBehaviorRecord` 在 `public_url` 非空时不再要求 `server_dir` 为公网地址（回环 `127.0.0.1:port` 照常）。
- **影响**：解决 cloudflared / 反向代理下「`force_ssl` 一开本地 TLS 挂、不开 URL 是 http」的死结——本地仅按 `port` 明文监听，对外由隧道提供 https 地址，官方可正常拉取媒体。
- **配置**：老 `config.yml` 经 `ensureConfigComplete` 自动补 `public_url: ""`，不配置则行为不变。
- **测试**：新增 `server/uploadpic_public_url_test.go`（拼装配置/尾斜杠/留空 + 图片/语音 handler 不再输出本地端口或 http 明文）；`go build ./...` / `go vet ./...` / `go test ./server/ ./images/ ./config/` 全通过。

### 接口补齐升级：8 个接口由「明确失败」改为真实实现

在上一批补齐基础上，重新核对官方 API 全集（`bot.qq.com/wiki/develop/api-v2/autogen/`）与项目已有能力，发现 8 个接口此前被误判为「官方不支持」。现改为真实落地：

- **修改**：`handlers/standard_api_realtime.go` 新增 8 个真实 handler：
  - `get_stranger_info` 桥接官方 `GET /v2/users/{openid}/info`（真实昵称）
  - `get_group_system_msg` 桥接官方入群申请列表（真实申请）
  - `get_image` / `get_record` 下载官方 URL 转 base64（支持 `base64://`）
  - `clean_cache` 真实清理 idmap 消息缓存
  - `get_cookies` / `get_csrf_token` / `get_credentials` 返回 main 注入的官方真实 `access_token`
- **修改**：`callapi/callapi.go` 的 `ParamsContent` 增加 `File` 字段（get_image/get_record 入参）。
- **修改**：`main.go` 在 `token.InitToken` 后注入 `handlers.BotAccessToken = token.GetAccessToken`。
- **修改**：`handlers/standard_api_completeness.go` 失败表由 27 缩减为 19，移除上述 8 个。
- **影响**：这 8 个接口从 `retcode:100` 升级为 `retcode:0` + 真实数据；凭证类回执 `message` 说明与 Cookie/CSRF 的语义差异，不伪造。
- **测试**：新增 `handlers/standard_api_realtime_test.go` 覆盖注册/真实数据/token 注入；updated `TestUnsupportedActionsCount` 为 19；`go build ./...` / `go vet ./...` / `go test ./handlers/` / `go test ./httpapi/` 全通过。

### OneBot 标准与扩展接口补齐：27 个「未知 action」变明确失败回执

补齐 OneBot V11 公开 API 与 README 声明的扩展 API 中、官方 QQ 机器人不提供对应能力的一批 action。它们此前未注册 handler，调用一律落到分发层的 `1404 未知 action`；现统一注册并回明确失败回执。

- **修改**：`handlers/standard_api_completeness.go` 新增 27 个 action 注册（`get_msg` / `get_forward_msg` / `send_like` / `set_group_anonymous_ban` / `set_group_admin` / `set_group_anonymous` / `set_group_name` / `set_group_leave` / `set_group_special_title` / `set_friend_add_request` / `get_stranger_info` / `get_group_honor_info` / `get_cookies` / `get_csrf_token` / `get_credentials` / `get_record` / `get_image` / `set_restart` / `clean_cache` / `set_group_portrait` / `.get_word_slices` / `.ocr_image` / `get_group_system_msg` / `get_group_file_system_info` / `get_group_root_files` / `get_group_files_by_folder` / `get_group_file_url`），统一回执 `retcode:100` / `status:"failed"` / `data:null` / `message` 为官方能力缺失说明，与 `set_group_card` 同口径。
- **修改**：`can_send_image` / `can_send_record` 官方确实支持，如实回 `data:{"yes":true}`。
- **影响**：这批 action 从 `1404` 变为 `100` + 可读原因；不伪造成功、不让客户端空等超时。遵循项目「假数据诚实化」原则。
- **测试**：`handlers/standard_api_completeness_test.go` 覆盖全部 27 个回执的形状（retcode/status/data/echo/message）与 2 个检查接口；`go test ./handlers/` 通过。

### 正向 HTTP API 新增通用 action 分发

- **修改**：`httpapi/httpapi.go` 的 `CombinedMiddleware` 将未硬编码的 `/<action>` 路径按 action 名分发到统一 handler 链（GET 取 query、POST 取 JSON/表单、echo 顶层字段剥离后透传）；此前走 `c.Next()` 落到 404 的问题消除。
- **影响**：所有已注册 action（含本次补齐的 27 个）均可经正向 HTTP API 调用，WS 与 HTTP 覆盖面一致。
- **测试**：`httpapi/httpapi_test.go` 覆盖 GET/POST 两种调用与回执形状；`go test ./httpapi/` 通过。

---

## 🐛 修复

---

## 📝 工程与文档变更

- `docs/api/api介绍.md`：新增「官方不支持能力的明确失败回执」小节与 HTTP 通用分发说明。
- `docs/本版新增功能.md`：新增「OneBot 标准接口补齐（2026-12）」。
- `readme.md`：标准 API 表下补充接口完整性与失败回执口径说明。
- 遵守仓库规范：大更改走 `Pr-Edit` 分支；编译检查 `go build ./...`、`go vet ./...` 全通过。

---

## ✅ 提交记录

```
```
