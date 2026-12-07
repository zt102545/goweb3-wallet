// Package chain 封装与以太坊链的交互（连接节点、查询链信息、广播交易等）。
//
// Web3 知识点：ethclient 与 JSON-RPC
// ---------------------------------------------------------------------------
// go-ethereum 提供了 ethclient 包，它把我们和节点之间的 JSON-RPC 通信
// 封装成了类型安全的 Go 方法。例如：
//
//	ethclient.Dial(url)           → 建立与节点的连接
//	client.ChainID(ctx)           → 查链 ID（对应 eth_chainId 这个 RPC 方法）
//	client.BlockNumber(ctx)       → 查最新区块号（对应 eth_blockNumber）
//	client.BalanceAt(ctx, addr, nil) → 查某地址余额（对应 eth_getBalance）
//
// 你不需要手动拼 JSON-RPC 报文，ethclient 帮你处理了编解码、错误、超时等。
package chain

import (
	"context"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

// Client 是对 ethclient.Client 的一层轻量封装。
// 后续阶段会在上面扩展余额查询、交易广播、nonce 管理等方法。
type Client struct {
	raw *ethclient.Client
}

// Dial 连接到一个以太坊节点。
//
// Web3 知识点：节点连接是"有状态"的长连接还是"无状态"的？
// 答：ethclient 底层是 HTTP，每次调用都是独立的 HTTP 请求，本质上无状态。
// 但它内部做了连接池复用，所以你可以放心地创建一个 Client 全局共享，
// 而不必每次查询都重新 Dial。
func Dial(rawURL string) (*Client, error) {
	c, err := ethclient.Dial(rawURL)
	if err != nil {
		return nil, err
	}
	return &Client{raw: c}, nil
}

// Close 关闭连接。
func (c *Client) Close() {
	c.raw.Close()
}

// Raw 暴露底层的 *ethclient.Client。
//
// Web3 知识点：为什么需要这个方法？
// ---------------------------------------------------------------------------
// abigen 生成的合约绑定代码（阶段 6）需要的参数类型是
// bind.ContractBackend 接口，而 *ethclient.Client 恰好实现了这个接口。
// 所以合约调用时需要拿到"原始"的 ethclient，而不是我们的轻封装。
// 这是 Go 里常见的"封装但要留一个逃生舱口"的做法。
func (c *Client) Raw() *ethclient.Client {
	return c.raw
}

// ChainID 查询当前连接的链 ID。
//
// Web3 知识点：ChainID（链 ID）是什么？
// ---------------------------------------------------------------------------
// 每条以太坊兼容链都有一个唯一 ID，用来区分不同的网络，防止"重放攻击"。
//
//   - 以太坊主网 = 1
//   - Sepolia 测试网 = 11155111
//   - Anvil 本地链默认 = 31337
//
// 为什么重要？因为交易签名时会把 chainID 一起签进去。如果攻击者把你
// 在主网上签好的交易原封不动广播到另一条链（比如测试网），因为 chainID
// 不匹配，交易会被拒绝。这就是 EIP-155 引入的保护机制。
func (c *Client) ChainID(ctx context.Context) (*big.Int, error) {
	return c.raw.ChainID(ctx)
}

// BlockNumber 查询最新的区块号。
//
// Web3 知识点：区块号（Block Number）是什么？
// ---------------------------------------------------------------------------
// 以太坊是一条"区块链"，每隔约 12 秒（Anvil 上是立即/按需）产出一个新区块。
// 区块从 0 开始编号，每个区块里打包了一批交易。
//
// 返回的 *big.Int 之所以用大整数，是因为区块号会无限增长，
// 远超 int64 能表示的范围（int64 最大约 9.2 × 10^18，而区块号目前是千万级，
// 但为了长远安全，以太坊生态统一用 big.Int 表示各种数值）。
func (c *Client) BlockNumber(ctx context.Context) (*big.Int, error) {
	n, err := c.raw.BlockNumber(ctx)
	if err != nil {
		return nil, err
	}
	return big.NewInt(int64(n)), nil
}

// BalanceAt 查询某地址的 ETH 余额。
//
// Web3 知识点：余额的单位是 wei
// ---------------------------------------------------------------------------
// 以太坊最小的单位叫 wei（为了致敬密码学家 Wei Dai）。
// 换算关系：1 ETH = 10^18 wei。
//
// 所以一个余额为 1.5 ETH 的账户，它的 balance 是 1500000000000000000 wei。
// 这是为什么所有余额、金额都用 *big.Int 表示——这个数字大到 int64 装不下
// （int64 最大约 9.2 × 10^18，勉强能装下 9 个 ETH，再多就溢出了）。
//
// 第三个参数 blockNumber 传 nil 表示"查询最新状态"。
func (c *Client) BalanceAt(ctx context.Context, addr common.Address) (*big.Int, error) {
	return c.raw.BalanceAt(ctx, addr, nil)
}

// PendingNonceAt 查询某地址的"待处理 nonce"。
//
// Web3 知识点：nonce 是什么？（这是理解以太坊交易的关键概念）
// ---------------------------------------------------------------------------
// nonce 是每个账户的一个计数器，表示"这个地址已经发起过多少笔交易"。
// 它从 0 开始，每发出一笔交易就 +1。
//
// 它有两个作用：
//  1. 防止"重放攻击"：每笔交易都带一个 nonce，同一个 nonce 不能重复使用。
//     如果别人把你签好的交易重新广播，因为 nonce 已经被用过了，会被拒绝。
//  2. 保证交易顺序：nonce 必须连续（0,1,2,3...），节点按 nonce 顺序执行。
//
// 注意区分两个 nonce：
//   - LatestNonce：已经上链的（已确认的）交易数量
//   - PendingNonce：包括还在内存池（mempool）里排队未上链的交易
//
// 发交易时应该用 PendingNonce，否则连续快速发多笔交易会 nonce 冲突。
// （阶段 4 会专门深入讲 nonce 的并发管理，这里先建立概念。）
func (c *Client) PendingNonceAt(ctx context.Context, addr common.Address) (uint64, error) {
	return c.raw.PendingNonceAt(ctx, addr)
}

// SendTransaction 把一笔【已签名】的交易广播到链上。
//
// Web3 知识点：广播（broadcast）是什么意思？
// ---------------------------------------------------------------------------
// "广播交易"就是把这笔已签名的交易发给节点，节点会把它放到内存池(mempool)，
// 然后矿工/验证者会把它打包进下一个区块。打包成功 = 交易"上链确认"。
//
// 注意：SendTransaction 只负责"提交"，不负责"等待确认"。
// 交易提交后，通常要再轮询查询回执(receipt)才能确认它是否成功上链。
func (c *Client) SendTransaction(ctx context.Context, tx *types.Transaction) error {
	return c.raw.SendTransaction(ctx, tx)
}

// TransactionReceipt 查询一笔交易的"回执"（确认交易是否上链成功）。
//
// Web3 知识点：交易回执（receipt）是什么？
// ---------------------------------------------------------------------------
// 交易被打包进区块后，会产生一个"回执"，记录了这笔交易的结果：
//   - Status：1 = 成功，0 = 失败（比如合约执行 revert）
//   - GasUsed：实际消耗了多少 gas
//   - Logs：这笔交易触发的日志/事件（阶段 5 学合约时很重要）
//
// 如果交易还没上链，这个方法会返回 nil（没有回执），
// 所以通常的做法是：广播后轮询查询回执，直到拿到为止。
func (c *Client) TransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	return c.raw.TransactionReceipt(ctx, txHash)
}

// SuggestGasPrice 查询节点建议的 legacy gas 价格。
//
// Web3 知识点：节点怎么"建议" gas 价格？
// ---------------------------------------------------------------------------
// 节点会监控最近若干区块的 gas 价格分布，给出一个"现在这个价格比较合理"的
// 建议值。这是 legacy 交易的费用来源（对应 JSON-RPC 的 eth_gasPrice）。
// EIP-1559 时代更多用 SuggestGasTipCap（见下一个方法）。
func (c *Client) SuggestGasPrice(ctx context.Context) (*big.Int, error) {
	return c.raw.SuggestGasPrice(ctx)
}

// SuggestGasTipCap 查询节点建议的 EIP-1559 优先费（小费）。
//
// Web3 知识点：优先费（priority fee / tip）是什么？
// ---------------------------------------------------------------------------
// EIP-1559 里，你给矿工的"小费"越高，矿工越愿意优先打包你的交易。
// 这个方法（对应 eth_maxPriorityFeePerGas）返回节点建议的小费值。
// 在本地 Anvil 上，这个值通常是 1 gwei 或更低。
func (c *Client) SuggestGasTipCap(ctx context.Context) (*big.Int, error) {
	return c.raw.SuggestGasTipCap(ctx)
}

// HeaderByNumber 查询指定区块的区块头，并返回该区块的 BaseFee。
//
// Web3 知识点：BaseFee 是什么？
// ---------------------------------------------------------------------------
// EIP-1559 引入的"基础费"，由协议根据网络拥堵程度自动调节（每块最多±12.5%）。
// 每个区块头里都记录了本块的 BaseFee。这部分费用会被"销毁"（burn），
// 而不是给矿工——这是 EIP-1559 和 legacy 最大的区别之一。
//
// 计算一笔 EIP-1559 交易的实际费用时，需要知道当前区块的 BaseFee。
func (c *Client) HeaderByNumber(ctx context.Context, number *big.Int) (*big.Int, error) {
	header, err := c.raw.HeaderByNumber(ctx, number)
	if err != nil {
		return nil, err
	}
	return header.BaseFee, nil
}
