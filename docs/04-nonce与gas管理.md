# 阶段 4：nonce + gas 管理（企业级钱包的精髓）

> 目标：解决"并发发交易"和"费用策略"两大生产级难题。
> 这是最能体现你「高级后端工程师」价值的部分。

---

## 一、两大难题

阶段 3 的转账有个隐患：**每次发交易都实时查链上 nonce，且没有并发保护**。
当同一账户快速并发发多笔交易时，会出现两个问题：

1. **nonce 冲突**：两笔交易查到同一个 nonce，其中一笔会被拒
2. **费用写死**：gas 价格硬编码，网络拥堵时要么打不上，要么多花钱

阶段 4 就解决这两个问题。

## 二、nonce 的并发竞态问题

### 问题场景

```
时刻 t0：查 nonce 得 5，准备发交易 A（用 nonce=5）
时刻 t1：查 nonce 得 5（A 还没上链，节点还没更新），准备发交易 B（也用 nonce=5）
结果：两笔交易 nonce 都是 5，冲突！
```

### 后果

- 同一个 nonce 只能被一笔交易用，另一笔被拒（replacement underpriced）
- nonce 不连续会卡住后面的交易（节点等缺失的 nonce 先出现）

### 解决方案：本地计数器 + 互斥锁

`NonceManager`（`internal/wallet/nonce.go`）：

- 启动时查一次链上 nonce 作为起点
- 之后用**本地原子计数器**递增分配，加锁保证并发安全
- 提供 `Resync` 在交易失败时重新同步链上真实值

这跟你熟悉的"数据库自增主键""分布式发号器"是同一套思维。

## 三、EIP-1559 费用模型（升级 legacy）

### legacy 的问题

单一 `GasPrice` 既要管"给矿工的小费"，又要管"能接受的价格上限"，很粗糙。

### EIP-1559 拆成三个值

| 字段 | 含义 |
|---|---|
| BaseFee | 基础费，网络动态调节，会被**销毁** |
| MaxPriorityFeePerGas | 优先费（小费），给矿工，越高越快打包 |
| MaxFeePerGas | 你愿意付的**最高价**（上限） |

实际每单位 gas 费用 = BaseFee + PriorityFee（但不超过 MaxFeePerGas）。

好处：你只需设"最多付多少"和"给多少小费"，BaseFee 由协议自动调节，
网络拥堵时也能保证最终被打包。

### 代码变化

```go
// 阶段 3：legacy
tx := types.NewTransaction(nonce, to, value, gasLimit, gasPrice, nil)
signer := types.NewEIP155Signer(chainID)

// 阶段 4：EIP-1559 动态费用
tx := types.NewTx(&types.DynamicFeeTx{
    Nonce:     nonce,
    To:        &to,
    Value:     value,
    Gas:       gasLimit,
    GasFeeCap: maxFeePerGas,         // MaxFeePerGas
    GasTipCap: maxPriorityFeePerGas, // MaxPriorityFeePerGas
})
signer := types.NewLondonSigner(chainID)
```

## 四、gas 动态估算

不再写死 gas，而是实时查节点建议：

```go
tip, _ := client.SuggestGasTipCap(ctx)   // 节点建议的小费（eth_maxPriorityFeePerGas）
price, _ := client.SuggestGasPrice(ctx)  // legacy 建议价（eth_gasPrice）
baseFee, _ := client.HeaderByNumber(...) // 当前区块 baseFee
```

生产环境发交易：拿这些建议值构造 EIP-1559 交易，不用手动填。

## 五、代码实现清单

| 文件 | 内容 |
|---|---|
| `wallet/nonce.go` | NonceManager：并发安全的 nonce 分配 + Resync |
| `wallet/gas.go` | GasManager：gas 费用查询、估算 |
| `wallet/transaction.go` | 升级：EIP-1559 交易 + nonce 管理器集成 + 自动 gas |
| `chain/client.go` | 新增 SuggestGasPrice/TipCap、HeaderByNumber |
| `api/server.go` | 新增 `/api/chain/gas` 接口 |
| `wallet/nonce_test.go` | 并发 nonce 测试（100 goroutine × 100 次无重复） |

## 六、API 调用说明

### 1. 查询建议的 gas 费用

```bash
curl -X GET "http://localhost:8080/api/chain/gas"
```

返回：

```json
{
  "max_priority_fee_per_gas_wei": "1000000000",
  "max_priority_fee_per_gas_gwei": "1",
  "base_fee_gwei": "0",
  "legacy_gas_price_gwei": "1"
}
```

### 2. 发起 EIP-1559 转账（自动 gas，不用手动填费用）

```bash
curl -X POST http://localhost:8080/api/wallet/transfer \
  -H "Content-Type: application/json" \
  -d '{"mnemonic":"test test test test test test test test test test test junk","index":0,"to":"0x70997970C51812dc3A010C7d01b50e0d17dc79C8","amount_eth":"0.5"}'
```

返回：

```json
{
  "from": "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266",
  "to": "0x70997970C51812dc3A010C7d01b50e0d17dc79C8",
  "amount_eth": "0.5",
  "tx_hash": "0x0fad17af...",
  "status": 1,
  "gas_used": 21000
}
```

和阶段 3 的转账接口用法完全一样，但底层已经升级成 EIP-1559 + 自动 gas。

## 七、阶段 4 小结

| 你学到了什么 | 对应 |
|---|---|
| nonce 并发竞态问题 | 本文 + `nonce.go` |
| 本地计数器 + 锁的并发安全方案 | `nonce.go` |
| EIP-1559 费用模型（BaseFee/MaxFee/PriorityFee） | 本文 + `transaction.go` |
| gas 动态估算 | `gas.go` + `chain/client.go` |
| 并发 nonce 无重复的验证 | `nonce_test.go` |

下一阶段（阶段 5）：**ERC-20 合约（Solidity）** —— 你的 Solidity 派上用场了，写一个代币合约并部署。
