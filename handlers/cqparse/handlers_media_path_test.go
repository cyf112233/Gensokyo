package cqparse

import (
	"path/filepath"
	"testing"
)

// TestCQParseTolerantPathUnescape 覆盖 cqparse 侧容错解码（与 handlers 同源）。
func TestCQParseTolerantPathUnescape(t *testing.T) {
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

// TestCQParseResolveLocalMediaPathBarePercent 复现线上失败文件名。
func TestCQParseResolveLocalMediaPathBarePercent(t *testing.T) {
	in := "file:///tmp/[怪奇日蚀(绫野なおと)][Bitter100%]_114514.zip"
	got, err := resolveLocalMediaPath(in)
	if err != nil {
		t.Fatalf("含裸 %% 的文件名不应解码失败: %v", err)
	}
	want := filepath.Clean("/tmp/[怪奇日蚀(绫野なおと)][Bitter100%]_114514.zip")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestCQParseResolveLocalMediaPathTraversal 路径穿越仍必须拒绝。
func TestCQParseResolveLocalMediaPathTraversal(t *testing.T) {
	for _, in := range []string{
		"file:///tmp/../secret.txt",
		"file:///tmp/%2e%2e/secret.txt",
	} {
		if _, err := resolveLocalMediaPath(in); err == nil {
			t.Errorf("路径穿越应被拒绝: %q", in)
		}
	}
}
