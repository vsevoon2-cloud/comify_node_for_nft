package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math/big"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	executionv1 "ainft.local/contracts/gen/execution/v1"
	metadatav1 "ainft.local/contracts/gen/metadata/v1"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"golang.org/x/crypto/sha3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	defaultMetadataAddr  = "localhost:50052"
	defaultExecutionAddr = "localhost:50051"

	baseSepoliaChainID = int64(84532)
	pinataFileURL      = "https://api.pinata.cloud/pinning/pinFileToIPFS"
	pinataJSONURL      = "https://api.pinata.cloud/pinning/pinJSONToIPFS"
)

// Minimal ABI for AINFTRights commit-start + mint + events.
const ainftRightsABI = `[
  {"type":"function","name":"commitStart","stateMutability":"nonpayable","inputs":[
    {"name":"commit","type":"bytes32"}
  ],"outputs":[]},
  {"type":"function","name":"mint","stateMutability":"nonpayable","inputs":[
    {"name":"to","type":"address"},
    {"name":"assetId","type":"string"},
    {"name":"provenanceHash","type":"bytes32"},
    {"name":"tokenURI_","type":"string"}
  ],"outputs":[{"name":"tokenId","type":"uint256"}]},
  {"type":"function","name":"mintWithCommit","stateMutability":"nonpayable","inputs":[
    {"name":"to","type":"address"},
    {"name":"assetId","type":"string"},
    {"name":"provenanceHash","type":"bytes32"},
    {"name":"tokenURI_","type":"string"},
    {"name":"commit","type":"bytes32"}
  ],"outputs":[{"name":"tokenId","type":"uint256"}]},
  {"type":"event","name":"Minted","inputs":[
    {"indexed":true,"name":"tokenId","type":"uint256"},
    {"indexed":true,"name":"to","type":"address"},
    {"indexed":false,"name":"assetId","type":"string"},
    {"indexed":false,"name":"provenanceHash","type":"bytes32"},
    {"indexed":false,"name":"tokenURI","type":"string"}
  ],"anonymous":false}
]`

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	switch cmd {
	case "list":
		if err := cmdList(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "approve":
		if err := cmdApprove(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "mint":
		if err := cmdMint(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "commit-start":
		if err := cmdCommitStart(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "generate":
		if err := cmdGenerate(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "comfyui":
		if err := cmdComfyUI(os.Args[2:]); err != nil {
			fatal(err)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `ai-nft (v3.2.1)

Commands:
  ai-nft list [--metadata host:port] [--limit N]
  ai-nft generate --prompt "..." [--execution host:port] [--preferred openrouter|echo]
  ai-nft approve <asset_id> --by <operator> [--metadata host:port]
  ai-nft commit-start --commit 0x...
  ai-nft mint <asset_id> [--to 0x...] [--commit 0x...] [--commit-start] [--metadata host:port]
  ai-nft comfyui install <repo_url> [--id repo-id] [--ref main] [--env .env]

Environment (mint):
  PINATA_JWT
  BASE_SEPOLIA_RPC_URL
  OPERATOR_PRIVATE_KEY
  AINFT_CONTRACT_ADDRESS
`)
}

func cmdComfyUI(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: ai-nft comfyui <subcommand>")
	}
	switch args[0] {
	case "install":
		return cmdComfyUIInstall(args[1:])
	default:
		return fmt.Errorf("unknown comfyui subcommand: %s", args[0])
	}
}

func cmdComfyUIInstall(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: ai-nft comfyui install <repo_url> [--id repo-id] [--ref main] [--env .env]")
	}
	repoURL := strings.TrimSpace(args[0])
	if repoURL == "" {
		return errors.New("repo_url required")
	}
	id := ""
	ref := "main"
	envPath := ".env"
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--id":
			i++
			id = args[i]
		case "--ref":
			i++
			ref = args[i]
		case "--env":
			i++
			envPath = args[i]
		default:
			return fmt.Errorf("unknown arg: %s", args[i])
		}
	}
	if id == "" {
		id = deriveRepoID(repoURL)
	}
	entry := map[string]any{"id": id, "url": repoURL, "ref": ref, "update": true}
	return upsertEnvJSONList(envPath, "COMFYUI_CUSTOM_NODES", entry, "id")
}

func deriveRepoID(url string) string {
	url = strings.TrimSpace(url)
	url = strings.TrimSuffix(url, "/")
	name := url
	if i := strings.LastIndex(url, "/"); i >= 0 {
		name = url[i+1:]
	}
	name = strings.TrimSuffix(name, ".git")
	if name == "" {
		name = "repo"
	}
	return name
}

func upsertEnvJSONList(envPath, key string, entry map[string]any, idField string) error {
	// Edits a dotenv-like file. Keeps other lines intact.
	b, _ := os.ReadFile(envPath)
	lines := strings.Split(string(b), "\n")

	var list []any
	foundKey := false
	for i, ln := range lines {
		trim := strings.TrimSpace(ln)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if !strings.HasPrefix(trim, key+"=") {
			continue
		}
		foundKey = true
		val := strings.TrimPrefix(trim, key+"=")
		val = strings.TrimSpace(val)
		// allow quoted
		val = strings.Trim(val, "\"")
		if val == "" {
			list = []any{}
		} else if err := json.Unmarshal([]byte(val), &list); err != nil {
			return fmt.Errorf("%s: invalid JSON in %s: %v", key, envPath, err)
		}
		// Remove this line; we'll re-add at the end for simplicity.
		lines[i] = ""
		break
	}
	if list == nil {
		list = []any{}
	}

	// Upsert by idField.
	idVal, _ := entry[idField].(string)
	if idVal == "" {
		return errors.New("entry missing id")
	}
	replaced := false
	for i := range list {
		m, ok := list[i].(map[string]any)
		if !ok {
			continue
		}
		if s, _ := m[idField].(string); s == idVal {
			list[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, entry)
	}

	raw, _ := json.Marshal(list)
	out := make([]string, 0, len(lines)+3)
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		out = append(out, ln)
	}
	if !foundKey {
		out = append(out, "")
	}
	out = append(out, fmt.Sprintf("%s=%s", key, string(raw)))

	if err := os.WriteFile(envPath, []byte(strings.Join(out, "\n")+"\n"), 0644); err != nil {
		return err
	}
	fmt.Printf("%s updated in %s\n", key, envPath)
	return nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err.Error())
	os.Exit(1)
}

func grpcDial(ctx context.Context, addr string) (*grpc.ClientConn, error) {
	return grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

func cmdList(args []string) error {
	metaAddr := defaultMetadataAddr
	limit := int32(20)
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--metadata":
			i++
			metaAddr = args[i]
		case "--limit":
			i++
			n, _ := strconv.Atoi(args[i])
			limit = int32(n)
		default:
			return fmt.Errorf("unknown arg: %s", args[i])
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := grpcDial(ctx, metaAddr)
	if err != nil {
		return err
	}
	defer conn.Close()
	meta := metadatav1.NewMetadataServiceClient(conn)

	resp, err := meta.ListAssets(ctx, &metadatav1.ListAssetsRequest{Limit: limit})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(resp)
}

func cmdGenerate(args []string) error {
	execAddr := defaultExecutionAddr
	prompt := ""
	preferred := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--execution":
			i++
			execAddr = args[i]
		case "--prompt":
			i++
			prompt = args[i]
		case "--preferred":
			i++
			preferred = args[i]
		default:
			return fmt.Errorf("unknown arg: %s", args[i])
		}
	}
	if strings.TrimSpace(prompt) == "" {
		return errors.New("--prompt is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := grpcDial(ctx, execAddr)
	if err != nil {
		return err
	}
	defer conn.Close()
	exec := executionv1.NewExecutionRouterClient(conn)

	resp, err := exec.Generate(ctx, &executionv1.GenerateRequest{
		Prompt:            prompt,
		Mode:              executionv1.GenerateMode_GENERATE_MODE_AUTO,
		PreferredProvider: preferred,
	})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(resp)
}

func cmdApprove(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: ai-nft approve <asset_id> --by <operator>")
	}
	assetID := args[0]
	metaAddr := defaultMetadataAddr
	by := ""
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--metadata":
			i++
			metaAddr = args[i]
		case "--by":
			i++
			by = args[i]
		default:
			return fmt.Errorf("unknown arg: %s", args[i])
		}
	}
	if strings.TrimSpace(by) == "" {
		return errors.New("--by is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := grpcDial(ctx, metaAddr)
	if err != nil {
		return err
	}
	defer conn.Close()
	meta := metadatav1.NewMetadataServiceClient(conn)

	resp, err := meta.ApproveAsset(ctx, &metadatav1.ApproveAssetRequest{AssetId: assetID, ApprovedBy: by})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(resp)
}

func cmdMint(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: ai-nft mint <asset_id> [--to 0x...] [--commit 0x...] [--commit-start]")
	}
	assetID := args[0]
	metaAddr := defaultMetadataAddr
	toAddr := ""
	commitHex := ""
	doCommitStart := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--metadata":
			i++
			metaAddr = args[i]
		case "--to":
			i++
			toAddr = args[i]
		case "--commit":
			i++
			commitHex = args[i]
		case "--commit-start":
			doCommitStart = true
		default:
			return fmt.Errorf("unknown arg: %s", args[i])
		}
	}

	pinataJWT := strings.TrimSpace(os.Getenv("PINATA_JWT"))
	rpcURL := strings.TrimSpace(os.Getenv("BASE_SEPOLIA_RPC_URL"))
	privKeyHex := strings.TrimSpace(os.Getenv("OPERATOR_PRIVATE_KEY"))
	contractAddrHex := strings.TrimSpace(os.Getenv("AINFT_CONTRACT_ADDRESS"))
	if pinataJWT == "" || rpcURL == "" || privKeyHex == "" || contractAddrHex == "" {
		return errors.New("PINATA_JWT, BASE_SEPOLIA_RPC_URL, OPERATOR_PRIVATE_KEY, AINFT_CONTRACT_ADDRESS must be set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	conn, err := grpcDial(ctx, metaAddr)
	if err != nil {
		return err
	}
	defer conn.Close()
	meta := metadatav1.NewMetadataServiceClient(conn)

	got, err := meta.GetAsset(ctx, &metadatav1.GetAssetRequest{AssetId: assetID})
	if err != nil {
		return err
	}
	if got == nil || got.Asset == nil {
		return errors.New("asset not found")
	}
	if got.Asset.QcStatus != metadatav1.QCStatus_QC_STATUS_APPROVED {
		return fmt.Errorf("asset qc_status must be APPROVED (got %s)", got.Asset.QcStatus.String())
	}
	if strings.TrimSpace(got.Asset.ContentUri) == "" || strings.TrimSpace(got.Asset.ProvenanceUri) == "" {
		return errors.New("asset must have content_uri and provenance_uri before mint")
	}
	if strings.TrimSpace(got.Asset.ProvenanceHash) == "" {
		return errors.New("asset must have provenance_hash before mint")
	}

	imageBytes, err := httpGetBytes(ctx, got.Asset.ContentUri, 64<<20)
	if err != nil {
		return fmt.Errorf("download image: %w", err)
	}
	var provObj any
	provBytes, err := httpGetBytes(ctx, got.Asset.ProvenanceUri, 16<<20)
	if err != nil {
		return fmt.Errorf("download provenance: %w", err)
	}
	_ = json.Unmarshal(provBytes, &provObj)

	imageCID, err := pinataPinFile(ctx, pinataJWT, "image.png", "image/png", imageBytes, "ainft-image-"+assetID)
	if err != nil {
		return err
	}
	provCID, err := pinataPinJSON(ctx, pinataJWT, provObj, "ainft-provenance-"+assetID)
	if err != nil {
		return err
	}

	w, h, _ := decodeImageSize(imageBytes)
	metaJSON := buildTokenMetadata(assetID, imageCID, provCID, got.Asset, w, h)
	metaCID, err := pinataPinJSON(ctx, pinataJWT, metaJSON, "ainft-metadata-"+assetID)
	if err != nil {
		return err
	}
	tokenURI := "ipfs://" + metaCID

	privKeyHex = strings.TrimPrefix(privKeyHex, "0x")
	priv, err := crypto.HexToECDSA(privKeyHex)
	if err != nil {
		return err
	}
	operatorAddr := crypto.PubkeyToAddress(priv.PublicKey)

	to := operatorAddr
	if strings.TrimSpace(toAddr) != "" {
		to = common.HexToAddress(toAddr)
	}

	contractAddr := common.HexToAddress(contractAddrHex)
	txHash, tokenID, err := mintOnBaseSepolia(ctx, rpcURL, priv, contractAddr, to, assetID, got.Asset.ProvenanceHash, tokenURI, commitHex, doCommitStart)
	if err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = meta.UpsertMintRecord(ctx, &metadatav1.UpsertMintRecordRequest{
		Record: &metadatav1.MintRecord{
			AssetId:       assetID,
			ChainId:       int32(baseSepoliaChainID),
			Contract:      contractAddrHex,
			TxHash:        txHash,
			TokenId:       tokenID,
			TokenUri:      tokenURI,
			ProvenanceCid: provCID,
			MetadataCid:   metaCID,
			MintedAt:      now,
		},
	})
	if err != nil {
		return fmt.Errorf("persist mint record: %w", err)
	}

	out := map[string]any{
		"asset_id":       assetID,
		"chain_id":       baseSepoliaChainID,
		"contract":       contractAddrHex,
		"tx_hash":        txHash,
		"token_id":       tokenID,
		"token_uri":      tokenURI,
		"image_cid":      imageCID,
		"provenance_cid": provCID,
		"metadata_cid":   metaCID,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

func cmdCommitStart(args []string) error {
	commitHex := ""
	rpcURL := strings.TrimSpace(os.Getenv("BASE_SEPOLIA_RPC_URL"))
	privKeyHex := strings.TrimSpace(os.Getenv("OPERATOR_PRIVATE_KEY"))
	contractAddrHex := strings.TrimSpace(os.Getenv("AINFT_CONTRACT_ADDRESS"))
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--commit":
			i++
			commitHex = args[i]
		case "--rpc-url":
			i++
			rpcURL = args[i]
		case "--private-key":
			i++
			privKeyHex = args[i]
		case "--contract":
			i++
			contractAddrHex = args[i]
		default:
			return fmt.Errorf("unknown arg: %s", args[i])
		}
	}
	if strings.TrimSpace(commitHex) == "" {
		return errors.New("usage: ai-nft commit-start --commit 0x... [--rpc-url ...] [--private-key 0x...] [--contract 0x...]")
	}
	if rpcURL == "" || privKeyHex == "" || contractAddrHex == "" {
		return errors.New("BASE_SEPOLIA_RPC_URL, OPERATOR_PRIVATE_KEY, AINFT_CONTRACT_ADDRESS must be set (or passed via flags)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return err
	}
	defer client.Close()

	chainID, err := client.ChainID(ctx)
	if err != nil {
		return err
	}
	if chainID.Int64() != baseSepoliaChainID {
		return fmt.Errorf("unexpected chain_id: %d (expected %d)", chainID.Int64(), baseSepoliaChainID)
	}

	privKeyHex = strings.TrimPrefix(privKeyHex, "0x")
	priv, err := crypto.HexToECDSA(privKeyHex)
	if err != nil {
		return err
	}
	parsed, err := abi.JSON(strings.NewReader(ainftRightsABI))
	if err != nil {
		return err
	}
	commit, err := parseBytes32(commitHex)
	if err != nil {
		return err
	}
	contractAddr := common.HexToAddress(contractAddrHex)
	txHash, _, err := sendTx(ctx, client, parsed, chainID, priv, contractAddr, "commitStart", []any{commit})
	if err != nil {
		return err
	}
	out := map[string]any{"chain_id": baseSepoliaChainID, "contract": contractAddrHex, "commit": commitHex, "tx_hash": txHash}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

func httpGetBytes(ctx context.Context, u string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slurp, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(slurp)))
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func pinataPinFile(ctx context.Context, jwt, filename, contentType string, data []byte, name string) (string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)

	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := fw.Write(data); err != nil {
		return "", err
	}
	meta := map[string]any{"name": name}
	_ = w.WriteField("pinataMetadata", mustJSON(meta))
	_ = w.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pinataFileURL, &b)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if contentType != "" {
		_ = contentType // Pinata derives from file; keep as-is.
	}
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("pinata file http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		IpfsHash string `json:"IpfsHash"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.IpfsHash == "" {
		return "", fmt.Errorf("pinata file: invalid response: %s", strings.TrimSpace(string(body)))
	}
	return out.IpfsHash, nil
}

func pinataPinJSON(ctx context.Context, jwt string, obj any, name string) (string, error) {
	payload := map[string]any{
		"pinataContent":  obj,
		"pinataMetadata": map[string]any{"name": name},
	}
	raw := []byte(mustJSON(payload))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pinataJSONURL, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("pinata json http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		IpfsHash string `json:"IpfsHash"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.IpfsHash == "" {
		return "", fmt.Errorf("pinata json: invalid response: %s", strings.TrimSpace(string(body)))
	}
	return out.IpfsHash, nil
}

func buildTokenMetadata(assetID, imageCID, provCID string, asset *metadatav1.Asset, width, height int) map[string]any {
	attrs := []map[string]any{
		{"trait_type": "Provider", "value": asset.Provider},
		{"trait_type": "Model", "value": asset.Model},
		{"trait_type": "AssetId", "value": assetID},
		{"trait_type": "ProvenanceHash", "value": asset.ProvenanceHash},
	}
	return map[string]any{
		"name":           "AI-NFT " + assetID,
		"description":    "Generated by AI-NFT Factory (v3.2.1)",
		"image":          "ipfs://" + imageCID,
		"attributes":     attrs,
		"provenance_uri": "ipfs://" + provCID,
		// Deterministic reveal markup (does NOT affect the final image).
		// We embed both the spec and the computed crop boxes.
		"reveal": buildRevealMetadata(asset.ProvenanceHash, width, height),
	}
}

func decodeImageSize(img []byte) (int, int, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

func buildRevealMetadata(provHash string, width, height int) map[string]any {
	confirmations := []int{1, 25, 60, 90}
	visible := []float64{1.00, 0.70, 0.35, 0.15}

	out := map[string]any{
		"algo":             "ainft_reveal_v1",
		"seed_source":      "provenance_hash",
		"confirmations":    confirmations,
		"visible_fraction": visible,
		"zoom_fixed_focal": true,
	}

	seed, err := parseBytes32(provHash)
	if err != nil || width <= 0 || height <= 0 {
		// Spec only.
		return out
	}

	u, v := focalUV(seed)
	cx := int(round(u * float64(width-1)))
	cy := int(round(v * float64(height-1)))

	out["width"] = width
	out["height"] = height
	out["focal"] = map[string]any{"u": u, "v": v, "cx": cx, "cy": cy}

	var stages []map[string]any
	for i := range confirmations {
		box := cropFor(width, height, cx, cy, visible[i])
		stages = append(stages, map[string]any{
			"min_confirmations": confirmations[i],
			"visible_fraction":  visible[i],
			"crop_box":          box,
		})
	}
	out["stages"] = stages
	return out
}

func focalUV(seed [32]byte) (u float64, v float64) {
	u16 := uint16FromKeccak(seed, "focal_u")
	v16 := uint16FromKeccak(seed, "focal_v")
	u = float64(u16) / 65535.0
	v = float64(v16) / 65535.0
	return u, v
}

func uint16FromKeccak(seed [32]byte, label string) uint16 {
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(seed[:])
	_, _ = h.Write([]byte(label))
	sum := h.Sum(nil)
	return uint16(sum[0])<<8 | uint16(sum[1])
}

func cropFor(w, h, cx, cy int, visibleFraction float64) map[string]any {
	if visibleFraction <= 0 {
		visibleFraction = 0.01
	}
	if visibleFraction > 1 {
		visibleFraction = 1
	}
	bw := int(round(float64(w) * visibleFraction))
	bh := int(round(float64(h) * visibleFraction))
	if bw < 1 {
		bw = 1
	}
	if bh < 1 {
		bh = 1
	}
	if bw > w {
		bw = w
	}
	if bh > h {
		bh = h
	}

	x0 := cx - bw/2
	y0 := cy - bh/2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x0+bw > w {
		x0 = w - bw
	}
	if y0+bh > h {
		y0 = h - bh
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	return map[string]any{"x": x0, "y": y0, "w": bw, "h": bh}
}

func round(x float64) float64 {
	if x < 0 {
		return -round(-x)
	}
	return float64(int64(x + 0.5))
}

func mintOnBaseSepolia(ctx context.Context, rpcURL string, priv *ecdsa.PrivateKey, contract common.Address, to common.Address, assetID, provHashHex, tokenURI string, commitHex string, doCommitStart bool) (txHash string, tokenID string, err error) {
	client, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return "", "", err
	}
	defer client.Close()

	chainID, err := client.ChainID(ctx)
	if err != nil {
		return "", "", err
	}
	if chainID.Int64() != baseSepoliaChainID {
		return "", "", fmt.Errorf("unexpected chain_id: %d (expected %d)", chainID.Int64(), baseSepoliaChainID)
	}

	parsed, err := abi.JSON(strings.NewReader(ainftRightsABI))
	if err != nil {
		return "", "", err
	}

	provHash, err := parseBytes32(provHashHex)
	if err != nil {
		return "", "", err
	}
	commitHex = strings.TrimSpace(commitHex)
	if commitHex != "" {
		commit, err := parseBytes32(commitHex)
		if err != nil {
			return "", "", err
		}
		if doCommitStart {
			if _, _, err := sendTx(ctx, client, parsed, chainID, priv, contract, "commitStart", []any{commit}); err != nil {
				return "", "", err
			}
		}
		return sendTx(ctx, client, parsed, chainID, priv, contract, "mintWithCommit", []any{to, assetID, provHash, tokenURI, commit})
	}

	return sendTx(ctx, client, parsed, chainID, priv, contract, "mint", []any{to, assetID, provHash, tokenURI})
}

func sendTx(ctx context.Context, client *ethclient.Client, parsed abi.ABI, chainID *big.Int, priv *ecdsa.PrivateKey, contract common.Address, method string, args []any) (txHash string, tokenID string, err error) {
	data, err := parsed.Pack(method, args...)
	if err != nil {
		return "", "", err
	}

	from := crypto.PubkeyToAddress(priv.PublicKey)
	nonce, err := client.PendingNonceAt(ctx, from)
	if err != nil {
		return "", "", err
	}

	msg := ethereumCallMsg(from, contract, data)
	gasLimit, err := client.EstimateGas(ctx, msg)
	if err != nil {
		gasLimit = 350_000
	}
	tipCap, err := client.SuggestGasTipCap(ctx)
	if err != nil {
		tipCap = big.NewInt(1_500_000_000) // 1.5 gwei
	}
	head, err := client.HeaderByNumber(ctx, nil)
	if err != nil || head.BaseFee == nil {
		return "", "", errors.New("cannot fetch base fee")
	}
	feeCap := new(big.Int).Add(new(big.Int).Mul(head.BaseFee, big.NewInt(2)), tipCap)

	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     nonce,
		To:        &contract,
		Gas:       gasLimit,
		GasTipCap: tipCap,
		GasFeeCap: feeCap,
		Value:     big.NewInt(0),
		Data:      data,
	})
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(chainID), priv)
	if err != nil {
		return "", "", err
	}
	if err := client.SendTransaction(ctx, signed); err != nil {
		return "", "", err
	}

	receipt, err := bind.WaitMined(ctx, client, signed)
	if err != nil {
		return signed.Hash().Hex(), "", err
	}
	if receipt.Status != 1 {
		return signed.Hash().Hex(), "", errors.New("tx reverted")
	}

	// Token id only exists for mint events; for commitStart this will remain "unknown".
	tokenID = "unknown"
	mintedEv, ok := parsed.Events["Minted"]
	if ok {
		for _, lg := range receipt.Logs {
			if lg.Address != contract || len(lg.Topics) == 0 || lg.Topics[0] != mintedEv.ID {
				continue
			}
			if len(lg.Topics) >= 2 {
				tokenID = lg.Topics[1].Big().String()
				break
			}
		}
	}

	return signed.Hash().Hex(), tokenID, nil
}

func parseBytes32(h string) ([32]byte, error) {
	var out [32]byte
	h = strings.TrimSpace(h)
	h = strings.TrimPrefix(h, "0x")
	b, err := hex.DecodeString(h)
	if err != nil {
		return out, err
	}
	if len(b) != 32 {
		return out, fmt.Errorf("expected 32 bytes, got %d", len(b))
	}
	copy(out[:], b)
	return out, nil
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func ethereumCallMsg(from common.Address, to common.Address, data []byte) ethereum.CallMsg {
	return ethereum.CallMsg{From: from, To: &to, Data: data}
}
