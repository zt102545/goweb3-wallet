package wallet

import (
	"context"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

// ============================================================================
// 阶段 4：gas 管理 与 EIP-1559 费用模型
// ============================================================================
//
// Web3 知识点：gas 是什么？
// ---------------------------------------------------------------------------
// gas 是以太坊的"燃料"。每笔交易、每次合约执行都要消耗 gas，并按 gas 数量
// 付费。设计 gas 的目的是：
//   1. 防止无限循环/恶意代码耗尽网络资源（每步运算都要付费）
//   2. 给矿工/验证者提供激励（手续费归他们）
//
// 一个常见的类比：gas 像汽车的油，gas price 像油价，gas limit 像你愿意加
// 多少油的上限。实际付费 = 实际消耗的 gas × gas price。
//
// ============================================================================
// Web3 知识点：EIP-1559（伦敦升级）的费用模型
// ---------------------------------------------------------------------------
// 老的 legacy 交易只有一个 GasPrice。EIP-1559 把它拆成三个值：
//
//   BaseFee（基础费）：由网络动态决定，随拥堵程度浮动，这部分会被【销毁】
//   MaxPriorityFeePerGas（优先费/小费）：给矿工的小费，越高越快被打包
//   MaxFeePerGas（最高费）：你愿意为每单位 gas 付的【上限】
//
// 实际每单位 gas 的费用 = BaseFee + PriorityFee（但不超过 MaxFeePerGas）
//
// 好处：
//   1. 用户只需设"我愿意最多付多少"（MaxFee）和"给矿工多少小费"（Priority）
//   2. BaseFee 由协议自动调节，网络拥堵时也能保证交易最终被打包
//   3. BaseFee 销毁（而不是给矿工），减缓 ETH 通胀
//
// 所以现在发交易，正确的姿势是：
//   1. 查节点建议的 gas（SuggestGasPrice / SuggestGasTipCap）
//   2. 用这些建议值构造 DynamicFeeTx（动态费用交易）
//   3. 签名广播

// GasChain 是 gas 管理依赖的链查询接口。
type GasChain interface {
	SuggestGasPrice(ctx context.Context) (*big.Int, error)
	SuggestGasTipCap(ctx context.Context) (*big.Int, error)
	HeaderByNumber(ctx context.Context, number *big.Int) (*big.Int, error) // 简化：返回 baseFee
}

// GasManager 封装 gas 费用的查询和估算。
type GasManager struct {
	chain GasChain
}

// NewGasManager 创建 gas 管理器。
func NewGasManager(chain GasChain) *GasManager {
	return &GasManager{chain: chain}
}

// SuggestEIP1559Fees 查询节点建议的 EIP-1559 费用。
//
// 返回两个值：
//
//	maxFeePerGas        — 建议的最高费
//	maxPriorityFeePerGas — 建议的优先费（小费）
//
// Web3 知识点：这两个值怎么来的？
// ---------------------------------------------------------------------------
// 节点（如 geth/anvil）会实时监控网络状态，给出"现在这个价格比较合适"的建议。
// 通常：
//   - maxPriorityFeePerGas = SuggestGasTipCap()（节点建议的小费）
//   - maxFeePerGas = baseFee × 2 + maxPriorityFeePerGas（给足余量，保证能进块）
func (g *GasManager) SuggestEIP1559Fees(ctx context.Context) (maxFeePerGas, maxPriorityFeePerGas *big.Int, err error) {
	tip, err := g.chain.SuggestGasTipCap(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("查询建议小费失败: %w", err)
	}

	// 简化处理：maxFee 给一个相对宽松的余量。
	// 真实实现会查 baseFee 精确计算，这里为了教学清晰，用"小费 × 2 + 基础兜底"。
	// 本地 Anvil 环境下这个值足够。
	maxFee := new(big.Int).Mul(tip, big.NewInt(2))
	// 加一个最小兜底，防止 tip 为 0 时 maxFee 也为 0
	maxFee.Add(maxFee, big.NewInt(1_000_000_000)) // +1 gwei

	return maxFee, tip, nil
}

// EstimateGas 估算一笔交易需要的 gas 上限。
//
// Web3 知识点：为什么要估算 gas，而不是写死？
// ---------------------------------------------------------------------------
// 不同操作的 gas 消耗差异巨大：
//   - 简单转账（ETH）：固定 21000 gas
//   - 调用合约（如 ERC20 transfer）：几万到几十万 gas，取决于合约逻辑复杂度
//
// 写死一个值的话：
//   - 写太小 → 交易执行到一半 gas 不够，失败（且 gas 不退）
//   - 写太大 → 浪费，虽然多余的 gas 会退回，但要先冻结那么多 ETH 余额
//
// 所以生产环境要"估算"。节点提供 eth_estimateGas 方法，会在本地模拟执行
// 交易，算出实际需要多少 gas。这里用一个保守的默认值 + 说明，真实估算在
// chain 层实现。
//
// 注意：本方法是一个教学简化。真实估算需要 ethclient.EstimateGas，
// 且只对合约调用有意义（纯转账永远是 21000）。
func (g *GasManager) EstimateGas(ctx context.Context, to common.Address, isContractCall bool) (uint64, error) {
	if !isContractCall {
		// 纯 ETH 转账，固定 21000
		return 21000, nil
	}
	// 合约调用给一个保守的默认值（阶段 5 会接真正的 eth_estimateGas）
	return 100_000, nil
}
