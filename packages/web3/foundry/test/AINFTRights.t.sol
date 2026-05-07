// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

import "forge-std/Test.sol";
import "../src/AINFTRights.sol";

contract AINFTRightsTest is Test {
    function testMintStoresFields() public {
        AINFTRights c = new AINFTRights("AI-NFT Rights", "AINFT");
        address to = address(0xBEEF);
        bytes32 h = keccak256("prov");
        uint256 tokenId = c.mint(to, "asset-1", h, "ipfs://meta");
        assertEq(tokenId, 1);
        assertEq(c.ownerOf(tokenId), to);
        assertEq(c.assetIdOf(tokenId), "asset-1");
        assertEq(c.provenanceHashOf(tokenId), h);
    }

    function testCommitStartAndMintWithCommit() public {
        AINFTRights c = new AINFTRights("AI-NFT Rights", "AINFT");
        bytes32 commit = keccak256("session-1");
        c.commitStart(commit);
        assertEq(c.commitBlockOf(commit), block.number);
        assertEq(c.commitTimestampOf(commit), block.timestamp);
        assertEq(c.commitUsed(commit), false);

        address to = address(0xBEEF);
        bytes32 h = keccak256("prov");
        uint256 tokenId = c.mintWithCommit(to, "asset-1", h, "ipfs://meta", commit);
        assertEq(tokenId, 1);
        assertEq(c.commitUsed(commit), true);
        assertEq(c.commitOfToken(tokenId), commit);
    }
}
