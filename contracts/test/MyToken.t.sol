// SPDX-License-Identifier: MIT
// MyToken.t.sol —— 合约单元测试（用 Foundry 的 Solidity 测试框架）
//
// 【Web3 知识点】Foundry 的测试是"用 Solidity 写测试"，
// 对比后端 Go 的 _test.go，思路完全一样，只是语言换成了 Solidity。
// 测试函数以 test 开头，断言用 assertEq 等（来自 forge-std 库）。
pragma solidity ^0.8.20;

import {Test, console} from "forge-std/Test.sol";
import {MyToken, IERC20} from "../src/MyToken.sol";

contract MyTokenTest is Test {
    MyToken public token;

    // 部署者（初始持币者）
    address public owner;
    // 两个普通用户
    address public alice;
    address public bob;

    // 初始供应量：100 个代币，decimals=18，即 100 * 10^18 wei
    uint256 public constant INITIAL_SUPPLY = 100 * 10**18;

    // -------------------------------------------------------------------------
    // setUp —— 每个测试运行前都会执行一次（类似 Go 测试的初始化）
    // 【知识点】Foundry 的测试环境本身就是一个"临时 EVM"，
    // 每个测试函数都在一个全新的链上状态里运行，互不干扰。
    // -------------------------------------------------------------------------
    function setUp() public {
        owner = address(this);          // 合约部署者
        alice = address(0x1111);        // 造两个假地址
        bob = address(0x2222);

        // 部署合约，初始供应 100 个代币全给 owner
        token = new MyToken("My Token", "MTK", 18, INITIAL_SUPPLY);
    }

    // 测试 1：部署后初始状态正确
    function test_InitialState() public {
        assertEq(token.name(), "My Token", "name mismatch");
        assertEq(token.symbol(), "MTK", "symbol mismatch");
        assertEq(token.decimals(), 18, "decimals mismatch");
        assertEq(token.totalSupply(), INITIAL_SUPPLY, "totalSupply mismatch");
        assertEq(token.balanceOf(owner), INITIAL_SUPPLY, "owner balance mismatch");
    }

    // 测试 2：普通转账
    function test_Transfer() public {
        uint256 amount = 10 * 10**18; // 转 10 个代币

        // 期望：转账成功，且 emit 了 Transfer 事件
        // 【知识点】vm.expectEmit 用于断言"下一个调用会 emit 指定事件"。
        // 这里直接引用 IERC20 接口里定义的 Transfer 事件（签名必须完全一致）。
        vm.expectEmit(true, true, true, true);
        emit IERC20.Transfer(owner, alice, amount);

        bool ok = token.transfer(alice, amount);
        assertTrue(ok, "transfer should return true");

        assertEq(token.balanceOf(owner), INITIAL_SUPPLY - amount, "owner balance should decrease");
        assertEq(token.balanceOf(alice), amount, "alice balance should increase");
    }

    // 测试 3：余额不足时转账应失败（revert）
    function test_Transfer_InsufficientBalance() public {
        uint256 tooMuch = INITIAL_SUPPLY + 1;

        // 【知识点】vm.expectRevert 断言"下一次调用会 revert"
        vm.expectRevert("MyToken: balance insufficient");
        token.transfer(alice, tooMuch);
    }

    // 测试 4：授权 + transferFrom 流程
    function test_ApproveAndTransferFrom() public {
        uint256 amount = 5 * 10**18;

        // owner 授权 alice 动用 5 个代币
        vm.prank(owner); // 【知识点】vm.prank 临时把 msg.sender 伪装成 owner
        token.approve(alice, amount);

        assertEq(token.allowance(owner, alice), amount, "allowance mismatch");

        // alice 用 transferFrom 从 owner 账上划走 5 个给 bob
        vm.prank(alice);
        bool ok = token.transferFrom(owner, bob, amount);
        assertTrue(ok, "transferFrom should succeed");

        assertEq(token.balanceOf(bob), amount, "bob should receive 5");
        assertEq(token.balanceOf(owner), INITIAL_SUPPLY - amount, "owner balance should decrease");
        assertEq(token.allowance(owner, alice), 0, "allowance should be spent to 0");
    }

    // 测试 5：未授权就 transferFrom 应失败
    function test_TransferFrom_NoAllowance() public {
        vm.prank(alice);
        vm.expectRevert("MyToken: allowance insufficient");
        token.transferFrom(owner, bob, 1);
    }
}
