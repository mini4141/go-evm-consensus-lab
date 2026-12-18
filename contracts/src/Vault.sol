// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {IVault} from "./IVault.sol";
import {MulDiv} from "./MulDiv.sol";

/// @notice Straightforward share vault: one storage slot per total, revert strings,
///         checked loop counters and OpenZeppelin SafeERC20 for every transfer.
contract Vault is IVault {
    using SafeERC20 for IERC20;

    IERC20 private immutable _asset;
    uint256 public totalAssets;
    uint256 public totalShares;
    mapping(address => uint256) public sharesOf;

    constructor(IERC20 asset_) {
        _asset = asset_;
    }

    function asset() external view returns (address) {
        return address(_asset);
    }

    function deposit(uint256 assets) external returns (uint256 shares) {
        require(assets > 0, "Vault: zero assets");
        shares = previewDeposit(assets);
        require(shares > 0, "Vault: zero shares");
        totalAssets += assets;
        totalShares += shares;
        sharesOf[msg.sender] += shares;
        _asset.safeTransferFrom(msg.sender, address(this), assets);
        emit Deposit(msg.sender, assets, shares);
    }

    function withdraw(uint256 shares) external returns (uint256 assets) {
        require(shares > 0, "Vault: zero shares");
        require(sharesOf[msg.sender] >= shares, "Vault: insufficient shares");
        assets = previewRedeem(shares);
        sharesOf[msg.sender] -= shares;
        totalShares -= shares;
        totalAssets -= assets;
        _asset.safeTransfer(msg.sender, assets);
        emit Withdraw(msg.sender, assets, shares);
    }

    function reportYield(uint256 assets) external {
        require(totalShares > 0, "Vault: no shares");
        totalAssets += assets;
        _asset.safeTransferFrom(msg.sender, address(this), assets);
        emit Yield(assets);
    }

    function previewDeposit(uint256 assets) public view returns (uint256) {
        if (totalShares == 0) return assets;
        return MulDiv.mulDiv(assets, totalShares, totalAssets, MulDiv.Rounding.Down);
    }

    function previewRedeem(uint256 shares) public view returns (uint256) {
        if (totalShares == 0) return 0;
        return MulDiv.mulDiv(shares, totalAssets, totalShares, MulDiv.Rounding.Down);
    }

    function previewMint(uint256 shares) public view returns (uint256) {
        if (totalShares == 0) return shares;
        return MulDiv.mulDiv(shares, totalAssets, totalShares, MulDiv.Rounding.Up);
    }

    function sharesOfMany(address[] calldata owners) external view returns (uint256 sum) {
        for (uint256 i = 0; i < owners.length; i++) {
            sum += sharesOf[owners[i]];
        }
    }
}
