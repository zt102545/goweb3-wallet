// Package config 负责加载和管理应用配置。
//
// Web3 知识点：RPC 节点（Remote Procedure Call）
// ---------------------------------------------------------------------------
// 与以太坊交互，本质是向一个"节点"发起 JSON-RPC 请求。节点是运行了以太坊
// 客户端（如 geth、anvil、erigon）的服务器，它维护着完整的链上数据。
//
// 开发者通常不自己跑完整节点（需要下载几百 GB 数据），而是：
//  1. 本地开发 → 用 Anvil（一条命令起一个"假"链，自带测试账户和币）
//  2. 测试/生产 → 用 Infura / Alchemy 这类第三方节点服务，或自己搭节点
//
// 本项目的 RPC URL 默认指向本地 Anvil（http://127.0.0.1:8545）。
package config

// Config 应用的全局配置。
type Config struct {
	// RPCURL 以太坊节点的 JSON-RPC 地址。
	// Anvil 默认监听 8545 端口。
	RPCURL string

	// HTTPAddr 后端 API 服务监听的地址。
	HTTPAddr string
}

// Default 返回默认配置。
func Default() *Config {
	return &Config{
		RPCURL:   "http://127.0.0.1:8545", // Anvil 本地链默认地址
		HTTPAddr: ":8080",
	}
}
