package wallet

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// ============================================================================
// 阶段 3 + 4：交易广播 与 nonce/gas 管理
// ============================================================================
// 阶段 3 实现了最基础的转账（legacy 交易 + 每次实时查 nonce）。
// 阶段 4 升级为：EIP-1559 动态费用 + 并发安全的 nonce 管理。
//
// 一笔交易的完整字段（以 EIP-1559 动态费用交易为例）：
//   Nonce                 : 账户计数器
//   MaxFeePerGas          : 最高愿意付的每单位 gas 价格
//   MaxPriorityFeePerGas  : 给矿工的小费
//   GasLimit              : 最多消耗的 gas
//   To                    : 收款地址
//   Value                 : 金额（wei）
//   Data                  : 附加数据（转账为空，调合约时放方法编码）

// ChainClient 是交易管理器对链交互能力的依赖接口。
// 定义成接口是为了解耦，也方便测试时 mock。
//
// Web3 知识点：为什么签名时要 chainID？
// EIP-155 规定签名时把 chainID 一起算进去，防止"把 A 链交易重放到 B 链"。
type ChainClient interface {
	PendingNonceAt(ctx context.Context, addr common.Address) (uint64, error)
	SendTransaction(ctx context.Context, tx *types.Transaction) error
	TransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error)
	SuggestGasPrice(ctx context.Context) (*big.Int, error)
	SuggestGasTipCap(ctx context.Context) (*big.Int, error)
	HeaderByNumber(ctx context.Context, number *big.Int) (*big.Int, error) // 返回 baseFee（简化）
}

// TransactionManager 负责交易的构造、签名、广播。
// 阶段 4 起，它可以持有一个 NonceManager，实现并发安全的 nonce 分配。
type TransactionManager struct {
	chain   ChainClient   // 链连接
	chainID *big.Int      // 链 ID
	nonces  *NonceManager // 可选的 nonce 管理器（nil 则每次实时查链上 nonce）
}

// NewTransactionManager 创建一个交易管理器。
func NewTransactionManager(chain ChainClient, chainID *big.Int) *TransactionManager {
	return &TransactionManager{chain: chain, chainID: chainID}
}

// WithNonceManager 为交易管理器挂载一个 nonce 管理器，启用并发安全模式。
//
// 用法：先 NewNonceManager(ctx, chain, fromAddr) 创建 nonce 管理器，
// 再调用本方法挂载。挂载后，发交易会用本地计数器分配 nonce（并发安全），
// 而不是每次都查链上（慢且会竞态）。
func (m *TransactionManager) WithNonceManager(nm *NonceManager) *TransactionManager {
	m.nonces = nm
	return m
}

// Transfer 构造并广播一笔 ETH 转账（EIP-1559 动态费用交易）。
//
// 参数：
//
//	ctx                  — 上下文
//	privKey              — 付款方私钥
//	to                   — 收款地址
//	value                — 金额（wei）
//	maxFeePerGas         — 最高费（EIP-1559）
//	maxPriorityFeePerGas — 优先费/小费（EIP-1559）
//	gasLimit             — gas 上限
func (m *TransactionManager) Transfer(
	ctx context.Context,
	privKey *ecdsa.PrivateKey,
	to common.Address,
	value *big.Int,
	maxFeePerGas *big.Int,
	maxPriorityFeePerGas *big.Int,
	gasLimit uint64,
) (common.Hash, error) {
	from := crypto.PubkeyToAddress(privKey.PublicKey)

	// 1. 获取 nonce：优先用本地管理器（并发安全），否则实时查链上
	var nonce uint64
	if m.nonces != nil {
		nonce = m.nonces.Next()
	} else {
		n, err := m.chain.PendingNonceAt(ctx, from)
		if err != nil {
			return common.Hash{}, fmt.Errorf("查询 nonce 失败: %w", err)
		}
		nonce = n
	}

	// 2. 构造 EIP-1559 动态费用交易
	//    types.NewTx 是构造"任意类型交易"的通用入口，传入 DynamicFeeTx 结构
	//    表示这是一笔 EIP-1559 交易（对比阶段 3 的 legacy NewTransaction）
	tx := types.NewTx(&types.DynamicFeeTx{
		Nonce:     nonce,
		To:        &to,
		Value:     value,
		Gas:       gasLimit,
		GasFeeCap: maxFeePerGas,         // MaxFeePerGas
		GasTipCap: maxPriorityFeePerGas, // MaxPriorityFeePerGas
	})

	// 3. 签名（用 London 升级后的 signer）
	signer := types.NewLondonSigner(m.chainID)
	signedTx, err := types.SignTx(tx, signer, privKey)
	if err != nil {
		// 签名失败要回退 nonce（本地计数器可能已 +1）
		if m.nonces != nil {
			// 简单起见这里不回退，由调用方 Resync 兜底
		}
		return common.Hash{}, fmt.Errorf("签名交易失败: %w", err)
	}

	// 4. 广播
	if err := m.chain.SendTransaction(ctx, signedTx); err != nil {
		// 广播失败：本地 nonce 计数器和链上脱节了，建议调用方 Resync
		return common.Hash{}, fmt.Errorf("广播交易失败: %w", err)
	}

	return signedTx.Hash(), nil
}

// TransferLegacy 构造并广播一笔 legacy 交易（旧的单一 GasPrice 模型）。
// 保留这个方法是为了让你对比两种交易类型，生产环境推荐用 Transfer（EIP-1559）。
func (m *TransactionManager) TransferLegacy(
	ctx context.Context,
	privKey *ecdsa.PrivateKey,
	to common.Address,
	value *big.Int,
	gasPrice *big.Int,
	gasLimit uint64,
) (common.Hash, error) {
	from := crypto.PubkeyToAddress(privKey.PublicKey)

	nonce, err := m.chain.PendingNonceAt(ctx, from)
	if err != nil {
		return common.Hash{}, fmt.Errorf("查询 nonce 失败: %w", err)
	}

	tx := types.NewTransaction(nonce, to, value, gasLimit, gasPrice, nil)
	signer := types.NewEIP155Signer(m.chainID)
	signedTx, err := types.SignTx(tx, signer, privKey)
	if err != nil {
		return common.Hash{}, fmt.Errorf("签名交易失败: %w", err)
	}

	if err := m.chain.SendTransaction(ctx, signedTx); err != nil {
		return common.Hash{}, fmt.Errorf("广播交易失败: %w", err)
	}

	return signedTx.Hash(), nil
}

// TransferWithAutoFees 转账的便捷版：自动从节点查询建议的 gas 费用。
// 这是生产环境最常用的方式——不用手动填 gas，让节点给出合理建议。
func (m *TransactionManager) TransferWithAutoFees(
	ctx context.Context,
	privKey *ecdsa.PrivateKey,
	to common.Address,
	value *big.Int,
) (common.Hash, error) {
	// 查节点建议的小费
	tip, err := m.chain.SuggestGasTipCap(ctx)
	if err != nil {
		return common.Hash{}, fmt.Errorf("查询建议 gas 失败: %w", err)
	}

	// 估算 gas 上限（纯转账固定 21000）
	gasLimit := uint64(21000)

	// maxFee = tip * 2 + 1 gwei（给足余量）
	maxFee := new(big.Int).Mul(tip, big.NewInt(2))
	maxFee.Add(maxFee, big.NewInt(1_000_000_000))

	return m.Transfer(ctx, privKey, to, value, maxFee, tip, gasLimit)
}

// TransferWithDefaults 转账的便捷版，用固定默认 gas（仅本地 Anvil 快速测试）。
// 生产环境请用 TransferWithAutoFees。
func (m *TransactionManager) TransferWithDefaults(
	ctx context.Context,
	privKey *ecdsa.PrivateKey,
	to common.Address,
	value *big.Int,
) (common.Hash, error) {
	return m.TransferWithAutoFees(ctx, privKey, to, value)
}

// WaitForReceipt 轮询等待交易上链，返回交易回执。
//
// Web3 知识点：为什么广播后还要"等回执"？
// SendTransaction 只是把交易丢进内存池，还没上链。要确认成功，
// 必须等它被打包进区块，然后查回执（Status: 1成功/0失败，GasUsed）。
func (m *TransactionManager) WaitForReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	for {
		receipt, err := m.chain.TransactionReceipt(ctx, txHash)
		if err == nil && receipt != nil {
			return receipt, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("等待交易回执超时: %w", ctx.Err())
		default:
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("等待交易回执超时: %w", ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
}
