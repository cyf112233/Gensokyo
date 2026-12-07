package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tencent-connect/botgo/dto"
	"github.com/tencent-connect/botgo/openapi"
)

// fileUploadAPIV2 只覆写文件发送链路用到的方法；其余方法继承 nil 接口，
// 一旦被意外调用会 panic，从而暴露测试覆盖外的路径。
type fileUploadAPIV2 struct {
	openapi.OpenAPI

	prepared    *dto.UploadPrepareResponse
	merged      string
	preparedReq *dto.UploadPrepareRequest
	sentMedia   dto.APIMessage
	partFinish  int
}

func (c *fileUploadAPIV2) PostGroupMessage(ctx context.Context, groupID string, msg dto.APIMessage) (*dto.GroupMessageResponse, error) {
	c.sentMedia = msg
	return &dto.GroupMessageResponse{MediaResponse: &dto.MediaResponse{FileInfo: "direct-file-info"}}, nil
}

func (c *fileUploadAPIV2) PostC2CMessage(ctx context.Context, userID string, msg dto.APIMessage) (*dto.C2CMessageResponse, error) {
	c.sentMedia = msg
	return &dto.C2CMessageResponse{MediaResponse: &dto.MediaResponse{FileInfo: "direct-file-info"}}, nil
}

func (c *fileUploadAPIV2) FileUploadPrepare(ctx context.Context, id string, isGroup bool, req *dto.UploadPrepareRequest) (*dto.UploadPrepareResponse, error) {
	c.preparedReq = req
	return c.prepared, nil
}

func (c *fileUploadAPIV2) FileUploadPartFinish(ctx context.Context, id string, isGroup bool, req *dto.UploadPartFinishRequest) error {
	c.partFinish++
	return nil
}

func (c *fileUploadAPIV2) FileUploadMerge(ctx context.Context, id string, isGroup bool, req *dto.FileUploadRequest) (*dto.MediaResponse, error) {
	return &dto.MediaResponse{FileInfo: c.merged}, nil
}

// swapFileSeams 替换自取相关注入缝，返回恢复函数。
func swapFileSeams(t *testing.T, fetch func(string) ([]byte, error), blocked func(string) bool) {
	t.Helper()
	oldFetch, oldBlocked := fetchFileBytes, selfFetchSSRFBlocked
	fetchFileBytes = fetch
	selfFetchSSRFBlocked = blocked
	t.Cleanup(func() {
		fetchFileBytes = oldFetch
		selfFetchSSRFBlocked = oldBlocked
	})
}

func TestRemoteFileURL(t *testing.T) {
	cases := []struct {
		value, scheme, want string
	}{
		{"example.com/a.bin", "http", "http://example.com/a.bin"},
		{"example.com/a.bin", "https", "https://example.com/a.bin"},
		{"https://cdn.example.com/a.bin", "http", "https://cdn.example.com/a.bin"},
		{"http://cdn.example.com/a.bin", "https", "http://cdn.example.com/a.bin"},
		{"example.com/a.bin", "", "http://example.com/a.bin"},
	}
	for _, c := range cases {
		if got := remoteFileURL(c.value, c.scheme); got != c.want {
			t.Errorf("remoteFileURL(%q,%q): got %q, want %q", c.value, c.scheme, got, c.want)
		}
	}
}

func TestFileNameFromURL(t *testing.T) {
	cases := map[string]string{
		"https://example.com/dir/report.pdf?sign=1": "report.pdf",
		"https://example.com/dir/":                  "dir",
		"https://example.com":                       "file",
		"::bad-url::":                               "file",
	}
	for in, want := range cases {
		if got := fileNameFromURL(in); got != want {
			t.Errorf("fileNameFromURL(%q): got %q, want %q", in, got, want)
		}
	}
}

// 小文件：≤5MB 走官方 file_data 直传，最终消息只带 file_info，不带外链 URL。
func TestFileMessageFromURLSmallUsesFileData(t *testing.T) {
	swapFileSeams(t,
		func(string) ([]byte, error) { return []byte("hello-file-content"), nil },
		func(string) bool { return false },
	)

	api := &fileUploadAPIV2{}
	mtc, err := fileMessageFromURL(context.Background(), "https://example.com/a.txt", "a.txt", "eid", "mid", 3, true, "group-openid", api)
	if err != nil {
		t.Fatalf("小文件上传失败: %v", err)
	}
	if mtc.Media == nil || mtc.Media.FileInfo != "direct-file-info" {
		t.Fatalf("应返回 file_data 直传的 file_info: %+v", mtc.Media)
	}
	if mtc.MsgType != 7 {
		t.Errorf("msg_type 应为 7: got %d", mtc.MsgType)
	}
	rm, ok := api.sentMedia.(*dto.RichMediaMessage)
	if !ok {
		t.Fatalf("直传应投递 RichMediaMessage: %T", api.sentMedia)
	}
	if rm.URL != "" {
		t.Errorf("不得向腾讯提供外链 URL: got %q", rm.URL)
	}
	if rm.FileData == "" {
		t.Error("file_data 直传应携带 base64 数据")
	}
	if rm.FileType != 4 {
		t.Errorf("FileType 应为 4: got %d", rm.FileType)
	}
}

// 大文件：>5MB 走分片上传（prepare → PUT → part_finish → merge），只用腾讯分配的 presigned URL。
func TestFileMessageFromURLLargeChunked(t *testing.T) {
	partServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("分片应以 PUT 上传: got %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer partServer.Close()

	swapFileSeams(t,
		func(string) ([]byte, error) { return make([]byte, 6*1000*1000), nil },
		func(string) bool { return false },
	)

	api := &fileUploadAPIV2{
		prepared: &dto.UploadPrepareResponse{
			UploadID:  "upload-1",
			BlockSize: "6000000",
			Parts:     []dto.UploadPart{{Index: 1, PresignedURL: partServer.URL + "/part-1"}},
		},
		merged: "chunked-file-info",
	}

	mtc, err := fileMessageFromURL(context.Background(), "https://example.com/big.bin", "big.bin", "eid", "mid", 1, true, "group-openid", api)
	if err != nil {
		t.Fatalf("分片上传失败: %v", err)
	}
	if mtc.Media == nil || mtc.Media.FileInfo != "chunked-file-info" {
		t.Fatalf("应返回合并后的 file_info: %+v", mtc.Media)
	}
	if api.preparedReq == nil {
		t.Fatal("应调用 FileUploadPrepare")
	}
	if api.preparedReq.FileType != 4 {
		t.Errorf("prepare FileType 应为 4: got %d", api.preparedReq.FileType)
	}
	if api.preparedReq.SHA1 == "" {
		t.Error("官方 upload_prepare 必填 sha1，不能为空")
	}
	if api.partFinish != 1 {
		t.Errorf("应通知 1 个分片完成: got %d", api.partFinish)
	}
	if api.sentMedia != nil {
		t.Error("分片上传不应走 file_data 直传")
	}
}

// 私有/回环目标直接拒绝，不发起下载。
func TestFileMessageFromURLRejectsPrivateTarget(t *testing.T) {
	called := false
	swapFileSeams(t,
		func(string) ([]byte, error) { called = true; return nil, nil },
		func(string) bool { return true },
	)

	api := &fileUploadAPIV2{}
	if _, err := fileMessageFromURL(context.Background(), "http://127.0.0.1/secret", "s", "eid", "mid", 1, true, "g", api); err == nil {
		t.Fatal("私有地址应被拒绝")
	}
	if called {
		t.Error("SSRF 拒绝时不应发起下载")
	}
}

// legacy 分支失败时返回明确错误回执，绝不回退成外链消息。
func TestFileMessageFromURLBranchFailsClosed(t *testing.T) {
	swapFileSeams(t,
		func(string) ([]byte, error) { return nil, errors.New("network down") },
		func(string) bool { return false },
	)

	got := fileMessageFromURLBranch(map[string][]string{}, "example.com/f.bin", "http", "eid", "mid", 1, true, "g", &fileUploadAPIV2{})
	mtc, ok := got.(*dto.MessageToCreate)
	if !ok {
		t.Fatalf("失败应返回 MessageToCreate 错误回执: %T", got)
	}
	if !strings.Contains(mtc.Content, "上传文件失败") {
		t.Errorf("错误回执应说明上传失败: %q", mtc.Content)
	}
	if mtc.Media != nil {
		t.Error("失败回执不应携带媒体")
	}
}

// file_name 参数优先于 URL 路径中的文件名。
func TestFileMessageFromURLBranchPrefersFileName(t *testing.T) {
	swapFileSeams(t,
		func(string) ([]byte, error) { return []byte("x"), nil },
		func(string) bool { return false },
	)

	api := &fileUploadAPIV2{}
	got := fileMessageFromURLBranch(
		map[string][]string{"file_name": {"自定义名称.zip"}},
		"example.com/raw.bin", "http", "eid", "mid", 1, true, "g", api,
	)
	mtc, ok := got.(*dto.MessageToCreate)
	if !ok || mtc.Media == nil {
		t.Fatalf("应上传成功: %#v", got)
	}
	rm := api.sentMedia.(*dto.RichMediaMessage)
	if rm.FileName != "自定义名称.zip" {
		t.Errorf("文件名应优先取 file_name: got %q", rm.FileName)
	}
}
