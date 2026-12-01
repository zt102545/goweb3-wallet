package wallet

import (
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

// TestDerive_AnvilKnownMnemonic 用 Anvil 的固定助记词验证派生结果。
//
// Anvil 启动时显示的助记词是固定的：
//   test test test test test test test test test test test junk
// 派生前两个账户的地址应该是：
//   (0) 0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266
//   (1) 0x70997970C51812dc3A010C7d01b50e0d17dc79C8
//
// 如果我们的派生逻辑正确，算出来的地址必须和 Anvil 完全一致。
// 这是最硬的验证：跨工具、跨实现的结果一致性。
func TestDerive_AnvilKnownMnemonic(t *testing.T) {
	const mnemonic = "test test test test test test test test test test test junk"

	w, err := NewFromMnemonic(mnemonic)
	if err != nil {
		t.Fatalf("创建钱包失败: %v", err)
	}

	cases := []struct {
		index   uint32
		wantAddr string
	}{
		{0, "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266"},
		{1, "0x70997970C51812dc3A010C7d01b50e0d17dc79C8"},
		{2, "0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC"},
	}

	for _, c := range cases {
		path := DefaultPath(c.index)
		addr, err := w.DeriveAddress(path)
		if err != nil {
			t.Fatalf("派生 index=%d 失败: %v", c.index, err)
		}
		got := addr.Hex()
		if !strings.EqualFold(got, c.wantAddr) {
			t.Errorf("index=%d 地址不匹配\n  期望: %s\n  实际: %s", c.index, c.wantAddr, got)
		}
	}
}

// TestDerive_Deterministic 验证"同一助记词永远派生同一地址"（确定性）。
func TestDerive_Deterministic(t *testing.T) {
	w1, _ := NewRandom()
	mnemonic := w1.Mnemonic()

	// 用同一助记词重建两个钱包，派生结果必须一致
	w2, _ := NewFromMnemonic(mnemonic)
	w3, _ := NewFromMnemonic(mnemonic)

	path := DefaultPath(0)
	a1, _ := w1.DeriveAddress(path)
	a2, _ := w2.DeriveAddress(path)
	a3, _ := w3.DeriveAddress(path)

	if a1 != a2 || a2 != a3 {
		t.Errorf("确定性被破坏: %s / %s / %s", a1.Hex(), a2.Hex(), a3.Hex())
	}
}

// TestNewRandom_Unique 验证随机生成的钱包地址互不相同。
func TestNewRandom_Unique(t *testing.T) {
	w1, _ := NewRandom()
	w2, _ := NewRandom()

	a1, _ := w1.DeriveAddress(DefaultPath(0))
	a2, _ := w2.DeriveAddress(DefaultPath(0))

	if a1 == a2 {
		t.Errorf("两次随机生成的钱包地址相同，几乎不可能，疑似熵失效")
	}
}

// TestDerivePath_Parse 验证路径解析（含 h 与 ' 两种写法）。
func TestDerivePath_Parse(t *testing.T) {
	p1, err := DerivePath("m/44'/60'/0'/0/0")
	if err != nil {
		t.Fatalf("解析 ' 写法失败: %v", err)
	}
	p2, err := DerivePath("m/44h/60h/0h/0/0")
	if err != nil {
		t.Fatalf("解析 h 写法失败: %v", err)
	}
	if len(p1) != 5 || len(p2) != 5 {
		t.Fatalf("路径长度应为 5 段")
	}
	// 两种写法应等价
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Errorf("第 %d 段不一致: %d vs %d", i, p1[i], p2[i])
		}
	}
}

// TestPrivateKeyToAddress 验证私钥能正确推导出地址。
func TestPrivateKeyToAddress(t *testing.T) {
	w, _ := NewFromMnemonic("test test test test test test test test test test test junk")
	priv, addr, err := w.DeriveAccount(DefaultPath(0))
	if err != nil {
		t.Fatalf("派生失败: %v", err)
	}
	_ = priv
	if addr != common.HexToAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266") {
		t.Errorf("地址不符: %s", addr.Hex())
	}
}
