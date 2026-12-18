// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @notice x * y / d with an explicit rounding direction.
/// @dev The product is computed in 256 bits with checked arithmetic, so inputs whose product
///      overflows revert instead of losing precision. Vault amounts are bounded to uint128,
///      which keeps every product in range.
library MulDiv {
    enum Rounding {
        Down, // towards zero: use when the result is paid out to the caller
        Up // away from zero: use when the result is charged to the caller
    }

    error DivisionByZero();

    function mulDiv(uint256 x, uint256 y, uint256 d, Rounding rounding) internal pure returns (uint256 z) {
        if (d == 0) revert DivisionByZero();
        uint256 p = x * y;
        z = p / d;
        if (rounding == Rounding.Up && p % d != 0) {
            z += 1;
        }
    }
}
