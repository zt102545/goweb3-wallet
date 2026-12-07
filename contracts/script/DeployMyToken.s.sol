// SPDX-License-Identifier: MIT
// DeployMyToken.s.sol —— 部署脚本（用 Foundry 的 forge script 执行）
//
// 【Web3 知识点】部署脚本 vs 测试
//   测试（*.t.sol）：在临时环境跑，跑完状态就丢弃，用于验证逻辑。
//   部署脚本（*.s.sol）：真正把合约部署到一条链上（本地链或主网），
//   部署后合约地址永久存在，所有人都能与之交互。
pragma solidity ^0.8.20;

import {Script, console} from "forge-std/Script.sol";
import {MyToken} from "../src/MyToken.sol";

contract DeployMyToken is Script {
    // run() 是 forge script 的入口，部署逻辑写在这里
    function run() public returns (MyToken) {
        // 【知识点】vm.startBroadcast() 和 vm.stopBroadcast() 之间的操作，
        // 会以"真实交易"的形式广播上链（而不是像测试那样模拟）。
        // 广播用的私钥由启动时的 --private-key 或 keystore 指定。
        vm.startBroadcast();

        // 部署合约：名称 "My Token"，符号 "MTK"，精度 18，初始供应 100 个
        MyToken token = new MyToken("My Token", "MTK", 18, 100 * 10**18);

        vm.stopBroadcast();

        // 打印部署出来的合约地址（部署后你能在这里看到地址）
        console.log("MyToken deployed at:", address(token));

        return token;
    }
}
