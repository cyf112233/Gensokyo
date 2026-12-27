package echo

import (
	"testing"
	"time"
)

// TestGetLazyMessagesIdUses60MinuteWindow 钉住 2026-11-17 官方规则：
// 群消息被动回复有效期由 5 分钟延长至 60 分钟，4~59 分钟内的入站 msg_id
// 仍应被选为被动回复凭据，不能被旧 4 分钟窗口提前淘汰。
func TestGetLazyMessagesIdUses60MinuteWindow(t *testing.T) {
	const groupKey = "test-passive-window-group-60m"
	const wantID = "ROBOT1.0_PASSIVE_WINDOW_10M"
	AddLazyMessageId(groupKey, wantID, time.Now().Add(-10*time.Minute))

	if got := GetLazyMessagesId(groupKey); got != wantID {
		t.Fatalf("10 分钟前的 msg_id 应仍在被动窗口内: got %q, want %q", got, wantID)
	}
}

// TestGetLazyMessagesIdv2Uses60MinuteWindow 同上，覆盖按 group.user 分桶的 v2 路径。
func TestGetLazyMessagesIdv2Uses60MinuteWindow(t *testing.T) {
	const groupKey = "test-passive-window-group-v2-60m"
	const userKey = "test-passive-window-user-v2-60m"
	const wantID = "ROBOT1.0_PASSIVE_WINDOW_V2_30M"
	AddLazyMessageIdv2(groupKey, userKey, wantID, time.Now().Add(-30*time.Minute))

	if got := GetLazyMessagesIdv2(groupKey, userKey); got != wantID {
		t.Fatalf("30 分钟前的 msg_id 应仍在被动窗口内: got %q, want %q", got, wantID)
	}
}
