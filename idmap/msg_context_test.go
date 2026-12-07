package idmap

import (
	"path/filepath"
	"testing"

	"go.etcd.io/bbolt"
)

// ensureTestMsgDB 只替换 msgContextDB 注入缝，不动进程级 msgDB 单例。
// 同包的 TestInitializeDBCustomLocation 会替换并恢复单例指针，若此前从未初始化则恢复值是 nil；
// 直接替换 msgDB 还会让清理协程拿到只有 context 桶的临时库而 panic。
// 这里用独立临时库 + 注入缝，既隔离又不会污染同包其它用例。
func ensureTestMsgDB(t *testing.T) {
	t.Helper()
	db, err := bbolt.Open(filepath.Join(t.TempDir(), "msg-context.db"), 0600, nil)
	if err != nil {
		t.Fatalf("打开临时 msg 库失败: %v", err)
	}
	for _, bucket := range []string{msgCtxBucket, msgCtxExpBucket} {
		if err := db.Update(func(tx *bbolt.Tx) error {
			_, err := tx.CreateBucketIfNotExists([]byte(bucket))
			return err
		}); err != nil {
			t.Fatalf("创建桶 %s 失败: %v", bucket, err)
		}
	}
	prev := msgContextDB
	msgContextDB = func() *bbolt.DB { return db }
	t.Cleanup(func() {
		_ = db.Close()
		msgContextDB = prev
	})
}

// TestMsgContextRoundTrip 钉住「真实 message_id → 会话」的反查契约：
// delete_msg 只拿到 message_id 时依赖它区分群聊与单聊。
func TestMsgContextRoundTrip(t *testing.T) {
	ensureTestMsgDB(t)
	const (
		msgID   = "ROBOT1.0_MSG_CTX_ROUNDTRIP"
		groupID = "31AB82CE7526BBFE4B1002C4B258FD0E"
	)
	StoreMsgContext(msgID, "group", groupID)

	kind, openID, ok := GetMsgContext(msgID)
	if !ok {
		t.Fatalf("GetMsgContext(%s) 未命中", msgID)
	}
	if kind != "group" || openID != groupID {
		t.Errorf("GetMsgContext = (%q, %q), want (group, %q)", kind, openID, groupID)
	}
}

// TestMsgContextMissing 未写入的 message_id 必须返回 ok=false，不能编造会话。
func TestMsgContextMissing(t *testing.T) {
	ensureTestMsgDB(t)
	if kind, openID, ok := GetMsgContext("ROBOT1.0_MSG_CTX_NEVER_STORED"); ok {
		t.Errorf("未写入的 message_id 不应命中: kind=%q openID=%q", kind, openID)
	}
}

// TestMsgContextOverwrite 同一 message_id 重复写入（重投递）以最后一次为准。
func TestMsgContextOverwrite(t *testing.T) {
	ensureTestMsgDB(t)
	const msgID = "ROBOT1.0_MSG_CTX_OVERWRITE"
	StoreMsgContext(msgID, "c2c", "D8FB9A0A5F5E4C3B9A1B2C3D4E5F6071")
	StoreMsgContext(msgID, "group", "31AB82CE7526BBFE4B1002C4B258FD0E")

	kind, _, ok := GetMsgContext(msgID)
	if !ok || kind != "group" {
		t.Errorf("重复写入后 kind = %q (ok=%v), want group", kind, ok)
	}
}
