// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Test} from "forge-std/Test.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {IVault} from "../src/IVault.sol";
import {TestToken} from "../src/TestToken.sol";
import {Vault} from "../src/Vault.sol";
import {VaultOptimized} from "../src/VaultOptimized.sol";

/// @notice One suite for both vaults. VAULT_IMPL=naive|optimized picks the contract, so
///         `forge snapshot --diff` compares the same test names across the two versions.
contract VaultTest is Test {
    IVault internal vault;
    TestToken internal token;
    address internal alice = makeAddr("alice");
    address internal bob = makeAddr("bob");

    function setUp() public {
        token = new TestToken();
        bool naive = keccak256(bytes(vm.envOr("VAULT_IMPL", string("optimized")))) == keccak256("naive");
        vault = naive
            ? IVault(address(new Vault(IERC20(address(token)))))
            : IVault(address(new VaultOptimized(IERC20(address(token)))));
        for (uint256 i; i < 2; i++) {
            address u = i == 0 ? alice : bob;
            token.mint(u, 1e30);
            vm.prank(u);
            token.approve(address(vault), type(uint256).max);
        }
        token.mint(address(this), 1e30);
        token.approve(address(vault), type(uint256).max);
    }

    function test_deposit() public {
        vm.prank(alice);
        uint256 shares = vault.deposit(1_000e18);
        assertEq(shares, 1_000e18);
        assertEq(vault.totalAssets(), 1_000e18);
        assertEq(vault.sharesOf(alice), shares);
    }

    function test_depositAfterYield() public {
        vm.prank(alice);
        vault.deposit(1_000e18);
        vault.reportYield(500e18);
        vm.prank(bob);
        uint256 shares = vault.deposit(300e18);
        assertEq(shares, 200e18); // 300 * 1000 / 1500
    }

    function test_withdraw() public {
        vm.startPrank(alice);
        uint256 shares = vault.deposit(1_000e18);
        uint256 before = token.balanceOf(alice);
        uint256 assets = vault.withdraw(shares / 2);
        vm.stopPrank();
        assertEq(assets, 500e18);
        assertEq(token.balanceOf(alice) - before, 500e18);
        assertEq(vault.totalShares(), shares / 2);
    }

    function test_sharesOfMany() public {
        address[] memory owners = new address[](20);
        for (uint256 i; i < owners.length; i++) {
            owners[i] = address(uint160(0x1000 + i));
            token.mint(owners[i], 10e18);
            vm.startPrank(owners[i]);
            token.approve(address(vault), type(uint256).max);
            vault.deposit(10e18);
            vm.stopPrank();
        }
        assertEq(vault.sharesOfMany(owners), 200e18);
    }

    function test_RevertWhen_withdrawMoreThanHeld() public {
        vm.prank(alice);
        vault.deposit(1e18);
        vm.prank(alice);
        vm.expectRevert();
        vault.withdraw(2e18);
    }

    function test_previewMintRoundsUp() public {
        vm.prank(alice);
        vault.deposit(3);
        vault.reportYield(1); // 4 assets for 3 shares
        assertEq(vault.previewRedeem(1), 1); // 1.33 down
        assertEq(vault.previewMint(1), 2); // 1.33 up
    }

    /// Deposit then withdraw everything never returns more than was put in,
    /// whatever the share price left by earlier depositors and yield.
    function testFuzz_roundTripNeverProfits(uint96 seed, uint96 yield_, uint96 amount) public {
        vm.assume(seed > 0 && amount > 0);
        vm.prank(alice);
        vault.deposit(seed);
        vault.reportYield(yield_);
        if (vault.previewDeposit(amount) == 0) return;
        vm.startPrank(bob);
        uint256 before = token.balanceOf(bob);
        uint256 shares = vault.deposit(amount);
        vault.withdraw(shares);
        vm.stopPrank();
        assertLe(token.balanceOf(bob), before);
    }
}
