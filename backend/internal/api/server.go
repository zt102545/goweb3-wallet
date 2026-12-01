// Package api 提供 HTTP API 层。
//
// 阶段 0 提供健康检查/链信息接口；阶段 1 增加钱包派生接口。
package api

import (
	"net/http"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/gin-gonic/gin"

	"gowe3-wallet/internal/chain"
	"gowe3-wallet/internal/wallet"
)

// Server 持有所有依赖，供各个 handler 使用。
type Server struct {
	chain *chain.Client
}

// NewServer 构造一个 API Server。
func NewServer(c *chain.Client) *Server {
	return &Server{chain: c}
}

// Router 注册所有路由并返回 gin 引擎。
func (s *Server) Router() *gin.Engine {
	r := gin.Default()

	// 健康检查：确认后端服务本身活着。
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// 链信息：这一步才是真正的"连节点"，会向 Anvil 发起 RPC 请求。
	r.GET("/api/chain/info", s.chainInfo)

	// 阶段 1：钱包派生相关接口
	r.POST("/api/wallet/generate", s.generateWallet)   // 生成新钱包（新助记词）
	r.POST("/api/wallet/derive", s.deriveFromMnemonic) // 从助记词派生地址

	// 阶段 2：签名相关接口
	r.POST("/api/wallet/sign", s.signMessage)     // 用助记词派生的私钥签名
	r.POST("/api/wallet/verify", s.verifyMessage) // 验签

	// 阶段 3：交易广播相关接口
	r.GET("/api/chain/balance", s.balance)     // 查余额
	r.POST("/api/wallet/transfer", s.transfer) // 发起 ETH 转账

	// 阶段 4：gas 费用查询接口
	r.GET("/api/chain/gas", s.gasInfo) // 查建议的 gas 费用

	return r
}

// chainInfo 查询链 ID 和最新区块号，验证节点连接是否成功。
func (s *Server) chainInfo(c *gin.Context) {
	ctx := c.Request.Context()

	// 查询链 ID
	chainID, err := s.chain.ChainID(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询链ID失败: " + err.Error()})
		return
	}

	// 查询最新区块号
	blockNum, err := s.chain.BlockNumber(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询区块号失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"chain_id":  chainID.String(),
		"block_num": blockNum.String(),
		"connected": true,
	})
}

// generateWallet 生成一套全新的助记词，并返回第 0 个账户的地址。
//
// Web3 知识点：创建钱包 = 生成助记词（本质上就是生成 128bit 随机熵）。
// 助记词是钱包的"根"，有了它就能派生出所有账户。
func (s *Server) generateWallet(c *gin.Context) {
	w, err := wallet.NewRandom()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成钱包失败: " + err.Error()})
		return
	}

	// 派生第 0 个账户，让用户立刻看到"助记词对应的第一个地址"长什么样
	addr, err := w.DeriveAddress(wallet.DefaultPath(0))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "派生地址失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mnemonic":  w.Mnemonic(),
		"address_0": addr.Hex(),
		"path_0":    "m/44'/60'/0'/0/0",
	})
}

// deriveRequest 派生接口的请求体。
type deriveRequest struct {
	Mnemonic string `json:"mnemonic" binding:"required"` // 助记词
	Index    uint32 `json:"index"`                       // 账户索引，默认 0
}

// deriveFromMnemonic 从用户提供的助记词派生指定索引的账户地址。
// 用于验证"同一助记词永远得到同一地址"这一确定性特性。
func (s *Server) deriveFromMnemonic(c *gin.Context) {
	var req deriveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	w, err := wallet.NewFromMnemonic(req.Mnemonic)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	addr, err := w.DeriveAddress(wallet.DefaultPath(req.Index))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "派生地址失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"mnemonic": req.Mnemonic,
		"index":    req.Index,
		"address":  addr.Hex(),
	})
}

// signRequest 签名接口的请求体。
type signRequest struct {
	Mnemonic string `json:"mnemonic" binding:"required"` // 助记词
	Index    uint32 `json:"index"`                       // 账户索引，默认 0
	Message  string `json:"message" binding:"required"`  // 要签名的消息
}

// signMessage 用「助记词派生的私钥」对消息签名，返回签名 + 签名者地址。
// 让你直观看到：私钥怎么对消息产生签名。
func (s *Server) signMessage(c *gin.Context) {
	var req signRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	w, err := wallet.NewFromMnemonic(req.Mnemonic)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 派生出私钥（注意：这里派生的是完整私钥，不只是地址）
	priv, addr, err := w.DeriveAccount(wallet.DefaultPath(req.Index))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "派生私钥失败: " + err.Error()})
		return
	}

	sig, err := wallet.SignMessageHex(priv, req.Message)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "签名失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"address":   addr.Hex(),
		"message":   req.Message,
		"signature": sig, // 0x 开头的 65 字节签名（r||s||v）
	})
}

// verifyRequest 验签接口的请求体。
type verifyRequest struct {
	Address   string `json:"address" binding:"required"`   // 声称的签名者地址
	Message   string `json:"message" binding:"required"`   // 原始消息
	Signature string `json:"signature" binding:"required"` // 签名（0x 开头）
}

// verifyMessage 从「消息+签名」恢复出地址，并和声称的地址比对。
// 让你直观看到：不需要私钥，就能验证签名是谁签的。
func (s *Server) verifyMessage(c *gin.Context) {
	var req verifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	// 解码签名（去掉 0x 前缀）
	sig, err := hexutil.Decode(req.Signature)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "签名格式错误: " + err.Error()})
		return
	}

	// 从消息+签名恢复地址
	recovered, err := wallet.RecoverAddressFromMessage([]byte(req.Message), sig)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "恢复地址失败: " + err.Error()})
		return
	}

	// 比对声称的地址和恢复出的地址
	valid := recovered.Hex() == req.Address

	c.JSON(http.StatusOK, gin.H{
		"claimed_address":   req.Address,
		"recovered_address": recovered.Hex(),
		"valid":             valid,
	})
}

// balance 查询某地址的 ETH 余额。
// GET /api/chain/balance?address=0x...
func (s *Server) balance(c *gin.Context) {
	addrStr := c.Query("address")
	if addrStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 address 参数"})
		return
	}

	addr := common.HexToAddress(addrStr)
	balance, err := s.chain.BalanceAt(c.Request.Context(), addr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询余额失败: " + err.Error()})
		return
	}

	// 同时返回 wei（原始值）和 ETH（换算后），方便你理解两种单位
	c.JSON(http.StatusOK, gin.H{
		"address":     addr.Hex(),
		"balance_wei": balance.String(),
		"balance_eth": weiToEther(balance).String(),
	})
}

// gasInfo 查询节点建议的 gas 费用（EIP-1559 模型）。
// GET /api/chain/gas
//
// Web3 知识点：这个接口让你直观看到"节点建议现在付多少 gas"。
// 发交易时，就是拿这些建议值去构造 EIP-1559 交易的。
func (s *Server) gasInfo(c *gin.Context) {
	ctx := c.Request.Context()

	// 建议的优先费（小费）
	tip, err := s.chain.SuggestGasTipCap(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询建议小费失败: " + err.Error()})
		return
	}

	// legacy 建议价格（对比用）
	legacyPrice, err := s.chain.SuggestGasPrice(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询建议价格失败: " + err.Error()})
		return
	}

	// 当前区块的 baseFee
	baseFee, err := s.chain.HeaderByNumber(ctx, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询 baseFee 失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"max_priority_fee_per_gas_wei":  tip.String(),           // 建议小费（wei）
		"max_priority_fee_per_gas_gwei": weiToGwei(tip),         // 换算成 gwei
		"base_fee_gwei":                 weiToGwei(baseFee),     // 当前基础费
		"legacy_gas_price_gwei":         weiToGwei(legacyPrice), // legacy 建议价（对比）
	})
}

// transferRequest 转账接口的请求体。
type transferRequest struct {
	Mnemonic  string `json:"mnemonic" binding:"required"`   // 付款方助记词
	Index     uint32 `json:"index"`                         // 付款方账户索引，默认 0
	To        string `json:"to" binding:"required"`         // 收款地址
	AmountEth string `json:"amount_eth" binding:"required"` // 转账金额（单位 ETH）
}

// transfer 发起一笔 ETH 转账：派生付款方私钥 → 构造交易 → 签名 → 广播 → 等回执。
// 这是钱包后端最核心的能力，把前面学到的派生、签名、链交互全部串起来。
func (s *Server) transfer(c *gin.Context) {
	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	// 1. 从助记词派生付款方私钥
	w, err := wallet.NewFromMnemonic(req.Mnemonic)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	priv, from, err := w.DeriveAccount(wallet.DefaultPath(req.Index))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "派生私钥失败: " + err.Error()})
		return
	}

	// 2. 解析金额：ETH → wei
	value, err := etherToWei(req.AmountEth)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "金额格式错误: " + err.Error()})
		return
	}

	// 3. 获取链 ID（签名时要用，EIP-155）
	ctx := c.Request.Context()
	chainID, err := s.chain.ChainID(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取链ID失败: " + err.Error()})
		return
	}

	// 4. 构造交易管理器并转账
	tm := wallet.NewTransactionManager(s.chain, chainID)
	to := common.HexToAddress(req.To)
	txHash, err := tm.TransferWithDefaults(ctx, priv, to, value)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 5. 等待交易上链，拿回执
	receipt, err := tm.WaitForReceipt(ctx, txHash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"from":       from.Hex(),
		"to":         to.Hex(),
		"amount_eth": req.AmountEth,
		"tx_hash":    txHash.Hex(),
		"status":     receipt.Status,  // 1=成功 0=失败
		"gas_used":   receipt.GasUsed, // 实际消耗的 gas
	})
}
