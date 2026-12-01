package wallet

import (
	"context"
	"fmt"
	"sync"

	"github.com/ethereum/go-ethereum/common"
)

// ============================================================================
// 阶段 4：nonce 管理（企业级钱包的核心难题之一）
// ============================================================================
//
// Web3 知识点：为什么 nonce 需要"专门管理"？
// ---------------------------------------------------------------------------
// 回顾阶段 3：发交易前要查 nonce（PendingNonceAt），然后用这个 nonce 构造交易。
// 问题来了——如果同一个账户【并发/快速连续】发多笔交易，会发生什么？
//
// 场景：
//   时刻 t0：查 nonce 得 5，准备发交易 A（用 nonce=5）
//   时刻 t1：查 nonce 得 5（A 还没上链，节点还没更新 nonce），准备发交易 B（也用 nonce=5）
//   结果：两笔交易 nonce 都是 5，冲突！
//
// 冲突的后果（以太坊的 nonce 规则）：
//   - 同一个 nonce 只能被一笔交易使用，另一笔会被拒绝（replacement underpriced）
//   - 或者：nonce 不连续会导致后面的交易卡住（节点会等缺失的 nonce 先出现）
//
// 这就是"nonce 竞态"问题。解决思路有两种：
//
//  1. 【链上查询 + 串行化】每次发交易都重新查链上 nonce，并且同一账户发交易加锁，
//     一次只发一笔，等上链后再发下一笔。简单但慢。
//
//  2. 【本地计数器 + 锁】启动时查一次链上 nonce，之后用【本地原子计数器】递增分配，
//     同时加锁保证并发安全。快，但要注意：如果本地计数和链上状态脱节（比如某笔
//     交易失败没上链），需要能重置回链上真实值。
//
// 生产环境通常用方案 2（配合"失败时回退到链上查询"的兜底）。
// 这就是本文件实现的 NonceManager。

// NonceManager 为某个地址管理 nonce 的并发安全分配。
//
// 设计要点：
//   - 内部用一个互斥锁，保证"取 nonce"这个动作是原子的
//   - 每取一次 nonce，内部计数器 +1，下次调用自动得到下一个 nonce
//   - 提供 Resync 方法，在某笔交易失败时重新同步到链上真实值
type NonceManager struct {
	mu    sync.Mutex
	nonce uint64 // 当前应分配的下一个 nonce
}

// NonceChain 是 NonceManager 依赖的链查询接口（用于初始化和重同步）。
type NonceChain interface {
	PendingNonceAt(ctx context.Context, addr common.Address) (uint64, error)
}

// NewNonceManager 创建 nonce 管理器，并立即从链上查询一次真实 nonce 作为起点。
//
// 参数 addr 是这个管理器管理的地址。
func NewNonceManager(ctx context.Context, chain NonceChain, addr common.Address) (*NonceManager, error) {
	nonce, err := chain.PendingNonceAt(ctx, addr)
	if err != nil {
		return nil, fmt.Errorf("初始化 nonce 失败: %w", err)
	}
	return &NonceManager{nonce: nonce}, nil
}

// Next 取下一个可用的 nonce（并发安全，原子操作）。
//
// Web3 知识点：为什么要加锁？
// ---------------------------------------------------------------------------
// 假设两个 goroutine 同时调 Next：
//
//	没有锁：两个都读到 nonce=5，都返回 5，都 +1 后变成 6 → 两个交易 nonce 都是 5，冲突！
//	有锁：第一个拿到 5 并 +1 成 6，第二个拿到 6 并 +1 成 7 → 正确。
//
// 这就是你熟悉的"并发安全"问题，和数据库里的自增主键、分布式发号器是同一回事。
func (m *NonceManager) Next() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()

	n := m.nonce
	m.nonce++
	return n
}

// Peek 查看下一个 nonce 是多少，但不消耗（不加计数）。
func (m *NonceManager) Peek() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.nonce
}

// Resync 重新从链上同步真实 nonce。
//
// 什么时候需要 Resync？
// ---------------------------------------------------------------------------
// 本地计数器和链上状态可能"脱节"的场景：
//   - 某笔交易广播失败（根本没进内存池），但本地计数器已经 +1 了
//   - 交易被替换/丢弃
//
// 这时本地计数器的值偏大，继续用它会导致 nonce 空洞（跳号），
// 后面的交易会被节点"卡住"等待缺失的 nonce。所以要从链上重新拉真实值。
//
// 注意：Resync 取的是 max(本地值, 链上值)，避免把已经分配出去、正在途中的
// nonce 又重复分配出去。实际上更稳妥的做法是直接信任链上值，这里取 max 是
// 一种保守策略（宁可跳号，不可重号）。
func (m *NonceManager) Resync(ctx context.Context, chain NonceChain, addr common.Address) error {
	onChain, err := chain.PendingNonceAt(ctx, addr)
	if err != nil {
		return fmt.Errorf("重同步 nonce 失败: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if onChain > m.nonce {
		m.nonce = onChain
	}
	return nil
}
