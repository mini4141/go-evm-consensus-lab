// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Test} from "forge-std/Test.sol";
import {MulDiv} from "../src/MulDiv.sol";

contract MulDivTest is Test {
    function test_roundingDirection() public pure {
        assertEq(MulDiv.mulDiv(10, 1, 3, MulDiv.Rounding.Down), 3);
        assertEq(MulDiv.mulDiv(10, 1, 3, MulDiv.Rounding.Up), 4);
        assertEq(MulDiv.mulDiv(9, 1, 3, MulDiv.Rounding.Up), 3);
    }

    function testFuzz_downNeverAboveExactUpNeverBelow(uint128 x, uint128 y, uint128 d) public pure {
        vm.assume(d > 0);
        uint256 p = uint256(x) * y;
        uint256 down = MulDiv.mulDiv(x, y, d, MulDiv.Rounding.Down);
        uint256 up = MulDiv.mulDiv(x, y, d, MulDiv.Rounding.Up);
        assertLe(down * d, p);
        assertGe(up * d, p);
        assertLe(up - down, 1);
    }
}
