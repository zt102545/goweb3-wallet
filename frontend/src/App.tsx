import { useState } from 'react'

// 后端 API 地址（默认本地 8080）
const API_BASE = 'http://localhost:8080'

// 后端接口返回的类型定义
interface TokenInfo {
  name: string
  symbol: string
  decimals: number
  total_supply_wei: string
}

interface BalanceResp {
  address: string
  balance_wei: string
}

interface TransferResp {
  to: string
  amount: string
  tx_hash: string
}

// 把 wei 转成"个代币"（除以 10^decimals）
function weiToToken(wei: string, decimals: number): string {
  const w = BigInt(wei)
  const d = BigInt(10) ** BigInt(decimals)
  const int = w / d
  const frac = w % d
  if (frac === BigInt(0)) return int.toString()
  // 保留最多 4 位小数
  const fracStr = frac.toString().padStart(decimals, '0').slice(0, 4).replace(/0+$/, '')
  return fracStr ? `${int}.${fracStr}` : int.toString()
}

function App() {
  // 部署表单状态
  const [name, setName] = useState('My Token')
  const [symbol, setSymbol] = useState('MTK')
  const [initialSupply, setInitialSupply] = useState('100')
  const [deployKey, setDeployKey] = useState(
    '0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80'
  )

  // 代币信息状态
  const [tokenInfo, setTokenInfo] = useState<TokenInfo | null>(null)
  const [contractAddr, setContractAddr] = useState('')

  // 余额查询状态
  const [balanceAddr, setBalanceAddr] = useState('0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266')
  const [balance, setBalance] = useState('')

  // 转账状态
  const [transferTo, setTransferTo] = useState('0x70997970C51812dc3A010C7d01b50e0d17dc79C8')
  const [transferAmount, setTransferAmount] = useState('10')
  const [transferKey, setTransferKey] = useState(
    '0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80'
  )

  // 通用状态
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState('')

  // 部署合约
  async function handleDeploy() {
    setLoading(true)
    setError('')
    setResult('')
    try {
      const resp = await fetch(`${API_BASE}/api/token/deploy`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name,
          symbol,
          decimals: 18,
          initial_supply: initialSupply,
          private_key: deployKey,
        }),
      })
      const data = await resp.json()
      if (!resp.ok) throw new Error(data.error || '部署失败')
      setContractAddr(data.contract_address)
      setResult(`✅ 合约部署成功！地址：${data.contract_address}`)
    } catch (e: any) {
      setError(e.message || String(e))
    } finally {
      setLoading(false)
    }
  }

  // 查代币信息
  async function handleInfo() {
    setLoading(true)
    setError('')
    try {
      const resp = await fetch(`${API_BASE}/api/token/info`)
      const data = await resp.json()
      if (!resp.ok) throw new Error(data.error || '查询失败')
      setTokenInfo(data)
      setResult(`代币信息：${data.name} (${data.symbol})，总供应 ${weiToToken(data.total_supply_wei, data.decimals)} 个`)
    } catch (e: any) {
      setError(e.message || String(e))
    } finally {
      setLoading(false)
    }
  }

  // 查余额
  async function handleBalance() {
    setLoading(true)
    setError('')
    setResult('')
    try {
      const resp = await fetch(`${API_BASE}/api/token/balance?address=${balanceAddr}`)
      const data: BalanceResp = await resp.json()
      if (!resp.ok) throw new Error((data as any).error || '查询失败')
      const decimals = tokenInfo?.decimals ?? 18
      setBalance(weiToToken(data.balance_wei, decimals))
      setResult(`地址 ${data.address} 的余额：${weiToToken(data.balance_wei, decimals)} 个代币`)
    } catch (e: any) {
      setError(e.message || String(e))
    } finally {
      setLoading(false)
    }
  }

  // 代币转账
  async function handleTransfer() {
    setLoading(true)
    setError('')
    setResult('')
    try {
      const resp = await fetch(`${API_BASE}/api/token/transfer`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          private_key: transferKey,
          to: transferTo,
          amount: transferAmount,
        }),
      })
      const data: TransferResp = await resp.json()
      if (!resp.ok) throw new Error((data as any).error || '转账失败')
      setResult(`✅ 转账成功！${data.amount} 个代币 → ${data.to}，交易哈希：${data.tx_hash}`)
    } catch (e: any) {
      setError(e.message || String(e))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="app">
      <header className="header">
        <h1>🪙 Web3 钱包 + 代币 Demo</h1>
        <p className="subtitle">Go 后端 + ERC-20 合约 + React 前端（本地 Anvil 链）</p>
      </header>

      {(error || result) && (
        <div className={`status ${error ? 'status-error' : 'status-ok'}`}>
          {error || result}
        </div>
      )}

      <div className="cards">
        <section className="card">
          <h2>1. 部署 ERC-20 代币合约</h2>
          <label>代币名称</label>
          <input value={name} onChange={(e) => setName(e.target.value)} />
          <label>代币符号</label>
          <input value={symbol} onChange={(e) => setSymbol(e.target.value)} />
          <label>初始供应量（个）</label>
          <input value={initialSupply} onChange={(e) => setInitialSupply(e.target.value)} />
          <label>部署者私钥</label>
          <input value={deployKey} onChange={(e) => setDeployKey(e.target.value)} className="mono" />
          <button onClick={handleDeploy} disabled={loading}>
            {loading ? '处理中...' : '部署合约'}
          </button>
          {contractAddr && <p className="hint">合约地址：{contractAddr}</p>}
        </section>

        <section className="card">
          <h2>2. 查询代币余额</h2>
          <button onClick={handleInfo} disabled={loading} className="ghost">
            刷新代币信息
          </button>
          {tokenInfo && (
            <p className="hint">
              {tokenInfo.name} ({tokenInfo.symbol}) · 总供应 {weiToToken(tokenInfo.total_supply_wei, tokenInfo.decimals)} 个
            </p>
          )}
          <label>地址</label>
          <input value={balanceAddr} onChange={(e) => setBalanceAddr(e.target.value)} className="mono" />
          <button onClick={handleBalance} disabled={loading}>
            查余额
          </button>
          {balance !== '' && <p className="hint">余额：{balance} 个代币</p>}
        </section>

        <section className="card">
          <h2>3. 代币转账</h2>
          <label>收款地址</label>
          <input value={transferTo} onChange={(e) => setTransferTo(e.target.value)} className="mono" />
          <label>金额（个代币）</label>
          <input value={transferAmount} onChange={(e) => setTransferAmount(e.target.value)} />
          <label>付款方私钥</label>
          <input value={transferKey} onChange={(e) => setTransferKey(e.target.value)} className="mono" />
          <button onClick={handleTransfer} disabled={loading}>
            发起转账
          </button>
        </section>
      </div>

      <footer className="footer">
        <p>
          提示：请确保 Anvil 本地链（<code>anvil</code>）和 Go 后端（<code>cd backend && go run ./cmd/server</code>）都已启动。
        </p>
      </footer>
    </div>
  )
}

export default App
