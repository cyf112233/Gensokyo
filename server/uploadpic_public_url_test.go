package server

import (
	"bytes"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/hoshinonyaruko/gensokyo/config"
	"github.com/hoshinonyaruko/gensokyo/template"
)

// loadConfigWithPublicURL 用模板替换注入 public_url，写入临时 config.yml 并加载。
func loadConfigWithPublicURL(t *testing.T, publicURL string) {
	t.Helper()
	yml := template.ConfigTemplate
	if publicURL != "" {
		yml = strings.Replace(yml, `public_url: ""`, `public_url: "`+publicURL+`"`, 1)
	}
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(yml), 0600); err != nil {
		t.Fatalf("写入测试配置失败: %v", err)
	}
	if _, err := config.LoadConfig(path, false); err != nil {
		t.Fatalf("加载测试配置失败: %v", err)
	}
}

// TestPublicChannelTempURLConfigured 配置 public_url 后，媒体 URL 用它拼接，不再拼本地端口。
func TestPublicChannelTempURLConfigured(t *testing.T) {
	loadConfigWithPublicURL(t, "https://demo.trycloudflare.com")
	if got := publicChannelTempURL("abc.png"); got != "https://demo.trycloudflare.com/channel_temp/abc.png" {
		t.Fatalf("publicChannelTempURL = %q, want https://demo.trycloudflare.com/channel_temp/abc.png", got)
	}
}

// TestPublicChannelTempURLTrailingSlash 配置带尾斜杠时不产生双斜杠。
func TestPublicChannelTempURLTrailingSlash(t *testing.T) {
	loadConfigWithPublicURL(t, "https://demo.trycloudflare.com/")
	if got := publicChannelTempURL("abc.png"); got != "https://demo.trycloudflare.com/channel_temp/abc.png" {
		t.Fatalf("publicChannelTempURL = %q, 不应出现双斜杠", got)
	}
}

// TestPublicChannelTempURLEmpty 留空 public_url 时返回空串，调用方回退旧逻辑。
func TestPublicChannelTempURLEmpty(t *testing.T) {
	loadConfigWithPublicURL(t, "")
	if got := publicChannelTempURL("abc.png"); got != "" {
		t.Fatalf("public_url 为空时应返回空串，got %q", got)
	}
}

// postBase64Image 向 uploadpic handler 发一个带 base64Image 表单的请求，返回响应体。
func postBase64Image(t *testing.T, h gin.HandlerFunc) string {
	t.Helper()
	gin.SetMode(gin.TestMode)

	// 标准 1x1 合法 PNG（image.DecodeConfig 可识别）
	const pngB64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("base64Image", pngB64)
	_ = w.Close()

	r := httptest.NewRequest(http.MethodPost, "/uploadpic", &body)
	r.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()

	engine := gin.New()
	engine.POST("/uploadpic", h)
	engine.ServeHTTP(rec, r)

	if rec.Code != http.StatusOK {
		t.Fatalf("uploadpic 返回 %d, body=%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// TestUploadBase64ImageHandlerPublicURL 配置 public_url 时，图床返回公网 https 地址（cloudflared 场景）。
func TestUploadBase64ImageHandlerPublicURL(t *testing.T) {
	loadConfigWithPublicURL(t, "https://demo.trycloudflare.com")
	// handler 会把文件写到 ./channel_temp/，测试后清理
	defer os.RemoveAll("./channel_temp/")

	body := postBase64Image(t, UploadBase64ImageHandler(NewRateLimiter()))
	if !strings.Contains(body, "https://demo.trycloudflare.com/channel_temp/") {
		t.Fatalf("响应应包含 public_url 拼接的 https 地址，got %s", body)
	}
	if strings.Contains(body, ":15630") || strings.Contains(body, "http://") {
		t.Fatalf("不应再出现本地端口或 http 明文，got %s", body)
	}
}

// TestUploadBase64RecordHandlerPublicURL 语音床上传同样返回 public_url 地址。
func TestUploadBase64RecordHandlerPublicURL(t *testing.T) {
	loadConfigWithPublicURL(t, "https://demo.trycloudflare.com")
	defer os.RemoveAll("./channel_temp/")

	silkBytes := []byte("#!SILK_V3 public-url-record-test")
	b64 := base64.StdEncoding.EncodeToString(silkBytes)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("base64Record", b64)
	_ = w.Close()

	r := httptest.NewRequest(http.MethodPost, "/uploadrecord", &body)
	r.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()

	engine := gin.New()
	engine.POST("/uploadrecord", UploadBase64RecordHandler(NewRateLimiter()))
	engine.ServeHTTP(rec, r)

	if rec.Code != http.StatusOK {
		t.Fatalf("uploadrecord 返回 %d, body=%s", rec.Code, rec.Body.String())
	}
	got := rec.Body.String()
	if !strings.Contains(got, "https://demo.trycloudflare.com/channel_temp/") {
		t.Fatalf("语音响应应包含 public_url 拼接的 https 地址，got %s", got)
	}
}
