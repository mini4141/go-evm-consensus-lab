// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Script, console2} from "forge-std/Script.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {IVault} from "../src/IVault.sol";
import {TestToken} from "../src/TestToken.sol";
import {Vault} from "../src/Vault.sol";
import {VaultOptimized} from "../src/VaultOptimized.sol";

/// @notice Deploys the token and both vaults to the lab chain and seeds each vault with a deposit and yield.
contract Deploy is Script {
    function run() external {
        vm.startBroadcast();
        TestToken token = new TestToken();
        IVault naive = IVault(address(new Vault(IERC20(address(token)))));
        IVault optimized = IVault(address(new VaultOptimized(IERC20(address(token)))));
        token.mint(msg.sender, 1_000_000e18);
        token.approve(address(naive), type(uint256).max);
        token.approve(address(optimized), type(uint256).max);
        naive.deposit(10_000e18);
        optimized.deposit(10_000e18);
        naive.reportYield(1_234e18);
        optimized.reportYield(1_234e18);
        vm.stopBroadcast();
        console2.log("TOKEN", address(token));
        console2.log("VAULT_NAIVE", address(naive));
        console2.log("VAULT_OPTIMIZED", address(optimized));
    }
}
