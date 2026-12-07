package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestGenericActionDispatch 验证 /<action> 通用分发：此前未硬编码、也未注册 handler 的
// 标准 action 现在能经 HTTP API 拿到明确回执，而不是 404。
func TestGenericActionDispatch(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		action  string
		method  string
		body    string
		wantRet float64
		wantYes bool
	}{
		{action: "get_msg", method: http.MethodPost, body: `{"message_id":1}`, wantRet: 100},
		{action: "set_group_admin", method: http.MethodGet, wantRet: 100},
		{action: "can_send_image", method: http.MethodPost, body: `{}`, wantRet: 0, wantYes: true},
	}

	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			r := gin.New()
			r.NoRoute(CombinedMiddleware(nil, nil))

			var req *http.Request
			if tc.method == http.MethodGet {
				req = httptest.NewRequest(http.MethodGet, "/"+tc.action+"?echo=h1", nil)
			} else {
				req = httptest.NewRequest(http.MethodPost, "/"+tc.action, strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("%s HTTP 状态: got %d, want 200 (%s)", tc.action, w.Code, w.Body.String())
			}
			var got map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("%s 回执非 JSON: %v (%s)", tc.action, err, w.Body.String())
			}
			if got["retcode"] != tc.wantRet {
				t.Errorf("%s retcode: got %v, want %v (%s)", tc.action, got["retcode"], tc.wantRet, w.Body.String())
			}
			if tc.wantYes {
				data, _ := got["data"].(map[string]interface{})
				if data == nil || data["yes"] != true {
					t.Errorf("%s 应回 yes:true: %s", tc.action, w.Body.String())
				}
			}
		})
	}
}
