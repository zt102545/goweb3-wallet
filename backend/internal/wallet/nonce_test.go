package wallet

import (
	"context"
	"sync"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

// TestNonceManager_Sequential 验证顺序分配：0,1,2,3...
func TestNonceManager_Sequential(t *testing.T) {
	nm := &NonceManager{nonce: 0}

	for i := uint64(0); i < 10; i++ {
		got := nm.Next()
		if got != i {
			t.Errorf("第 %d 次 Next 期望 %d，实际 %d", i, i, got)
		}
	}
}

// TestNonceManager_Concurrent 核心验证：并发调用 Next，绝不能出现重复 nonce。
//
// 这是 nonce 管理的意义所在。用 100 个 goroutine 各取 100 次，
// 总共应得到 0..9999 且互不重复。如果有重复，说明并发不安全，会导致交易冲突。
func TestNonceManager_Concurrent(t *testing.T) {
	nm := &NonceManager{nonce: 0}

	const goroutines = 100
	const each = 100

	var wg sync.WaitGroup
	// 用一个 map 记录所有取到的 nonce（加锁保护 map 并发写）
	var mu sync.Mutex
	seen := make(map[uint64]bool)

	wg.Add(goroutines)
	for g := 0; g < goroutines; g++ {
		go func() {
			defer wg.Done()
			for i := 0; i < each; i++ {
				n := nm.Next()
				mu.Lock()
				if seen[n] {
					t.Errorf("nonce 重复分配: %d", n)
				}
				seen[n] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	// 总共应分配 goroutines*each 个，且从 0 连续到 goroutines*each-1
	total := goroutines * each
	if len(seen) != total {
		t.Errorf("分配的 nonce 数量不对：期望 %d，实际 %d", total, len(seen))
	}
	for i := 0; i < total; i++ {
		if !seen[uint64(i)] {
			t.Errorf("nonce %d 缺失", i)
		}
	}
}

// TestNonceManager_Resync 验证 Resync：链上值更大时更新，更小时保持。
func TestNonceManager_Resync(t *testing.T) {
	nm := &NonceManager{nonce: 10}

	// 模拟链上真实 nonce 是 20（本地落后了）
	mock := &nonceMock{nonce: 20}
	err := nm.Resync(context.Background(), mock, common.Address{})
	if err != nil {
		t.Fatalf("Resync 失败: %v", err)
	}
	if nm.Peek() != 20 {
		t.Errorf("Resync 后期望 20，实际 %d", nm.Peek())
	}

	// 模拟链上 nonce 是 5（本地超前了，取 max 保持 20）
	mock2 := &nonceMock{nonce: 5}
	_ = nm.Resync(context.Background(), mock2, common.Address{})
	if nm.Peek() != 20 {
		t.Errorf("链上值更小时应保持本地值，期望 20，实际 %d", nm.Peek())
	}
}

// nonceMock 实现 NonceChain 接口的测试替身。
type nonceMock struct {
	nonce uint64
}

func (m *nonceMock) PendingNonceAt(ctx context.Context, addr common.Address) (uint64, error) {
	return m.nonce, nil
}
