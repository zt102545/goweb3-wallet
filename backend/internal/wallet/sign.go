package wallet

import (
	"crypto/ecdsa"
	"errors"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

// ============================================================================
// 阶段 2：签名（Sign）
// ============================================================================
// 本阶段聚焦：用私钥对消息签名，以及如何从签名恢复出签名者的地址。
//
// Web3 知识点：签名解决了什么问题？
// ---------------------------------------------------------------------------
// 区块链是去中心化的，没有"中心服务器"帮你验证"这笔操作是不是本人做的"。
// 那怎么证明"这笔转账确实是地址 A 的主人发起的"？
//
// 答案就是「数字签名」：
//   1. 地址 A 的主人用【私钥】对交易内容算出【签名】
//   2. 把【交易 + 签名】广播出去
//   3. 任何节点都能用【签名 + 交易内容】反推出【地址 A】
//   4. 如果反推出的地址 == 声明的付款地址，就证明"签名确实是这个私钥产生的"
//
// 核心性质（务必记住）：
//   - 只有持有私钥的人，才能产生"能还原出对应地址"的签名（不可伪造）
//   - 任何人都能验证签名（公开可验）
//   - 签名绑定"消息内容"：消息变一个字节，签名就完全不同（防篡改）
//
// ============================================================================
// Web3 知识点：以太坊签名的密码学基础（ECDSA + secp256k1）
// ---------------------------------------------------------------------------
// 以太坊用的是 ECDSA（椭圆曲线数字签名算法），曲线是 secp256k1。
// 这个算法之前阶段 1 已经铺垫过：
//
//   私钥 (32字节随机数 d)
//     │  Q = d × G （椭圆曲线上的"乘法"，单向不可逆）
//     ▼
//   公钥 Q (曲线上一个点)
//     │  Keccak256(Q) 取后 20 字节
//     ▼
//   地址 (20字节)
//
// 签名时：
//   给定消息哈希 z 和私钥 d，随机选一个临时数 k，算出 (r, s, v) 三个值。
//   r、s 是椭圆曲线运算的结果，v 叫"恢复标识(recovery id)"，用来在验签时
//   唯一确定"公钥是曲线上哪一个点"（因为 r 可能对应两个候选点）。
//
// 验签时：
//   用 (r, s, v) + 消息哈希 z，反推出公钥 Q，再算出地址，和声明的地址比对。
//
// 所以以太坊的签名不是简单的"签名+验签"二元结果，而是"能从签名恢复地址"，
// 这就是 crypto.SigToPub / crypto.Ecrecover 干的事。

// SignMessage 用私钥对一个消息做签名，返回签名的十六进制字符串。
//
// 参数说明：
//   privKey  — 私钥（阶段 1 派生得到的）
//   message  — 要签名的原始内容（任意字符串）
//
// 返回值是 65 字节的签名（r || s || v），以太坊的"紧凑格式"。
//
// Web3 知识点：签名的两种格式，以及 v 的两套记法
// ---------------------------------------------------------------------------
// ECDSA 签名的原始输出是 (r, s) 两个 32 字节的数，共 64 字节。
// 但以太坊在此基础上多加了 1 个字节 v（恢复标识），所以总共 65 字节：
//
//   [ r (32字节) | s (32字节) | v (1字节) ]
//
// v 的作用：验签时从 r 能算出两个候选公钥，v 用来指明"是哪一个"。
//
// 特别注意 v 的"两套记法"（这是新手最常搞混的点）：
//   - crypto 包（本文件）内部：v = 0 或 1
//   - 以太坊链上/交易里存储：v = 27 或 28（在 0/1 基础上 +27 的历史偏移）
//   两者含义相同，只是差了 27。跨场景对接时务必确认用的是哪套。
func SignMessage(privKey *ecdsa.PrivateKey, message []byte) ([]byte, error) {
	// 1. 对消息做 Keccak-256 哈希。签名的对象是"消息的哈希"，不是原文。
	//    这样做有两个好处：固定长度(32字节)、单向不可逆。
	hash := crypto.Keccak256(message)

	// 2. 用私钥对哈希签名，得到 (r, s, v)
	sig, err := crypto.Sign(hash, privKey)
	if err != nil {
		return nil, err
	}
	return sig, nil
}

// SignMessageHex 是 SignMessage 的便捷封装，直接返回十六进制字符串。
func SignMessageHex(privKey *ecdsa.PrivateKey, message string) (string, error) {
	sig, err := SignMessage(privKey, []byte(message))
	if err != nil {
		return "", err
	}
	return hexutil.Encode(sig), nil
}

// RecoverAddressFromMessage 从"消息 + 签名"恢复出签名者的地址。
//
// 这是以太坊签名最有意思的特性：你不需要知道私钥，只要拿到签名和消息，
// 就能反推出"是谁签的"（即哪个地址）。
//
// Web3 知识点：验签的本质
// ---------------------------------------------------------------------------
//   crypto.Ecrecover(hash, sig)  → 恢复出公钥
//   crypto.Keccak256(pubkey)     → 算出地址
//
// 整个流程：
//   消息 → Keccak256 哈希 → 配合签名恢复公钥 → 算出地址
//
// 如果恢复出的地址 == 你期望的地址，说明"这个签名确实是用该地址的私钥签的"。
func RecoverAddressFromMessage(message []byte, sig []byte) (common.Address, error) {
	if len(sig) != 65 {
		return common.Address{}, errors.New("签名长度必须为 65 字节 (r||s||v)")
	}

	hash := crypto.Keccak256(message)

	// 关于 v（恢复标识）的一个容易踩的坑：
	//
	//   crypto.Sign 返回的 v 是 0 或 1（compact 格式）
	//   crypto.Ecrecover 期望的 v 也恰好是 0 或 1
	//
	// 所以这里【不需要】做任何偏移，直接传即可。
	// 注意区分：以太坊"链上/交易签名"里存储的 v 是 27/28（历史遗留偏移），
	// 但 go-ethereum 的 crypto 包内部用的是 0/1，两者不要混。
	pubKey, err := crypto.Ecrecover(hash, sig)
	if err != nil {
		return common.Address{}, err
	}

	// 恢复出的公钥是 64 字节（未压缩），去掉首字节的 0x04 前缀
	ecdsaPub, err := crypto.UnmarshalPubkey(pubKey)
	if err != nil {
		return common.Address{}, err
	}

	return crypto.PubkeyToAddress(*ecdsaPub), nil
}

// VerifyMessage 验证：某地址是否确实对某消息做了某签名。
// 这是最常用的"验签"封装，返回 true/false。
func VerifyMessage(address common.Address, message []byte, sig []byte) bool {
	recovered, err := RecoverAddressFromMessage(message, sig)
	if err != nil {
		return false
	}
	return recovered == address
}
