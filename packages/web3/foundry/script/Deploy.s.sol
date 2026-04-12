// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

import "forge-std/Script.sol";
import "../src/AINFTRights.sol";

contract Deploy is Script {
    function run() external returns (AINFTRights c) {
        string memory name_ = vm.envOr("AINFT_TOKEN_NAME", string("AI-NFT Rights"));
        string memory symbol_ = vm.envOr("AINFT_TOKEN_SYMBOL", string("AINFT"));

        vm.startBroadcast();
        c = new AINFTRights(name_, symbol_);
        vm.stopBroadcast();
    }
}

