package api

import (
	"math/big"
	"testing"
)

// TestTokenAmountToWei 验证"个代币 → 最小单位"的换算逻辑。
// 这是阶段 6 代币转账的关键前置换算，精度不能错。
func TestTokenAmountToWei(t *testing.T) {
	cases := []struct {
		name     string
		amount   string
		decimals uint8
		want     string // 期望的 wei（十进制字符串）
	}{
		{"整数", "100", 18, "100000000000000000000"}, // 100 * 10^18
		{"小数", "1.5", 18, "1500000000000000000"},   // 1.5 * 10^18
		{"精度6", "10", 6, "10000000"},               // 10 * 10^6（如 USDC 精度6）
		{"零", "0", 18, "0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tokenAmountToWei(tc.amount, tc.decimals)
			if err != nil {
				t.Fatalf("tokenAmountToWei(%q, %d) 出错: %v", tc.amount, tc.decimals, err)
			}
			want := new(big.Int)
			want.SetString(tc.want, 10)
			if got.Cmp(want) != 0 {
				t.Errorf("tokenAmountToWei(%q, %d) = %s, 期望 %s", tc.amount, tc.decimals, got.String(), tc.want)
			}
		})
	}
}

// TestTokenAmountToWei_Invalid 验证非法输入返回错误。
func TestTokenAmountToWei_Invalid(t *testing.T) {
	if _, err := tokenAmountToWei("abc", 18); err == nil {
		t.Errorf("非法金额应该返回错误")
	}
}
