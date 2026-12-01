// Package wallet 实现 HD（分层确定性）钱包的核心功能。
//
// 本阶段（阶段 1）聚焦：助记词 → 种子 → 派生地址 的完整链路。
//
// ============================================================================
// Web3 知识点：什么是 HD 钱包（Hierarchical Deterministic Wallet）？
// ============================================================================
// 在理解代码前，先搞清楚一个本质问题：
//
//    "我怎么用一个秘密，管理成千上万个地址？"
//
// 早期的比特币钱包，每生成一个地址就随机生成一把私钥，然后要把这些私钥
// 一个个备份、管理。地址一多就灾难了。
//
// HD 钱包解决了这个问题：它引入一个"总秘密"（助记词 Mnemonic），
// 从这个总秘密出发，按固定的规则"确定性"地派生出一整棵"密钥树"。
// 只要你备份了助记词，就能在任意设备上重新还原出所有地址和私钥。
//
// 这个链条分两步（对应两个 BIP 标准）：
//
//  1. BIP39：助记词(Mnemonic) → 种子(Seed)
//     助记词是一串人类可读的英文单词（12/15/18/21/24 个），本质是
//     "随机熵"的另一种编码。用 PBKDF2 对"助记词+口令"做 2048 次哈希，
//     得到一个 512 bit 的种子。
//
//  2. BIP32/BIP44：种子(Seed) → 主密钥 → 派生路径 → 子账户
//     种子通过 HMAC-SHA512 生成"主密钥"，然后沿着一条"路径"（path）
//     逐层派生出子密钥。路径形如：m/44'/60'/0'/0/0
//
//     m          : 主密钥
//     44'        : 目的层，44 表示 BIP44 标准（多币种通用）
//     60'        : 币种层，60 是以太坊（比特币是 0）
//     0'         : 账户层，同一助记词下可以有多个独立账户
//     0          : 找零层（change），0=外部/收款地址，1=找零地址
//     0          : 地址索引，第 0 个地址、第 1 个地址……
//
//     带 ' 的表示"强化派生"（hardened），加强安全性，防止子密钥反推父密钥。
//
// 所以你在 Anvil 里看到的：
//   Mnemonic:  test test ... junk
//   Derivation path: m/44'/60'/0'/0/
//   对应 10 个账户，就是沿着这条路径，把最后一位索引从 0 取到 9。
//
// ============================================================================
// 重要安全提醒（贯穿整个项目）
// ============================================================================
// 助记词、种子、私钥都是"最高机密"，等同于你钱包的所有权。
// 本项目是学习用途，代码里会直接处理这些明文值，方便你观察每一步的中间结果。
// 但真实生产环境里，私钥必须加密存储（如 keystore、HSM、KMS），绝不能明文落库。
package wallet

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/tyler-smith/go-bip32"
	"github.com/tyler-smith/go-bip39"
)

// HDWallet 是一个从助记词派生出来的钱包，保存了种子和主密钥。
//
// 注意：这里刻意只保留"派生能力"，不直接把所有私钥算出来存着，
// 需要哪个账户就临时派生出哪个账户的私钥——这是 HD 钱包的典型用法。
type HDWallet struct {
	mnemonic  string        // 助记词原文（生产环境不应明文保存，这里为教学保留）
	seed      []byte        // BIP39 生成的 512bit 种子
	masterKey *bip32.Key    // BIP32 主密钥
}

// NewFromMnemonic 从一段助记词创建一个 HD 钱包。
//
// Web3 知识点：助记词 → 种子（BIP39）
// ---------------------------------------------------------------------------
// 这一步做三件事：
//  1. 校验助记词是否合法（检查校验和，防止你抄错单词）
//  2. 用 PBKDF2 算法，把 "助记词 + 可选口令(password)" 反复哈希 2048 次，
//     得到 64 字节（512bit）的种子
//  3. 用种子的前 32 字节，通过 HMAC-SHA512 生成 BIP32 主密钥
func NewFromMnemonic(mnemonic string) (*HDWallet, error) {
	if !bip39.IsMnemonicValid(mnemonic) {
		return nil, errors.New("助记词校验失败：单词组合不合法，请检查是否有拼写错误")
	}

	// 1. 助记词 → 种子（这里口令 password 传空串，表示不使用额外口令）
	seed := bip39.NewSeed(mnemonic, "")

	// 2. 种子 → 主密钥
	masterKey, err := bip32.NewMasterKey(seed)
	if err != nil {
		return nil, fmt.Errorf("生成主密钥失败: %w", err)
	}

	return &HDWallet{
		mnemonic:  mnemonic,
		seed:      seed,
		masterKey: masterKey,
	}, nil
}

// NewRandom 生成一套全新的随机助记词并创建钱包。
// 这是"创建新钱包"的入口。
func NewRandom() (*HDWallet, error) {
	// 生成 128bit 熵 → 对应 12 个助记词单词（128/32*3 = 12）
	entropy, err := bip39.NewEntropy(128)
	if err != nil {
		return nil, fmt.Errorf("生成随机熵失败: %w", err)
	}
	mnemonic, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return nil, fmt.Errorf("生成助记词失败: %w", err)
	}
	return NewFromMnemonic(mnemonic)
}

// Mnemonic 返回助记词（教学用；生产环境不要这样直接暴露）。
func (w *HDWallet) Mnemonic() string {
	return w.mnemonic
}

// DerivePath 解析一条派生路径字符串，如 "m/44'/60'/0'/0/0"。
//
// Web3 知识点：派生路径的两种写法
// ---------------------------------------------------------------------------
// 路径里带 ' 的段表示"强化派生"（hardened）。注意一个小坑：
// 有些库/场景用 ' (单引号)，有些用 h（如 m/44h/60h/0h/0/0），含义相同。
// go-ethereum 的 accounts.ParseDerivationPath 只认 '（单引号），不认 h，
// 所以这里先把 h 统一替换成 '，实现两种写法的兼容。
func DerivePath(path string) (accounts.DerivationPath, error) {
	// 兼容 h 写法：m/44h/60h/... → m/44'/60'/...
	path = strings.ReplaceAll(path, "h", "'")
	return accounts.ParseDerivationPath(path)
}

// DeriveAccount 按路径派生出指定账户，返回其私钥、公钥和地址。
//
// Web3 知识点：私钥 → 公钥 → 地址（单向推导）
// ---------------------------------------------------------------------------
//   私钥 (32字节随机数)
//     │  secp256k1 椭圆曲线乘法（单向，不可逆）
//     ▼
//   公钥 (64字节，未压缩)
//     │  Keccak-256 哈希后取最后 20 字节
//     ▼
//   地址 (20字节，即 0x 开头的 40 个十六进制字符)
//
// 关键：从私钥能唯一算出地址，但从地址绝对反推不出私钥。
// 这就是区块链账户体系的根基——"地址公开、私钥保密"。
func (w *HDWallet) DeriveAccount(path accounts.DerivationPath) (privKey *ecdsa.PrivateKey, address common.Address, err error) {
	// 从主密钥出发，沿路径逐层派生（每层都是一次 HMAC-SHA512）
	key := w.masterKey
	for _, n := range path {
		// n 的最高位（0x80000000）标记是否为强化派生
		key, err = key.NewChildKey(n)
		if err != nil {
			return nil, common.Address{}, fmt.Errorf("派生路径 %v 失败: %w", path, err)
		}
	}

	// 子密钥的 Key 字段就是 32 字节的私钥
	privKey, err = crypto.ToECDSA(key.Key)
	if err != nil {
		return nil, common.Address{}, fmt.Errorf("转换私钥失败: %w", err)
	}

	// 私钥 → 公钥 → 地址
	address = crypto.PubkeyToAddress(privKey.PublicKey)

	return privKey, address, nil
}

// DeriveAddress 按路径只派生地址（不暴露私钥），适合只读场景。
func (w *HDWallet) DeriveAddress(path accounts.DerivationPath) (common.Address, error) {
	_, addr, err := w.DeriveAccount(path)
	return addr, err
}

// DefaultPath 返回以太坊默认的第 index 个账户的派生路径。
// 即 m/44'/60'/0'/0/<index>
func DefaultPath(index uint32) accounts.DerivationPath {
	return accounts.DerivationPath{
		44 + 0x80000000, // purpose (BIP44)  — 强化
		60 + 0x80000000, // coin type (ETH)  — 强化
		0 + 0x80000000,  // account          — 强化
		0,               // change
		index,           // address index
	}
}

// PrivateKeyHex 返回私钥的十六进制字符串（教学用）。
func PrivateKeyHex(privKey *ecdsa.PrivateKey) string {
	return hexutil.Encode(crypto.FromECDSA(privKey))[2:]
}
