package api

import (
	"math/big"
)

// ============================================================================
// 单位转换工具
// ============================================================================
// Web3 知识点：wei 和 ETH 的换算
// ---------------------------------------------------------------------------
// wei 是以太坊的最小单位，1 ETH = 10^18 wei。
// 链上所有的金额（余额、转账额、gas 费）都用 wei 这个整数表示，
// 因为区块链不喜欢浮点数（浮点有精度问题，而账本必须精确到分毫不差）。
//
// 但人类习惯用 ETH 这个"元"的概念，所以对外接口收 ETH，对内转 wei。
// go-ethereum 提供了 params.Ether 常量（= 10^18），方便换算。

// weiToEther 把 wei 转成 ETH（返回带小数的 big.Float，仅供展示）。
func weiToEther(wei *big.Int) *big.Float {
	f := new(big.Float).SetInt(wei)
	// 除以 10^18
	divisor := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil))
	return new(big.Float).Quo(f, divisor)
}

// etherToWei 把 ETH（十进制字符串）转成 wei（*big.Int）。
//
// 为什么要用字符串而不是 float64 来传金额？
// ---------------------------------------------------------------------------
// 因为 float64 有精度问题（0.1 + 0.2 != 0.3），而金额必须精确。
// 所以金额一律用字符串表示（如 "1.5"），内部用 big.Float 解析成精确的
// 十进制数，再乘以 10^18 转成整数 wei。这样不会丢失精度。
func etherToWei(ethStr string) (*big.Int, error) {
	// 用 big.Float 精确解析十进制字符串
	f, _, err := big.ParseFloat(ethStr, 10, 256, big.ToNearestEven)
	if err != nil {
		return nil, err
	}

	// 乘以 10^18
	multiplier := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil))
	weiFloat := new(big.Float).Mul(f, multiplier)

	// 转成整数（截断小数，转账金额一般会精确到 wei）
	wei := new(big.Int)
	weiFloat.Int(wei)
	return wei, nil
}

// weiToGwei 把 wei 转成 gwei（字符串，用于展示 gas 价格）。
//
// Web3 知识点：gwei 是什么？
// ---------------------------------------------------------------------------
// gas 价格通常用 gwei 表示，因为 wei 太小（1 gwei = 10^9 wei）。
// 说"gas 是 20 gwei"，实际就是 20 × 10^9 wei。
// 人们说 gas 价格时习惯用 gwei，就像说"油价 8 块"而不是"800 分"。
func weiToGwei(wei *big.Int) string {
	// 除以 10^9
	divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(9), nil)
	gwei := new(big.Int).Div(wei, divisor)
	return gwei.String()
}

// tokenAmountToWei 把"个代币"（十进制字符串）转成带精度的最小单位整数。
//
// Web3 知识点：代币的 decimals（精度）
// ---------------------------------------------------------------------------
// ERC-20 代币和 ETH 一样，链上存的是整数（最小单位），用 decimals 决定
// "几个最小单位 = 1 个代币"。最常见是 decimals=18，即 1 代币 = 10^18 wei。
//
// 所以"转 1.5 个代币"在 decimals=18 时，实际链上数字是 1.5 × 10^18。
// 这个函数就是做这个换算的。
func tokenAmountToWei(amountStr string, decimals uint8) (*big.Int, error) {
	f, _, err := big.ParseFloat(amountStr, 10, 256, big.ToNearestEven)
	if err != nil {
		return nil, err
	}

	multiplier := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))
	weiFloat := new(big.Float).Mul(f, multiplier)

	wei := new(big.Int)
	weiFloat.Int(wei)
	return wei, nil
}
