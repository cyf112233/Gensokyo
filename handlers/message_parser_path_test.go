package handlers

import (
	"path/filepath"
	"testing"
)

// TestTolerantPathUnescape 覆盖容错解码：合法 %XX 解码、裸 % 与非法转义原样保留。
func TestTolerantPathUnescape(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"无百分号", "/tmp/abc.txt", "/tmp/abc.txt"},
		{"合法中文编码", "/tmp/%E7%A5%9E.txt", "/tmp/神.txt"},
		{"小写hex", "/tmp/%e7%a5%9e.txt", "/tmp/神.txt"},
		{"裸百分号文件名", "/tmp/[怪奇日蚀][Bitter100%]_114514.zip", "/tmp/[怪奇日蚀][Bitter100%]_114514.zip"},
		{"混合编码与裸百分号", "/tmp/%E7%A5%9E[Bitter100%]_114514.zip", "/tmp/神[Bitter100%]_114514.zip"},
		{"结尾裸百分号", "/tmp/abc%", "/tmp/abc%"},
		{"百分号后不足两位", "/tmp/a%2", "/tmp/a%2"},
		{"百分号后非法hex", "/tmp/a%ZZb", "/tmp/a%ZZb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tolerantPathUnescape(tt.in); got != tt.want {
				t.Errorf("tolerantPathUnescape(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestSafeLocalPathBarePercent 复现线上失败文件名：修复前 PathUnescape 报 invalid URL escape "%]_"。
func TestSafeLocalPathBarePercent(t *testing.T) {
	in := "/tmp/[怪奇日蚀(绫野なおと)][Bitter100%]_114514.zip"
	got, err := safeLocalPath(in, ".")
	if err != nil {
		t.Fatalf("含裸 %% 的文件名不应解码失败: %v", err)
	}
	if want := filepath.Clean(in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSafeLocalPathEncoded 合法 UTF-8 百分号编码仍正常解码。
func TestSafeLocalPathEncoded(t *testing.T) {
	got, err := safeLocalPath("/tmp/%E7%A5%9E.txt", ".")
	if err != nil {
		t.Fatalf("safeLocalPath 不应失败: %v", err)
	}
	if want := filepath.Clean("/tmp/神.txt"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSafeLocalPathRejectsTraversal 容错解码后 .. 路径穿越仍必须拒绝。
func TestSafeLocalPathRejectsTraversal(t *testing.T) {
	for _, in := range []string{
		"/tmp/../secret.txt",
		"/tmp/%2e%2e/secret.txt", // 编码穿越也必须拒绝
	} {
		if _, err := safeLocalPath(in, "."); err == nil {
			t.Errorf("路径穿越应被拒绝: %q", in)
		}
	}
}
