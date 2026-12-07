// SPDX-License-Identifier: MIT
// =============================================================================
// MyToken.sol —— 手写 ERC-20 代币合约（教学版）
//
// 为什么手写而不是 import OpenZeppelin？
//   生产环境强烈建议直接用 OpenZeppelin 的 ERC20（经过审计、久经考验）。
//   但作为学习项目，手写一遍能让你彻底理解 ERC-20 的每个字段、每个函数、
//   每个事件的底层逻辑。等你吃透了，再回头用 OZ 你会觉得"原来如此"。
//
// SPDX-License-Identifier 是 Solidity 编译器的许可证声明，必须放在第一行，
// 否则编译器会报警告。
// =============================================================================
pragma solidity ^0.8.20;

// =============================================================================
// 【Web3 知识点】ERC-20 是什么？
// -----------------------------------------------------------------------------
// ERC-20 是以太坊上最著名的"代币标准"（Token Standard）。
// "标准" = 一套约定好的函数接口 + 事件 + 行为规范。
//
// 好处：只要你的合约实现了这套标准接口，所有的钱包、交易所、DEX 都能
// 自动识别并操作你的代币，无需为每个代币单独适配。
//
// ERC-20 规定必须实现以下 6 个函数 + 2 个事件：
//   函数：totalSupply / balanceOf / transfer / allowance / approve / transferFrom
//   事件：Transfer / Approval
//
// 注意：ERC-20 标准本身并没有规定"合约里怎么存余额"，只规定了"外部怎么调用"。
// 所以同样一个 ERC-20 代币，内部实现可以千差万别。
// =============================================================================

// IERC20 —— 标准接口定义（只声明函数签名，不写实现）
// 接口的作用：让"实现合约"和"调用方"解耦。调用方只需要知道接口，不用关心实现。
interface IERC20 {
    // 返回代币的总供应量
    function totalSupply() external view returns (uint256);

    // 返回某地址的余额
    function balanceOf(address account) external view returns (uint256);

    // 转账：调用者转 amount 个代币给 to，返回是否成功
    function transfer(address to, uint256 amount) external returns (bool);

    // 查询 owner 授权给 spender 的额度（"零花钱"还剩多少）
    function allowance(address owner, address spender) external view returns (uint256);

    // 授权：owner 允许 spender 最多动用 amount 个代币
    function approve(address spender, uint256 amount) external returns (bool);

    // 代转账：从 from 转 amount 给 to，要求调用者被 from 授权过
    function transferFrom(address from, address to, uint256 amount) external returns (bool);

    // 事件：任何一笔转账（含 mint/burn）都会 emit
    event Transfer(address indexed from, address indexed to, uint256 value);

    // 事件：任何一次授权变更都会 emit
    event Approval(address indexed owner, address indexed spender, uint256 value);
}

// =============================================================================
// 【Web3 知识点】Solidity 基础语法速览（配合本合约一起理解）
// -----------------------------------------------------------------------------
//   uint256     —— 无符号 256 位整数（0 ~ 2^256-1），代币数量的默认类型
//   address     —— 20 字节的地址类型
//   mapping     —— 哈希表（类似 Go 的 map[address]uint256）
//   event       —— 日志，写入链上可被链下监听到（阶段 6 会讲到监听）
//   msg.sender  —— 全局变量，当前这笔交易的发起者地址
//   require     —— 断言，条件不满足就回滚整笔交易（revert）
//   external/view/pure —— 函数可见性和修饰符（见各函数注释）
// =============================================================================
contract MyToken is IERC20 {
    // -------------------------------------------------------------------------
    // 状态变量（State Variables）—— 永久存储在链上的数据
    // 链上存储非常昂贵，所以状态变量能省则省。
    // -------------------------------------------------------------------------

    string public name;     // 代币名称，如 "My Token"
    string public symbol;   // 代币符号，如 "MTK"
    uint8  public decimals; // 精度（小数位数），标准是 18

    uint256 private _totalSupply; // 总供应量（私有，通过 totalSupply() 读取）

    // 余额表：地址 -> 余额
    // 【知识点】mapping 的默认值：没存过的 key 会返回类型的零值（这里是 0），
    // 所以不需要像 Go 那样"判断 key 是否存在"。
    mapping(address => uint256) private _balances;

    // 授权表：owner -> (spender -> 额度)
    // 这是一个"嵌套 mapping"，用于实现"授权他人代花"机制。
    mapping(address => mapping(address => uint256)) private _allowances;

    // -------------------------------------------------------------------------
    // 【Web3 知识点】constructor —— 构造函数
    // 只在合约"部署上链"时执行一次，之后永远不能再调用。
    // 所以它适合做"一次性初始化"，比如设定代币名称、给部署者发初始代币。
    // -------------------------------------------------------------------------
    constructor(string memory name_, string memory symbol_, uint8 decimals_, uint256 initialSupply_) {
        name = name_;
        symbol = symbol_;
        decimals = decimals_;

        // 铸造（mint）初始代币：把 initialSupply 全部发给部署者（msg.sender）
        // 【知识点】"代币总量"通常用最小单位表示，配合 decimals 做小数换算。
        // 例如 decimals=18，initialSupply=100 * 10^18，就表示"100 个代币"。
        _mint(msg.sender, initialSupply_);
    }

    // -------------------------------------------------------------------------
    // 只读函数（view 函数）—— 不修改状态，不消耗 gas（链下调用时）
    // -------------------------------------------------------------------------

    function totalSupply() public view override returns (uint256) {
        return _totalSupply;
    }

    function balanceOf(address account) public view override returns (uint256) {
        return _balances[account];
    }

    function allowance(address owner, address spender) public view override returns (uint256) {
        return _allowances[owner][spender];
    }

    // -------------------------------------------------------------------------
    // 转账函数（会修改状态，消耗 gas）
    // -------------------------------------------------------------------------

    // transfer：调用者把自己的代币转给别人
    function transfer(address to, uint256 amount) public override returns (bool) {
        // 从 msg.sender（调用者）转给 to
        _transfer(msg.sender, to, amount);
        return true;
    }

    // approve：调用者授权 spender 最多动用 amount 个自己的代币
    // 【知识点】approve 有两个经典安全坑，见阶段 6 文档：
    //   1. 先 approve 后改额度，存在"竞态攻击"（应先用 0 覆盖再设新值）
    //   2. 无限授权（approve 最大值）会让第三方可无限动用你的币
    function approve(address spender, uint256 amount) public override returns (bool) {
        _approve(msg.sender, spender, amount);
        return true;
    }

    // transferFrom：被授权方（spender）从 owner 账上划走 amount 给 to
    // 典型场景：DEX 用你的币换别的币时，就是走这个函数。
    function transferFrom(address from, address to, uint256 amount) public override returns (bool) {
        // 先查授权额度是否够
        uint256 allowed = _allowances[from][msg.sender];
        require(allowed >= amount, "MyToken: allowance insufficient");

        // 划账（会扣减 from 的余额、增加 to 的余额）
        _transfer(from, to, amount);

        // 扣减授权额度（允许用多少，划走多少就减多少）
        // 注意：如果之前是"无限授权"，这里不做扣减（保持无限）
        if (allowed != type(uint256).max) {
            _approve(from, msg.sender, allowed - amount);
        }
        return true;
    }

    // -------------------------------------------------------------------------
    // 内部函数（internal）—— 只在合约内部复用，外部调不到
    // 用下划线开头命名（如 _transfer）是 Solidity 社区的约定俗成。
    // -------------------------------------------------------------------------

    // 核心转账逻辑（transfer 和 transferFrom 都复用这里）
    function _transfer(address from, address to, uint256 amount) internal {
        // 【知识点】require 做前置校验，不满足就回滚整笔交易
        require(from != address(0), "MyToken: transfer from zero address");
        require(to != address(0), "MyToken: transfer to zero address");

        uint256 fromBalance = _balances[from];
        require(fromBalance >= amount, "MyToken: balance insufficient");

        // 因为上面已经 require 过，这里直接做减法不会下溢（underflow）。
        // 【知识点】Solidity 0.8+ 默认开启"溢出检查"，算术溢出会自动 revert，
        // 所以 0.8 之后不需要再用 SafeMath 库了。
        _balances[from] = fromBalance - amount;
        _balances[to] += amount;

        // emit 事件，让链下能监听到这笔转账
        emit Transfer(from, to, amount);
    }

    // 授权逻辑（approve 内部复用）
    function _approve(address owner, address spender, uint256 amount) internal {
        require(owner != address(0), "MyToken: approve from zero address");
        require(spender != address(0), "MyToken: approve to zero address");
        _allowances[owner][spender] = amount;
        emit Approval(owner, spender, amount);
    }

    // 铸造新代币（mint）—— 增加总供应量，并把新增部分发给 account
    // 本合约里只在 constructor 用了它；若想支持后续增发，可加一个 public 的
    // mint 函数（但那会引入"谁能增发"的权限问题，这里先不展开）。
    function _mint(address account, uint256 amount) internal {
        require(account != address(0), "MyToken: mint to zero address");
        _totalSupply += amount;
        _balances[account] += amount;
        // 【知识点】mint 也 emit Transfer，但 from 是零地址（0x0），
        // 这样链下监听器能用"from==0x0"来识别这是"凭空造币"而非普通转账。
        emit Transfer(address(0), account, amount);
    }

    // 销毁代币（burn）—— 减少总供应量
    function _burn(address account, uint256 amount) internal {
        require(account != address(0), "MyToken: burn from zero address");
        uint256 accountBalance = _balances[account];
        require(accountBalance >= amount, "MyToken: burn amount exceeds balance");
        _balances[account] = accountBalance - amount;
        _totalSupply -= amount;
        // 同理，burn 时 to 是零地址
        emit Transfer(account, address(0), amount);
    }
}
