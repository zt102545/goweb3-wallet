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
// 阶段 3：交易广播（Transaction Broadcasting）
// ============================================================================
// 本阶段聚焦：如何构造一笔转账交易、用私钥签名、广播上链。
//
// Web3 知识点：一笔以太坊交易（transaction）由哪些字段组成？
// ---------------------------------------------------------------------------
// 一笔"转账"在以太坊里就是一条交易。它的核心字段（Legacy 类型）：
//
//   Nonce    : 账户计数器，防止重放、保证顺序（前面讲过）
//   GasPrice : 每单位 gas 愿意付的价格（越高越快被矿工打包）
//   GasLimit : 这笔交易最多愿意消耗的 gas 量
//   To       : 收款地址
//   Value    : 转账金额（单位 wei）
//   Data     : 附加数据（转账是空；调用合约时这里是合约方法编码，阶段5会讲）
//
// 后来 EIP-1559 引入了新的费用模型（MaxFeePerGas + MaxPriorityFeePerGas），
// 替代了单一的 GasPrice。阶段 4 会专门讲 gas，这里先用最简单的方式跑通转账。
//
// Web3 知识点：交易的生命周期
// ---------------------------------------------------------------------------
//   构造交易 → 用私钥签名 → 广播到节点 → 进入内存池 → 被打包进区块 → 上链
//
// 记住几个关键点：
//  1. 签名必须在本地完成（私钥不能离开你的服务器），签完才广播
//  2. 广播 ≠ 确认，广播后还要查回执才知道成没成
//  3. 链上所有操作（转账、调合约）本质都是"发一笔交易"

// TransactionManager 负责交易的构造、签名、广播。
// 它需要持有链连接（查 nonce、广播）和签名私钥。
type TransactionManager struct {
	chain   ChainClient // 链连接（查 nonce、广播、查回执）
	chainID *big.Int    // 链 ID，签名时要用（EIP-155 防重放）
}

// ChainClient 是交易管理器对链交互能力的依赖接口。
// 定义成接口是为了解耦，也方便后续测试时 mock。
//
// Web3 知识点：为什么签名时要 chainID？
// ---------------------------------------------------------------------------
// EIP-155 规定，签名时要把 chainID 一起"算进"签名里。这样一笔在主网签的
// 交易，拿到测试网去广播会被拒绝（因为 chainID 不匹配），从而防止
// "把 A 链的交易重放到 B 链"的攻击。
type ChainClient interface {
	PendingNonceAt(ctx context.Context, addr common.Address) (uint64, error)
	SendTransaction(ctx context.Context, tx *types.Transaction) error
	TransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error)
}

// NewTransactionManager 创建一个交易管理器。
// chainID 传 nil 时，会退化为不启用 EIP-155 保护的 legacy 签名（不推荐，仅测试用）。
func NewTransactionManager(chain ChainClient, chainID *big.Int) *TransactionManager {
	return &TransactionManager{chain: chain, chainID: chainID}
}

// Transfer 构造并广播一笔 ETH 转账。
//
// 参数：
//   ctx      — 上下文（用于超时控制）
//   privKey  — 付款方私钥
//   to       — 收款地址
//   value    — 转账金额（单位 wei）
//   gasPrice — gas 价格（单位 wei）
//   gasLimit — gas 上限
//
// 返回交易哈希（txHash）。
func (m *TransactionManager) Transfer(
	ctx context.Context,
	privKey *ecdsa.PrivateKey,
	to common.Address,
	value *big.Int,
	gasPrice *big.Int,
	gasLimit uint64,
) (common.Hash, error) {
	// 1. 从私钥算出付款方地址（用于查 nonce）
	from := crypto.PubkeyToAddress(privKey.PublicKey)

	// 2. 查 nonce：这个地址下一笔交易应该用的编号
	nonce, err := m.chain.PendingNonceAt(ctx, from)
	if err != nil {
		return common.Hash{}, fmt.Errorf("查询 nonce 失败: %w", err)
	}

	// 3. 构造交易
	//    Data 传 nil，因为纯转账不需要附加数据
	tx := types.NewTransaction(nonce, to, value, gasLimit, gasPrice, nil)

	// 4. 用私钥签名
	//    NewEIP155Signer(chainID) 生成一个"带链保护的签名器"
	//    这样签名里就包含了 chainID，防止跨链重放
	signer := types.NewEIP155Signer(m.chainID)
	signedTx, err := types.SignTx(tx, signer, privKey)
	if err != nil {
		return common.Hash{}, fmt.Errorf("签名交易失败: %w", err)
	}

	// 5. 广播到链上
	if err := m.chain.SendTransaction(ctx, signedTx); err != nil {
		return common.Hash{}, fmt.Errorf("广播交易失败: %w", err)
	}

	return signedTx.Hash(), nil
}

// TransferWithDefaults 转账的便捷版，gasPrice/gasLimit 用默认值。
// 适合本地 Anvil 这种"gas 不值钱"的场景快速跑通。
func (m *TransactionManager) TransferWithDefaults(
	ctx context.Context,
	privKey *ecdsa.PrivateKey,
	to common.Address,
	value *big.Int,
) (common.Hash, error) {
	// 本地链用固定值：gasPrice 1 gwei，gasLimit 21000（标准转账固定值）
	gasPrice := big.NewInt(1_000_000_000) // 1 gwei
	return m.Transfer(ctx, privKey, to, value, gasPrice, 21000)
}

// WaitForReceipt 轮询等待交易上链，返回交易回执。
//
// Web3 知识点：为什么广播后还要"等回执"？
// ---------------------------------------------------------------------------
// SendTransaction 只是把交易丢进了节点的内存池，此时交易【还没上链】。
// 要确认交易真的成功，必须等它被打包进区块，然后查它的回执。
//
// 回执里最关键的字段：
//   Status  : 1 成功 / 0 失败（失败通常是合约执行出错 revert）
//   GasUsed : 实际消耗的 gas
//
// 本地 Anvil 默认"即时出块"，所以这里通常几毫秒就能拿到回执。
// 真实主网上可能要等几秒到几十秒（甚至更久，如果 gas 给太低）。
func (m *TransactionManager) WaitForReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	// 这里用了一个简单的轮询循环。真实生产会做得更精细（指数退避、超时、区块确认数）。
	for {
		receipt, err := m.chain.TransactionReceipt(ctx, txHash)
		if err == nil && receipt != nil {
			return receipt, nil
		}
		// 检查上下文是否已取消（超时/主动取消）
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("等待交易回执超时: %w", ctx.Err())
		default:
		}
		// 简单延时后重试（避免忙轮询打爆节点）
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("等待交易回执超时: %w", ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
}
