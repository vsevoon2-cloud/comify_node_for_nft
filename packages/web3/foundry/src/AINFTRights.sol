// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

interface IERC721Receiver {
    function onERC721Received(address operator, address from, uint256 tokenId, bytes calldata data) external returns (bytes4);
}

/// @notice MVP ERC-721 contract that records (assetId, provenanceHash) per token.
/// Proof-of-authorship for v3.2.1 is expressed as: operator mints token with provenanceHash and tokenURI.
contract AINFTRights {
    event Transfer(address indexed from, address indexed to, uint256 indexed tokenId);
    event Approval(address indexed owner, address indexed approved, uint256 indexed tokenId);
    event ApprovalForAll(address indexed owner, address indexed operator, bool approved);

    event Minted(uint256 indexed tokenId, address indexed to, string assetId, bytes32 provenanceHash, string tokenURI);
    event CommitStarted(bytes32 indexed commit, address indexed operator, uint256 blockNumber, uint256 timestamp);
    event MintedWithCommit(uint256 indexed tokenId, address indexed to, bytes32 indexed commit, string assetId, bytes32 provenanceHash, string tokenURI);

    string public name;
    string public symbol;

    address public owner;
    uint256 public nextTokenId = 1;

    mapping(uint256 => address) private _owners;
    mapping(address => uint256) private _balances;
    mapping(uint256 => address) private _tokenApprovals;
    mapping(address => mapping(address => bool)) private _operatorApprovals;

    mapping(uint256 => string) private _tokenURIs;

    // v3.2.1 requirements:
    mapping(uint256 => string) public assetIdOf;
    mapping(uint256 => bytes32) public provenanceHashOf;

    // Commit-start (v0): on-chain anchor for an off-chain session/provenance commitment.
    mapping(bytes32 => uint256) public commitBlockOf;      // 0 means absent
    mapping(bytes32 => uint256) public commitTimestampOf;  // 0 means absent
    mapping(bytes32 => bool) public commitUsed;
    mapping(uint256 => bytes32) public commitOfToken;

    modifier onlyOwner() {
        require(msg.sender == owner, "only owner");
        _;
    }

    constructor(string memory name_, string memory symbol_) {
        name = name_;
        symbol = symbol_;
        owner = msg.sender;
    }

    function transferOwnership(address newOwner) external onlyOwner {
        require(newOwner != address(0), "zero owner");
        owner = newOwner;
    }

    function balanceOf(address a) external view returns (uint256) {
        require(a != address(0), "zero address");
        return _balances[a];
    }

    function ownerOf(uint256 tokenId) public view returns (address) {
        address o = _owners[tokenId];
        require(o != address(0), "nonexistent token");
        return o;
    }

    function tokenURI(uint256 tokenId) external view returns (string memory) {
        require(_owners[tokenId] != address(0), "nonexistent token");
        return _tokenURIs[tokenId];
    }

    function approve(address to, uint256 tokenId) external {
        address o = ownerOf(tokenId);
        require(to != o, "approve to owner");
        require(msg.sender == o || _operatorApprovals[o][msg.sender], "not authorized");
        _tokenApprovals[tokenId] = to;
        emit Approval(o, to, tokenId);
    }

    function getApproved(uint256 tokenId) external view returns (address) {
        require(_owners[tokenId] != address(0), "nonexistent token");
        return _tokenApprovals[tokenId];
    }

    function setApprovalForAll(address operator, bool approved) external {
        _operatorApprovals[msg.sender][operator] = approved;
        emit ApprovalForAll(msg.sender, operator, approved);
    }

    function isApprovedForAll(address a, address operator) external view returns (bool) {
        return _operatorApprovals[a][operator];
    }

    function transferFrom(address from, address to, uint256 tokenId) public {
        require(_isApprovedOrOwner(msg.sender, tokenId), "not authorized");
        require(ownerOf(tokenId) == from, "wrong from");
        require(to != address(0), "zero to");

        _approve(address(0), tokenId);

        _balances[from] -= 1;
        _balances[to] += 1;
        _owners[tokenId] = to;

        emit Transfer(from, to, tokenId);
    }

    function safeTransferFrom(address from, address to, uint256 tokenId) external {
        safeTransferFrom(from, to, tokenId, "");
    }

    function safeTransferFrom(address from, address to, uint256 tokenId, bytes memory data) public {
        transferFrom(from, to, tokenId);
        if (to.code.length != 0) {
            bytes4 v = IERC721Receiver(to).onERC721Received(msg.sender, from, tokenId, data);
            require(v == IERC721Receiver.onERC721Received.selector, "unsafe receiver");
        }
    }

    function mint(address to, string memory assetId, bytes32 provenanceHash, string memory tokenURI_) external onlyOwner returns (uint256 tokenId) {
        tokenId = _mintInternal(to, assetId, provenanceHash, tokenURI_);
    }

    /// @notice Commit-start anchor. Commit can be keccak256 of (session_id / source_frame_sha256 / operator / salt).
    function commitStart(bytes32 commit) external onlyOwner {
        require(commit != bytes32(0), "zero commit");
        require(commitBlockOf[commit] == 0, "commit exists");
        commitBlockOf[commit] = block.number;
        commitTimestampOf[commit] = block.timestamp;
        emit CommitStarted(commit, msg.sender, block.number, block.timestamp);
    }

    /// @notice Mint that references an earlier commitStart(commit). Enforces 1:1 commit usage.
    function mintWithCommit(address to, string memory assetId, bytes32 provenanceHash, string memory tokenURI_, bytes32 commit)
        external
        onlyOwner
        returns (uint256 tokenId)
    {
        require(commitBlockOf[commit] != 0, "missing commit");
        require(!commitUsed[commit], "commit used");
        commitUsed[commit] = true;
        tokenId = _mintInternal(to, assetId, provenanceHash, tokenURI_);
        commitOfToken[tokenId] = commit;
        emit MintedWithCommit(tokenId, to, commit, assetId, provenanceHash, tokenURI_);
    }

    function _mintInternal(address to, string memory assetId, bytes32 provenanceHash, string memory tokenURI_) internal returns (uint256 tokenId) {
        require(to != address(0), "zero to");
        tokenId = nextTokenId;
        nextTokenId = tokenId + 1;

        _owners[tokenId] = to;
        _balances[to] += 1;

        assetIdOf[tokenId] = assetId;
        provenanceHashOf[tokenId] = provenanceHash;
        _tokenURIs[tokenId] = tokenURI_;

        emit Transfer(address(0), to, tokenId);
        emit Minted(tokenId, to, assetId, provenanceHash, tokenURI_);
    }

    function _approve(address to, uint256 tokenId) internal {
        _tokenApprovals[tokenId] = to;
        emit Approval(ownerOf(tokenId), to, tokenId);
    }

    function _isApprovedOrOwner(address spender, uint256 tokenId) internal view returns (bool) {
        address o = ownerOf(tokenId);
        return (spender == o ||
            _operatorApprovals[o][spender] ||
            _tokenApprovals[tokenId] == spender);
    }
}
