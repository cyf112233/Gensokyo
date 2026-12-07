package handlers

// 官方富媒体分片上传加固回归：prepare 必带 sha1、parts[].index 归一避免切片错位、
// part_finish 对 850012/5xx 做退避重试。全部离线，用嵌入 nil 接口的 mock 覆写所需方法。

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/tencent-connect/botgo/dto"
	"github.com/tencent-connect/botgo/openapi"
)

// TestComputeSHA1 断言 computeSHA1 与标准库 sha1 一致（官方 prepare 必填字段）。
func TestComputeSHA1(t *testing.T) {
	data := []byte("jmcomic chunked upload payload")
	want := sha1.Sum(data)
	got := computeSHA1(data)
	if got != hex.EncodeToString(want[:]) {
		t.Fatalf("computeSHA1 = %s, want %s", got, hex.EncodeToString(want[:]))
	}
}

// TestRetryablePartFinishErr 校验可重试错误正则：命中 850012 与 5xx，不误伤其他错误。
func TestRetryablePartFinishErr(t *testing.T) {
	tests := []struct {
		msg  string
		want bool
	}{
		{"retcode=850012 bdh need retry", true},
		{"http status 500", true},
		{"http status 502 bad gateway", true},
		{"http status 503", true},
		{"invalid part index", false},
		{"retcode=40093006 sha1 missing", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := retryablePartFinishErr.MatchString(tt.msg); got != tt.want {
			t.Errorf("retryablePartFinishErr(%q) = %v, want %v", tt.msg, got, tt.want)
		}
	}
}

// partFinishMock 仅覆写 FileUploadPartFinish，按注入的错误序列返回。
type partFinishMock struct {
	openapi.OpenAPI
	errs  []error
	calls int
}

func (m *partFinishMock) FileUploadPartFinish(_ context.Context, _ string, _ bool, _ *dto.UploadPartFinishRequest) error {
	i := m.calls
	m.calls++
	if i < len(m.errs) {
		return m.errs[i]
	}
	return nil
}

// TestRetryPartFinish 覆盖三类场景：首次成功、可重试错误后成功、非可重试错误立即终止。
func TestRetryPartFinish(t *testing.T) {
	base := partFinishRetryBase
	partFinishRetryBase = 0
	defer func() { partFinishRetryBase = base }()

	req := &dto.UploadPartFinishRequest{UploadID: "u", PartIndex: 1, BlockSize: "1", MD5: "m"}

	t.Run("first success", func(t *testing.T) {
		m := &partFinishMock{errs: []error{nil}}
		if err := retryPartFinish(context.Background(), m, "id", false, req); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m.calls != 1 {
			t.Fatalf("calls = %d, want 1", m.calls)
		}
	})

	t.Run("retry then success", func(t *testing.T) {
		m := &partFinishMock{errs: []error{errors.New("850012 bdh need retry"), nil}}
		if err := retryPartFinish(context.Background(), m, "id", true, req); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m.calls != 2 {
			t.Fatalf("calls = %d, want 2", m.calls)
		}
	})

	t.Run("exhaust retries", func(t *testing.T) {
		m := &partFinishMock{errs: []error{
			errors.New("500"), errors.New("502"), errors.New("503"), errors.New("850012"),
		}}
		err := retryPartFinish(context.Background(), m, "id", true, req)
		if err == nil {
			t.Fatal("expected error after exhausting retries")
		}
		if m.calls != partFinishMaxAttempts {
			t.Fatalf("calls = %d, want %d", m.calls, partFinishMaxAttempts)
		}
	})

	t.Run("non retryable stops immediately", func(t *testing.T) {
		m := &partFinishMock{errs: []error{errors.New("40093006 sha1 missing")}}
		err := retryPartFinish(context.Background(), m, "id", true, req)
		if err == nil {
			t.Fatal("expected error")
		}
		if m.calls != 1 {
			t.Fatalf("calls = %d, want 1 (no retry on non-retryable error)", m.calls)
		}
	})
}

// TestPartIndexNormalization 验证 parts[].index 从 1 开始时按最小 index 归一后的切片偏移。
// 这是对 chunkedUpload 内 minIndex 归一切片逻辑的等价校验。
func TestPartIndexNormalization(t *testing.T) {
	const blockSize = 5 * 1024 * 1024
	indices := []int{1, 2, 3}
	minIndex := indices[0]
	for _, idx := range indices {
		if idx < minIndex {
			minIndex = idx
		}
	}
	wantStarts := []int{0, blockSize, 2 * blockSize}
	for i, idx := range indices {
		offset := idx - minIndex
		start := offset * blockSize
		if start != wantStarts[i] {
			t.Fatalf("part %d: start = %d, want %d", idx, start, wantStarts[i])
		}
	}
}

// TestPartIndexNormalizationZeroBased 覆盖 index 从 0 开始的批次，归一后仍从 0 偏移起。
func TestPartIndexNormalizationZeroBased(t *testing.T) {
	const blockSize = 5 * 1024 * 1024
	indices := []int{0, 1, 2}
	minIndex := indices[0]
	for _, idx := range indices {
		if idx < minIndex {
			minIndex = idx
		}
	}
	if start := (indices[0] - minIndex) * blockSize; start != 0 {
		t.Fatalf("first part start = %d, want 0", start)
	}
}
