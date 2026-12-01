package wallet

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

// TestSignAndRecover 核心验证：签名 → 恢复地址，必须等于私钥对应的地址。
func TestSignAndRecover(t *testing.T) {
	w, _ := NewFromMnemonic("test test test test test test test test test test test junk")
	priv, addr, _ := w.DeriveAccount(DefaultPath(0))

	msg := []byte("hello web3")
	sig, err := SignMessage(priv, msg)
	if err != nil {
		t.Fatalf("签名失败: %v", err)
	}

	// 从签名恢复地址
	recovered, err := RecoverAddressFromMessage(msg, sig)
	if err != nil {
		t.Fatalf("恢复地址失败: %v", err)
	}

	if recovered != addr {
		t.Errorf("恢复地址不匹配\n  期望: %s\n  实际: %s", addr.Hex(), recovered.Hex())
	}
}

// TestVerifyMessage 验证 VerifyMessage 的 true/false 分支。
func TestVerifyMessage(t *testing.T) {
	w, _ := NewFromMnemonic("test test test test test test test test test test test junk")
	priv, addr, _ := w.DeriveAccount(DefaultPath(0))

	msg := []byte("hello web3")
	sig, _ := SignMessage(priv, msg)

	// 正确地址 + 正确消息 → true
	if !VerifyMessage(addr, msg, sig) {
		t.Errorf("正确场景验签失败")
	}

	// 错误地址 → false
	otherAddr := common.HexToAddress("0x0000000000000000000000000000000000000001")
	if VerifyMessage(otherAddr, msg, sig) {
		t.Errorf("错误地址竟然验签通过")
	}

	// 篡改消息 → false（签名绑定消息内容）
	if VerifyMessage(addr, []byte("hello web3!"), sig) {
		t.Errorf("篡改消息竟然验签通过，签名应绑定消息内容")
	}
}

// TestSignatureLength 验证签名是 65 字节（r||s||v）。
func TestSignatureLength(t *testing.T) {
	w, _ := NewFromMnemonic("test test test test test test test test test test test junk")
	priv, _, _ := w.DeriveAccount(DefaultPath(0))

	sig, _ := SignMessage(priv, []byte("test"))
	if len(sig) != 65 {
		t.Errorf("签名长度应为 65 字节，实际 %d", len(sig))
	}
}

// TestSignDeterministicButUnique 说明：同一消息+同一私钥签名结果一致（RFC6979 确定性签名），
// 但不同消息签名不同。
func TestSignDeterministicButUnique(t *testing.T) {
	w, _ := NewFromMnemonic("test test test test test test test test test test test junk")
	priv, _, _ := w.DeriveAccount(DefaultPath(0))

	sig1, _ := SignMessage(priv, []byte("same message"))
	sig2, _ := SignMessage(priv, []byte("same message"))
	sig3, _ := SignMessage(priv, []byte("different message"))

	if hexutil.Encode(sig1) != hexutil.Encode(sig2) {
		t.Errorf("同一消息同一私钥，两次签名结果应一致（确定性签名）")
	}
	if hexutil.Encode(sig1) == hexutil.Encode(sig3) {
		t.Errorf("不同消息的签名不应相同")
	}
}

// TestRecoverKnownSignature 用 go-ethereum 官方的 crypto.VerifySignature 交叉验证，
// 证明我们的恢复逻辑和官方实现一致。
func TestRecoverKnownSignature(t *testing.T) {
	priv, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(priv.PublicKey)

	msg := []byte("cross check")
	hash := crypto.Keccak256(msg)

	// 我们自己的签名
	sig, _ := SignMessage(priv, msg)

	// 用 go-ethereum 官方方法验证：直接比对"用官方方法恢复的地址"
	// crypto.SigToPub 是从签名恢复公钥的官方函数
	pubRecovered, err := crypto.SigToPub(hash, sig)
	if err != nil {
		t.Fatalf("官方恢复公钥失败: %v", err)
	}
	addrFromOfficial := crypto.PubkeyToAddress(*pubRecovered)

	if addrFromOfficial != addr {
		t.Errorf("官方恢复地址不符: %s vs %s", addrFromOfficial.Hex(), addr.Hex())
	}
}
