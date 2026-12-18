// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Test} from "forge-std/Test.sol";
import {IVault} from "../src/IVault.sol";
import {TestToken} from "../src/TestToken.sol";

/// @notice Fork test against the running lab chain (CHAIN_RPC, VAULT_NAIVE, VAULT_OPTIMIZED).
///         Skipped when CHAIN_RPC is not set, so CI stays cloud- and chain-free.
contract ChainForkTest is Test {
    function test_fork_vaultsHoldRealStateAndRoundDown() public {
        string memory rpc = vm.envOr("CHAIN_RPC", string(""));
        if (bytes(rpc).length == 0) {
            vm.skip(true);
            return;
        }
        vm.createSelectFork(rpc);
        assertEq(block.chainid, 424242);
        address[2] memory vaults = [vm.envAddress("VAULT_NAIVE"), vm.envAddress("VAULT_OPTIMIZED")];
        address user = makeAddr("fork-user");
        for (uint256 i; i < 2; i++) {
            IVault v = IVault(vaults[i]);
            assertGt(v.totalShares(), 0, "deploy script seeded the vault");
            TestToken t = TestToken(v.asset());
            t.mint(user, 1_000e18);
            vm.startPrank(user);
            t.approve(address(v), type(uint256).max);
            uint256 shares = v.deposit(777e18);
            uint256 back = v.withdraw(shares);
            vm.stopPrank();
            assertLe(back, 777e18);
        }
    }
}
