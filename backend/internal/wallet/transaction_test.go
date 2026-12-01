package wallet

import (
	"context"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// mockChain 是一个 ChainClient 接口的测试替身（mock）。
// 不连真实节点，用于验证交易构造/签名逻辑是否正确。
type mockChain struct {
	nonce   uint64
	sentTx  *types.Transaction // 记录"广播"出去的交易，用于断言
	receipt *types.Receipt
}

func (m *mockChain) PendingNonceAt(ctx context.Context, addr common.Address) (uint64, error) {
	return m.nonce, nil
}

func (m *mockChain) SendTransaction(ctx context.Context, tx *types.Transaction) error {
	m.sentTx = tx
	return nil
}

func (m *mockChain) TransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error) {
	return m.receipt, nil
}

func (m *mockChain) SuggestGasPrice(ctx context.Context) (*big.Int, error) {
	return big.NewInt(1_000_000_000), nil
}

func (m *mockChain) SuggestGasTipCap(ctx context.Context) (*big.Int, error) {
	return big.NewInt(1_000_000_000), nil
}

func (m *mockChain) HeaderByNumber(ctx context.Context, number *big.Int) (*big.Int, error) {
	return big.NewInt(1_000_000_000), nil
}

// TestTransfer 验证转账交易能被正确构造、签名、广播（EIP-1559）。
func TestTransfer(t *testing.T) {
	mock := &mockChain{nonce: 5, receipt: &types.Receipt{Status: 1, GasUsed: 21000}}

	// 生成付款方私钥
	priv, _ := crypto.GenerateKey()
	from := crypto.PubkeyToAddress(priv.PublicKey)

	tm := NewTransactionManager(mock, big.NewInt(31337))
	to := common.HexToAddress("0x70997970C51812dc3A010C7d01b50e0d17dc79C8")
	value := big.NewInt(1_000_000_000_000_000_000) // 1 ETH

	// EIP-1559：maxFee = 2 gwei，tip = 1 gwei
	txHash, err := tm.Transfer(context.Background(), priv, to, value, big.NewInt(2_000_000_000), big.NewInt(1_000_000_000), 21000)
	if err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	// 断言广播的交易 nonce 正确
	if mock.sentTx == nil {
		t.Fatal("交易没有被广播")
	}
	if mock.sentTx.Nonce() != 5 {
		t.Errorf("nonce 期望 5，实际 %d", mock.sentTx.Nonce())
	}

	// 断言收款地址正确
	if *mock.sentTx.To() != to {
		t.Errorf("收款地址不符")
	}

	// 断言金额正确
	if mock.sentTx.Value().Cmp(value) != 0 {
		t.Errorf("金额不符")
	}

	// 断言交易哈希非零
	if txHash == (common.Hash{}) {
		t.Errorf("交易哈希为空")
	}

	// 断言这是 EIP-1559 动态费用交易（Type == 2）
	if mock.sentTx.Type() != types.DynamicFeeTxType {
		t.Errorf("期望 EIP-1559 交易类型(2)，实际 %d", mock.sentTx.Type())
	}

	_ = from
}

// TestTransfer_SignatureRecoverable 核心验证：广播出去的签名交易，能恢复出付款方地址。
// 这是"签名正确性"的最硬核检验——从签名的交易里反推出 from，必须等于私钥对应地址。
func TestTransfer_SignatureRecoverable(t *testing.T) {
	mock := &mockChain{nonce: 0, receipt: &types.Receipt{Status: 1, GasUsed: 21000}}

	priv, _ := crypto.GenerateKey()
	from := crypto.PubkeyToAddress(priv.PublicKey)

	tm := NewTransactionManager(mock, big.NewInt(31337))
	to := common.HexToAddress("0x70997970C51812dc3A010C7d01b50e0d17dc79C8")

	_, err := tm.Transfer(context.Background(), priv, to, big.NewInt(1000), big.NewInt(2_000_000_000), big.NewInt(1_000_000_000), 21000)
	if err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	// 从广播出去的交易里恢复发送者地址（EIP-1559 用 London signer）
	signer := types.NewLondonSigner(big.NewInt(31337))
	recoveredFrom, err := types.Sender(signer, mock.sentTx)
	if err != nil {
		t.Fatalf("从交易恢复发送者失败: %v", err)
	}

	if recoveredFrom != from {
		t.Errorf("恢复的发送者不符\n  期望: %s\n  实际: %s", from.Hex(), recoveredFrom.Hex())
	}
}

// TestTransfer_ChainIDProtection 验证 chainID 被正确签进交易（防重放）。
func TestTransfer_ChainIDProtection(t *testing.T) {
	mock := &mockChain{nonce: 0, receipt: &types.Receipt{Status: 1}}
	priv, _ := crypto.GenerateKey()
	to := common.HexToAddress("0x70997970C51812dc3A010C7d01b50e0d17dc79C8")

	chainID := big.NewInt(31337)
	tm := NewTransactionManager(mock, chainID)
	_, err := tm.Transfer(context.Background(), priv, to, big.NewInt(1000), big.NewInt(2_000_000_000), big.NewInt(1_000_000_000), 21000)
	if err != nil {
		t.Fatalf("转账失败: %v", err)
	}

	// 用错误的 chainID 去恢复发送者，应该失败（说明 chainID 确实被签进去了）
	wrongSigner := types.NewLondonSigner(big.NewInt(1)) // 主网 chainID
	if _, err := types.Sender(wrongSigner, mock.sentTx); err == nil {
		t.Errorf("用错误 chainID 竟然能恢复发送者，说明 chainID 未参与签名")
	}
}
