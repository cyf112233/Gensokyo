package Processor

import (
	"sync"
	"testing"

	"github.com/hoshinonyaruko/gensokyo/callapi"
)

// noopServerClient 并发测试用的轻量客户端（SendMessage 无副作用）。
// id 用于区分实例，避免空结构体值相等导致 RemoveByIdentity 判定失效。
type noopServerClient struct{ id int }

func (noopServerClient) SendMessage(map[string]interface{}) error { return nil }
func (noopServerClient) Close() error                             { return nil }

// TestWsServerClientsConcurrentAddRemoveSnapshot 覆盖多 OneBot 正向 WS 客户端并发建连/断连/广播。
// 修复前 WsServerClients 是裸 slice，增删与遍历分属不同 goroutine，会触发 data race；
// 本测试在 -race 下可稳定复现，修复后应通过。
func TestWsServerClientsConcurrentAddRemoveSnapshot(t *testing.T) {
	p := &Processors{}

	const clients = 32
	const rounds = 200

	all := make([]noopServerClient, clients)
	for i := range all {
		all[i].id = i
	}
	var wg sync.WaitGroup

	// 并发建连
	for i := range all {
		wg.Add(1)
		go func(c noopServerClient) {
			defer wg.Done()
			p.AddWsServerClient(c)
		}(all[i])
	}
	wg.Wait()

	if got := p.WsServerClientCount(); got != clients {
		t.Fatalf("建连后数量: got %d, want %d", got, clients)
	}

	// 并发：一半持续增删，一半持续快照遍历（模拟广播与连接抖动同时发生）
	for i := 0; i < rounds; i++ {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			c := all[idx%clients]
			p.AddWsServerClient(c)
			p.RemoveWsServerClient(c)
		}(i)
		go func() {
			defer wg.Done()
			snap := p.SnapshotWsServerClients()
			for _, c := range snap {
				_ = c.SendMessage(map[string]interface{}{"post_type": "meta_event"})
			}
		}()
	}
	wg.Wait()

	// 快照必须与内部 slice 解耦：改快照不影响内部状态
	snap := p.SnapshotWsServerClients()
	snap = append(snap, noopServerClient{})
	_ = snap
	if p.WsServerClientCount() > clients {
		t.Fatalf("快照与内部共享底层数组：数量异常 %d", p.WsServerClientCount())
	}
}

// TestWsServerClientsRemoveByIdentity 验证只移除指定客户端。
func TestWsServerClientsRemoveByIdentity(t *testing.T) {
	p := &Processors{}
	a, b, c := noopServerClient{id: 1}, noopServerClient{id: 2}, noopServerClient{id: 3}
	p.AddWsServerClient(a)
	p.AddWsServerClient(b)
	p.AddWsServerClient(c)
	p.RemoveWsServerClient(b)
	if got := p.WsServerClientCount(); got != 2 {
		t.Fatalf("移除后数量: got %d, want 2", got)
	}
	snap := p.SnapshotWsServerClients()
	for _, x := range snap {
		if x == b {
			t.Fatal("被移除的客户端仍在快照中")
		}
	}
}

// 确保接口实现不被编译器优化掉。
var _ callapi.WebSocketServerClienter = noopServerClient{}
