// 命令入口：启动钱包后端 HTTP 服务。
package main

import (
	"log"

	"gowe3-wallet/internal/api"
	"gowe3-wallet/internal/chain"
	"gowe3-wallet/internal/config"
)

func main() {
	cfg := config.Default()

	// 1. 连接以太坊节点（本地 Anvil）
	client, err := chain.Dial(cfg.RPCURL)
	if err != nil {
		log.Fatalf("连接节点失败（请确认 Anvil 已启动，命令：anvil）: %v", err)
	}
	defer client.Close()
	log.Printf("已连接到节点: %s", cfg.RPCURL)

	// 2. 启动 HTTP 服务
	srv := api.NewServer(client)
	log.Printf("HTTP 服务启动于 %s", cfg.HTTPAddr)
	if err := srv.Router().Run(cfg.HTTPAddr); err != nil {
		log.Fatalf("HTTP 服务启动失败: %v", err)
	}
}
