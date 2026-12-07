package handlers

// 文件类媒体统一收敛到腾讯上传链路（2026-12）。
//
// 背景：文件消息原先走 RichMediaMessage.URL，把外链交给腾讯侧去拉取。这条路径要求
// 外链公网可达且带 SSL，在 cloudflared/反向代理回源架构下不可控（回源是明文 http、
// 本地端口公网不通），而且 200MB 大文件没有任何分块能力。
//
// 收敛后：先自取字节 → 走 createAndUploadMediaMessage(fileType=4)，
//   - ≤5MB：官方 file_data 直传（官方唯一支持的小文件通道）；
//   - >5MB：分片上传（upload_prepare → 预签名 PUT → upload_part_finish → merge）。
//
// 两条子路径的地址都由腾讯下发，不再向腾讯提供任何外链 URL，因此也就不再受
// "外链必须公网 https" 的约束。

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/hoshinonyaruko/gensokyo/images"
	"github.com/hoshinonyaruko/gensokyo/mylog"
	"github.com/tencent-connect/botgo/dto"
	"github.com/tencent-connect/botgo/openapi"
)

// remoteFileURL 还原 legacy foundItems 剥离 scheme 后的文件 URL：
// url_file 消费点补 http、url_files 消费点补 https（与原直传分支口径一致）；
// 已带 scheme 的值（unknown_file 的完整 URL 形态）原样返回。
func remoteFileURL(value, defaultScheme string) string {
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	if defaultScheme == "" {
		defaultScheme = "http"
	}
	return defaultScheme + "://" + value
}

// fileNameFromURL 从 URL 路径提取文件名（忽略 query/fragment），取不到时用占位名。
func fileNameFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "file"
	}
	name := path.Base(u.Path)
	if name == "." || name == "/" || name == "" {
		return "file"
	}
	return name
}

// uploadMediaBytes 把已取到的字节交给官方上传链路，返回 msg_type=7 富媒体消息。
// 与 createAndUploadMediaMessage 的区别是入参已是 []byte，省掉一次 base64 往返
// （200MB 文件下这一往返就是数百 MB 的额外内存）。
func uploadMediaBytes(ctx context.Context, data []byte, eventid string, fileType uint64, content, targetID, messageID string, msgseq int, isGroup bool, apiv2 openapi.OpenAPI) (*dto.MessageToCreate, error) {
	if needsChunkedUpload(int64(len(data)), int(fileType)) {
		fileInfo, err := chunkedUpload(ctx, apiv2, targetID, isGroup, data, int(fileType), content)
		if err != nil {
			return nil, err
		}
		return mediaMessageToCreate(fileInfo, content, eventid, messageID, msgseq), nil
	}
	b64 := base64.StdEncoding.EncodeToString(data)
	if isGroup {
		return images.CreateAndUploadMediaMessage(ctx, b64, eventid, fileType, false, content, targetID, messageID, msgseq, apiv2)
	}
	return images.CreateAndUploadMediaMessagePrivate(ctx, b64, eventid, fileType, false, content, targetID, messageID, msgseq, apiv2)
}

// fileMessageFromURL 下载远程文件并走腾讯上传链路。
// 入口先过 SSRF 判定（私有/回环即拒），下载复用 imagehosting 的逐跳复检。
// 任一步失败返回错误，由调用方回明确错误回执——不再降级为外链直传，
// 否则就等于把问题原样退回给腾讯侧。
func fileMessageFromURL(ctx context.Context, rawURL, fileName, eventid, id string, msgseq int, isGroup bool, targetID string, apiv2 openapi.OpenAPI) (*dto.MessageToCreate, error) {
	if rawURL == "" {
		return nil, fmt.Errorf("文件外链为空")
	}
	if selfFetchSSRFBlocked(rawURL) {
		return nil, fmt.Errorf("目标地址为私有/回环地址，拒绝下载: %s", rawURL)
	}
	data, err := fetchFileBytes(rawURL)
	if err != nil {
		return nil, fmt.Errorf("下载远程文件失败: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("远程文件内容为空: %s", rawURL)
	}
	if limit := getHardLimit(); int64(len(data)) > limit {
		return nil, fmt.Errorf("远程文件 %d 字节超过硬限制 %d: %s", len(data), limit, rawURL)
	}
	if fileName == "" {
		fileName = fileNameFromURL(rawURL)
	}
	return uploadMediaBytes(ctx, data, eventid, 4, fileName, targetID, id, msgseq, isGroup, apiv2)
}

// fileMessageFromURLBranch 是 url_file / url_files / unknown_file 三个 legacy 分支的统一收口。
// 返回值与 generateGroupMessage/generatePrivateMessage 的返回类型对齐（interface{}）：
// 成功返回 *dto.MessageToCreate，失败返回明确的错误文本消息，绝不返回外链富媒体消息。
func fileMessageFromURLBranch(foundItems map[string][]string, rawValue, defaultScheme, eventid, id string, msgseq int, isGroup bool, targetID string, apiv2 openapi.OpenAPI) interface{} {
	rawURL := remoteFileURL(rawValue, defaultScheme)
	fileName := ""
	if fns := foundItems["file_name"]; len(fns) > 0 && fns[0] != "" {
		fileName = fns[0]
	} else {
		fileName = fileNameFromURL(rawURL)
	}
	mtc, err := fileMessageFromURL(context.TODO(), rawURL, fileName, eventid, id, msgseq, isGroup, targetID, apiv2)
	if err != nil {
		mylog.Printf("[file] 文件外链已收敛为上传链路，上传失败: url=%s err=%v", rawURL, err)
		return &dto.MessageToCreate{
			Content: "错误: 上传文件失败",
			MsgID:   id,
			EventID: eventid,
			MsgSeq:  msgseq,
			MsgType: 0,
		}
	}
	return mtc
}
