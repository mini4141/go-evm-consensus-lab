// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @notice Shared interface of the naive and the gas-optimised vault, so both run the same tests.
interface IVault {
    event Deposit(address indexed owner, uint256 assets, uint256 shares);
    event Withdraw(address indexed owner, uint256 assets, uint256 shares);
    event Yield(uint256 assets);

    function asset() external view returns (address);
    function totalAssets() external view returns (uint256);
    function totalShares() external view returns (uint256);
    function sharesOf(address owner) external view returns (uint256);

    /// @notice Deposit assets, receive shares rounded down.
    function deposit(uint256 assets) external returns (uint256 shares);
    /// @notice Burn shares, receive assets rounded down.
    function withdraw(uint256 shares) external returns (uint256 assets);
    /// @notice Add assets without minting shares (simulated strategy yield).
    function reportYield(uint256 assets) external;

    function previewDeposit(uint256 assets) external view returns (uint256 shares);
    function previewRedeem(uint256 shares) external view returns (uint256 assets);
    /// @notice Assets needed to mint exactly `shares`, rounded up.
    function previewMint(uint256 shares) external view returns (uint256 assets);
    function sharesOfMany(address[] calldata owners) external view returns (uint256 sum);
}
