// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Test} from "forge-std/Test.sol";
import {MulDiv} from "../src/MulDiv.sol";

/// @notice Halmos proofs: check_ functions are symbolic over every input (forge skips them).
/// @dev The vault pays out with Rounding.Down and charges with Rounding.Up, so "rounding
///      never favours the caller" means: a charge is never below the payout for the same
///      amount, and the two differ by at most one unit, and only when the division is inexact.
///      Exact quotient bounds (down * d <= x * y < (down + 1) * d) are covered by the
///      10,000-run fuzz test in MulDiv.t.sol: proving them needs 256-bit division bit-blasting,
///      which timed out with every Halmos solver (see docs/DECISIONS.md).
contract MulDivSymbolic is Test {
    function check_chargeNeverBelowPayout(uint128 x, uint128 y, uint256 d) public pure {
        vm.assume(d > 0);
        uint256 down = MulDiv.mulDiv(x, y, d, MulDiv.Rounding.Down);
        uint256 up = MulDiv.mulDiv(x, y, d, MulDiv.Rounding.Up);
        assert(up >= down);
        assert(up - down <= 1);
    }

    function check_exactDivisionHasNoRoundingGap(uint128 x, uint128 y, uint256 d) public pure {
        vm.assume(d > 0);
        vm.assume((uint256(x) * y) % d == 0);
        assert(MulDiv.mulDiv(x, y, d, MulDiv.Rounding.Up) == MulDiv.mulDiv(x, y, d, MulDiv.Rounding.Down));
    }

    function check_divisionByZeroReverts(uint256 x, uint256 y) public view {
        try this.callMulDiv(x, y, 0) {
            assert(false);
        } catch (bytes memory err) {
            assert(keccak256(err) == keccak256(abi.encodeWithSelector(MulDiv.DivisionByZero.selector)));
        }
    }

    function callMulDiv(uint256 x, uint256 y, uint256 d) external pure returns (uint256) {
        return MulDiv.mulDiv(x, y, d, MulDiv.Rounding.Down);
    }
}
