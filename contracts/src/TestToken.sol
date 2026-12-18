// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {ERC20} from "@openzeppelin/contracts/token/ERC20/ERC20.sol";

/// @notice Lab asset for the vaults. Anyone can mint: it only exists on the private test chain.
contract TestToken is ERC20 {
    constructor() ERC20("Lab Test Token", "LTT") {}

    function mint(address to, uint256 amount) external {
        _mint(to, amount);
    }
}
