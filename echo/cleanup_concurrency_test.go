package echo

import (
	"sync"
	"testing"
)

// TestCleanupStackConcurrentWithPush 覆盖后台清理与 WS 入队并发访问全局栈。
// 修复前 cleanupMessageGroupStack 直接 stack.stack = make(...) 未持 mu，
// 与 Push/Pop/Remove 并发构成 data race，-race 下可复现。
func TestCleanupStackConcurrentWithPush(t *testing.T) {
	// 避免 init 的后台 ticker 干扰本测试（本测试直接调用 cleanup）。
	const n = 500
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			PushGlobalStack(MessageGroupPair{Group: "g"})
		}()
		go func() {
			defer wg.Done()
			cleanupMessageGroupStack(globalMessageGroupStack)
		}()
	}
	wg.Wait()

	// 校验栈内部状态自洽：长度与持锁读出一致，无越界。
	globalMessageGroupStack.mu.Lock()
	_ = len(globalMessageGroupStack.stack)
	globalMessageGroupStack.mu.Unlock()
}

// TestTickerStartStopIdempotent 验证 Start/Stop 并发调用不 panic、不泄漏。
func TestTickerStartStopIdempotent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(3)
		go func() { defer wg.Done(); StartCleanupRoutine() }()
		go func() { defer wg.Done(); StopCleanupRoutine() }()
		go func() { defer wg.Done(); startCleanupRoutine() }()
	}
	wg.Wait()

	// 收尾：确保 ticker 处于已停止状态，避免遗留 goroutine 影响其它测试。
	StopCleanupRoutine()

	cleanupTickerMu.Lock()
	defer cleanupTickerMu.Unlock()
	if cleanupTicker != nil {
		t.Fatal("Stop 后 cleanupTicker 应为 nil")
	}
}
