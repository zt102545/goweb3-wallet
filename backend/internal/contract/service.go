// Package contract 封装与 ERC-20 代币合约的交互。
//
// Web3 知识点：Go 怎么调用智能合约？
// ---------------------------------------------------------------------------
// 关键在 abigen 生成的绑定代码（mytoken.go）。它把合约的 ABI（接口描述）
// 翻译成了类型安全的 Go 方法。这样你就能用 Go 直接调用合约，而不需要
// 手动拼"函数选择器 + 参数编码"这些底层字节。
//
// 生成的绑定里有两种对象：
//  1. MyTokenCaller   —— 只读调用（对应 view 函数，如 balanceOf/totalSupply）
//  2. MyTokenTransactor —— 写操作（发交易，如 transfer/approve，要花 gas）
//
// 本包在它们之上再封装一层业务语义（部署、查余额、转账），
// 让上层 API 调用更直观。
package contract

import (
	"context"
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"gowe3-wallet/internal/chain"
)

// errReceiptNotReady 表示交易已广播但还没上链（回执尚未产生）。
// 上层可以选择重试查询。
var errReceiptNotReady = errors.New("交易尚未上链，回执未就绪")

// Service 封装代币合约的操作。
// 它持有链连接（用于构造可签名的交易选项）和合约地址。
type Service struct {
	chain   *chain.Client
	address common.Address // 已部署合约的地址
}

// NewService 创建一个合约服务，绑定到指定地址的已部署合约。
func NewService(ch *chain.Client, contractAddr common.Address) *Service {
	return &Service{chain: ch, address: contractAddr}
}

// NewTokenInstance 基于当前链连接创建一个"已绑定地址"的合约实例。
// 这是 abigen 生成的 MyToken 对象的正确用法。
func (s *Service) NewTokenInstance() (*MyToken, error) {
	return NewMyToken(s.address, s.chain.Raw())
}

// Deploy 部署一个新的 MyToken 合约到链上，返回合约地址。
//
// Web3 知识点：用 Go 部署合约和用 forge script 部署是同一件事
// ---------------------------------------------------------------------------
// 部署合约本质就是发一笔"to 为空"的交易，交易的 data 字段是合约的
// 创建字节码（creation bytecode）。节点执行这笔交易时，会运行构造器，
// 然后返回新合约的地址。
//
// 参数：
//   - name/symbol/decimals：代币元数据
//   - initialSupply：初始供应量（注意单位是 wei，即最小单位）
//   - privKey：部署者的私钥（用于签名这笔部署交易，部署者成为初始持币者）
func Deploy(ctx context.Context, ch *chain.Client, name, symbol string, decimals uint8, initialSupply *big.Int, privKeyHex string) (common.Address, error) {
	// 把十六进制私钥转成 *ecdsa.PrivateKey（去掉可选的 0x 前缀）
	privKey, err := crypto.HexToECDSA(strip0x(privKeyHex))
	if err != nil {
		return common.Address{}, err
	}

	// 构造"带签名"的交易选项。这里用 NewKeyedTransactor 是因为部署和
	// transfer 这类写操作都需要签名；如果是只读查询，用 bind.CallOpts 即可。
	// 【知识点】NewKeyedTransactor 会同时帮你带上 chainID（EIP-155 防重放）。
	auth, err := bind.NewKeyedTransactorWithChainID(privKey, mustChainID(ctx, ch))
	if err != nil {
		return common.Address{}, err
	}

	// 部署合约：DeployMyToken 是 abigen 生成的部署函数，
	// 它会自动拼出构造字节码并广播，返回 (交易, 合约对象, 错误)。
	addr, tx, _, err := DeployMyToken(auth, ch.Raw(), name, symbol, decimals, initialSupply)
	if err != nil {
		return common.Address{}, err
	}

	// 等部署交易上链确认（拿到回执）
	_, err = bind.WaitDeployed(ctx, ch.Raw(), tx)
	if err != nil {
		return common.Address{}, err
	}

	return addr, nil
}

// TotalSupply 查询代币总供应量（只读，不花 gas）。
func (s *Service) TotalSupply(ctx context.Context) (*big.Int, error) {
	instance, err := s.NewTokenInstance()
	if err != nil {
		return nil, err
	}
	// 只读调用用 bind.CallOpts{Context: ctx}
	return instance.TotalSupply(&bind.CallOpts{Context: ctx})
}

// BalanceOf 查询某地址的代币余额（只读，不花 gas）。
func (s *Service) BalanceOf(ctx context.Context, addr common.Address) (*big.Int, error) {
	instance, err := s.NewTokenInstance()
	if err != nil {
		return nil, err
	}
	return instance.BalanceOf(&bind.CallOpts{Context: ctx}, addr)
}

// Transfer 转 amount 个代币给 to（写操作，发交易，花 gas）。
//
// Web3 知识点：合约写操作 = 一笔交易
// ---------------------------------------------------------------------------
// 调用 transfer 本质上和阶段 3 发的 ETH 转账一样，都是"构造交易→签名→广播"，
// 区别在于：
//   - ETH 转账的 to 是收款地址，value 是金额
//   - 合约调用的 to 是【合约地址】，data 是【编码后的函数调用】
//
// abigen 生成的 Transact 方法帮你把"编码函数调用"这一步隐藏了，
// 你只需要传普通参数，它内部会完成 ABI 编码。
func (s *Service) Transfer(ctx context.Context, privKeyHex string, to common.Address, amount *big.Int) (common.Hash, error) {
	privKey, err := crypto.HexToECDSA(strip0x(privKeyHex))
	if err != nil {
		return common.Hash{}, err
	}

	auth, err := bind.NewKeyedTransactorWithChainID(privKey, mustChainID(ctx, s.chain))
	if err != nil {
		return common.Hash{}, err
	}

	instance, err := s.NewTokenInstance()
	if err != nil {
		return common.Hash{}, err
	}

	tx, err := instance.Transfer(auth, to, amount)
	if err != nil {
		return common.Hash{}, err
	}

	return tx.Hash(), nil
}

// WaitReceipt 等待一笔交易上链并返回回执，status==1 表示成功。
//
// Web3 知识点：广播 ≠ 确认（阶段 3 已经讲过）
// ---------------------------------------------------------------------------
// 合约调用（transfer）广播出去后，要轮询查回执才能确认是否成功。
// 这里直接复用 chain.Client.TransactionReceipt（阶段 3 实现的那个），
// 简单轮询直到拿到回执为止。
func (s *Service) WaitReceipt(ctx context.Context, txHash common.Hash) (bool, error) {
	receipt, err := s.chain.TransactionReceipt(ctx, txHash)
	if err != nil {
		return false, err
	}
	if receipt == nil {
		return false, errReceiptNotReady
	}
	return receipt.Status == 1, nil
}

// mustChainID 查询链 ID，出错直接 panic（只在初始化阶段用）。
// 生产环境应该返回 error 而不是 panic，这里为了教学简洁。
func mustChainID(ctx context.Context, ch *chain.Client) *big.Int {
	id, err := ch.ChainID(ctx)
	if err != nil {
		panic("查询 chainID 失败: " + err.Error())
	}
	return id
}

// strip0x 去掉十六进制字符串开头的 "0x" 前缀（如果有）。
// go-ethereum 的 HexToECDSA 不接受 0x 前缀，所以统一先去掉。
func strip0x(s string) string {
	if len(s) >= 2 && s[0:2] == "0x" {
		return s[2:]
	}
	return s
}
