// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {SafeCast} from "@openzeppelin/contracts/utils/math/SafeCast.sol";
import {IVault} from "./IVault.sol";
import {MulDiv} from "./MulDiv.sol";

/// @notice Same behaviour as Vault, cheaper: both totals packed into one slot (uint128 each),
///         custom errors, unchecked loop increments and a Yul transferFrom.
contract VaultOptimized is IVault {
    using SafeERC20 for IERC20;

    error ZeroAssets();
    error ZeroShares();
    error InsufficientShares();
    error NoShares();
    error TransferFailed();

    struct Totals {
        uint128 assets;
        uint128 shares;
    }

    address private immutable _asset;
    Totals private _totals;
    mapping(address => uint256) public sharesOf;

    constructor(IERC20 asset_) {
        _asset = address(asset_);
    }

    function asset() external view returns (address) {
        return _asset;
    }

    function totalAssets() external view returns (uint256) {
        return _totals.assets;
    }

    function totalShares() external view returns (uint256) {
        return _totals.shares;
    }

    function deposit(uint256 assets) external returns (uint256 shares) {
        if (assets == 0) revert ZeroAssets();
        Totals memory t = _totals;
        shares = _toShares(t, assets);
        if (shares == 0) revert ZeroShares();
        _totals = Totals(SafeCast.toUint128(t.assets + assets), SafeCast.toUint128(t.shares + shares));
        // Cannot overflow: a holder's shares never exceed the uint128 total.
        unchecked {
            sharesOf[msg.sender] += shares;
        }
        _pull(msg.sender, assets);
        emit Deposit(msg.sender, assets, shares);
    }

    function withdraw(uint256 shares) external returns (uint256 assets) {
        if (shares == 0) revert ZeroShares();
        uint256 held = sharesOf[msg.sender];
        if (held < shares) revert InsufficientShares();
        Totals memory t = _totals;
        assets = MulDiv.mulDiv(shares, t.assets, t.shares, MulDiv.Rounding.Down);
        // Cannot underflow: shares <= held <= t.shares and assets <= t.assets (rounded down).
        unchecked {
            sharesOf[msg.sender] = held - shares;
            _totals = Totals(uint128(t.assets - assets), uint128(t.shares - shares));
        }
        IERC20(_asset).safeTransfer(msg.sender, assets);
        emit Withdraw(msg.sender, assets, shares);
    }

    function reportYield(uint256 assets) external {
        Totals memory t = _totals;
        if (t.shares == 0) revert NoShares();
        _totals.assets = SafeCast.toUint128(t.assets + assets);
        _pull(msg.sender, assets);
        emit Yield(assets);
    }

    function previewDeposit(uint256 assets) external view returns (uint256) {
        return _toShares(_totals, assets);
    }

    function previewRedeem(uint256 shares) external view returns (uint256) {
        Totals memory t = _totals;
        if (t.shares == 0) return 0;
        return MulDiv.mulDiv(shares, t.assets, t.shares, MulDiv.Rounding.Down);
    }

    function previewMint(uint256 shares) external view returns (uint256) {
        Totals memory t = _totals;
        if (t.shares == 0) return shares;
        return MulDiv.mulDiv(shares, t.assets, t.shares, MulDiv.Rounding.Up);
    }

    function sharesOfMany(address[] calldata owners) external view returns (uint256 sum) {
        uint256 n = owners.length;
        for (uint256 i; i < n;) {
            sum += sharesOf[owners[i]];
            unchecked {
                ++i;
            }
        }
    }

    function _toShares(Totals memory t, uint256 assets) private pure returns (uint256) {
        if (t.shares == 0) return assets;
        return MulDiv.mulDiv(assets, t.shares, t.assets, MulDiv.Rounding.Down);
    }

    /// @dev transferFrom(from, this, amount) in Yul: no abi encoding, accepts tokens that
    ///      return true or nothing, and reverts with TransferFailed otherwise.
    function _pull(address from, uint256 amount) private {
        address token = _asset;
        bool ok;
        assembly ("memory-safe") {
            let m := mload(0x40)
            mstore(m, shl(224, 0x23b872dd)) // transferFrom(address,address,uint256)
            mstore(add(m, 0x04), from)
            mstore(add(m, 0x24), address())
            mstore(add(m, 0x44), amount)
            ok := call(gas(), token, 0, m, 0x64, 0x00, 0x20)
            // success and (no return data, with code at token) or (returned true)
            ok := and(
                ok,
                or(
                    and(iszero(returndatasize()), gt(extcodesize(token), 0)),
                    and(gt(returndatasize(), 0x1f), eq(mload(0x00), 1))
                )
            )
        }
        if (!ok) revert TransferFailed();
    }
}
