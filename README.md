# gowe3-wallet

一个从零开始的 Web3 钱包后端学习项目，面向有 Go 后端经验、想转型 Web3 的工程师。

## 项目定位

以「钱包后端服务」为切入点，带你吃透 Web3 最核心的链下基本功：
密钥管理、签名、交易广播、nonce/gas 管理；后半段加入 Solidity 合约（ERC-20）
与 Go 交互，打通「合约 ↔ 后端」闭环。

## 技术栈

- **后端**：Go 1.22 + go-ethereum + Gin
- **前端**：React + Vite + TypeScript（阶段 5 引入）
- **合约**：Solidity + Foundry（阶段 5 引入）
- **链环境**：Anvil 本地链（开发期）→ Sepolia 测试网（进阶）

## 学习路线（分 7 阶段）

| 阶段 | 主题 | 状态 |
|---|---|---|
| 0 | 项目脚手架 + 连节点查区块号 | ✅ 完成 |
| 1 | HD 钱包：助记词 → 派生地址 | ✅ 完成 |
| 2 | 签名：私钥/地址/签名的密码学 | ✅ 完成 |
| 3 | 交易广播：构造/签名/发送转账 | ✅ 完成 |
| 4 | nonce + gas 管理（企业级精髓） | ✅ 完成 |
| 5 | ERC-20 合约（Solidity）部署 | ✅ 完成 |
| 6 | Go 调用合约 + React 前端整合 | ✅ 完成 |

每阶段的详细讲解见 `docs/` 目录。

## 快速开始

### 前置要求

- Go 1.22+
- Foundry（含 anvil、forge）：`curl -L https://foundry.paradigm.xyz | bash && foundryup`
- Node.js 18+（前端）

### 启动

```bash
# 终端 1：起本地链
anvil

# 终端 2：起后端
cd backend
go run ./cmd/server

# 终端 3：起前端（可选，需先 cd frontend && npm install）
cd frontend
npm run dev
```

验证：

```bash
curl http://localhost:8080/api/chain/info
```

浏览器打开 `http://localhost:5173` 即可在界面上部署合约、查余额、转账。

## 参考项目

- [walletarmy](https://github.com/tranvictor/walletarmy)：企业级钱包库，nonce/gas/重试/熔断的设计蓝本
- [01-wallet-basic](https://github.com/haikelei/01-wallet-basic)：Go+Gin 钱包应用，目录结构参照
