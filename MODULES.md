# modules.yaml (MVP+)

`modules.yaml` is the configuration point for **ComfyUI ecosystem support**. It is not required to run v3.2.1 ingest, but it is how we will standardize:

- which custom nodes repos should be installed/updated
- which workflow presets ("modules") exist
- which models are required for a module (checkpoints / ControlNet / LoRA)
- how ControlNet stack inputs and hashes are recorded into provenance

File: `modules.yaml` (repo root)

## 1) Custom nodes repos (ComfyUI Manager + others)

Section:

```yaml
comfyui:
  custom_nodes:
    repos:
      - id: comfyui-manager
        url: https://github.com/ltdrdata/ComfyUI-Manager
        ref: main
        update: true
```

Planned runtime behavior (MVP+):

- container boot reads repo list and ensures each repo is cloned into `/comfyui/custom_nodes/<id>`
- if `update: true`, repo is pulled on boot (similar intent to `cm-cli update`)

Environment counterpart (MVP+):

- `COMFYUI_CUSTOM_NODES`: JSON list of repos, equivalent to the YAML list above

CLI counterpart (MVP+):

- `ai-nft comfyui install <repo_url>`: add repo to local config and install into ComfyUI custom_nodes

## 2) Modules (workflow presets)

Each module is a named preset describing:

- workflow file path (for future API-mode execution)
- required models (and optional `sha256` to record in provenance)
- required ControlNet stack (multi-control)
- which provenance fields must be recorded

Example (ControlNet stack):

```yaml
modules:
  - id: txt2img_controlnet_pose_depth
    kind: comfyui_workflow
    workflow:
      file: workflows/txt2img_controlnet_pose_depth.json
      api_compatible: true
    requires:
      controlnet_models:
        - id: openpose
          file: controlnet-openpose-sdxl.safetensors
          sha256: ""
    controlnet_stack:
      - id: openpose
        weight: 1.0
        image_role: pose
        image_required: true
```

## 3) ControlNet provenance requirements (proof-of-authorship)

When ControlNet is used, `provenance.json` must include (MVP+):

- ControlNet model identifier (and model file hash if available)
- per-control parameters (weight/strength, optional start/end step)
- **hash of each ControlNet input image bytes** (pose/depth/canny/etc.)

Rationale:

- this makes the composition inputs provable and strengthens proof-of-authorship for minting.

Recommended hashing:

- `sha256` over exact input bytes (the file that was passed to ControlNet).

## 4) Model directories conventions

We standardize these volume paths (MVP+):

- `/models/controlnet`
- `/models/checkpoints`
- `/models/loras`

This enables preloading models into the ComfyUI container without manual UI steps.

## 5) Deterministic Reveal Markup (Confirmations-based)

We support a deterministic "reveal/zoom" plan that does **not** change the final image.
It is derived from `provenance_hash` and can be used by UI/clients to show the image gradually
as confirmations grow.

Config (repo root `modules.yaml`):

```yaml
reveal:
  algo: ainft_reveal_v1
  seed_source: provenance_hash
  confirmations: [1, 25, 60, 90]
  visible_fraction: [1.00, 0.70, 0.35, 0.15]
```

Semantics:

- zoom always targets the same focal point for a given asset (deterministic from `provenance_hash`)
- `visible_fraction` is the fraction of the final frame visible at that stage (`1.0` = full image)
- crop box is computed from `(W,H,focal_point,visible_fraction)`

Important:

- reveal plan must NOT be included into the hashed `provenance.json` (avoid cyclic dependency)
- reveal spec can be included into token metadata JSON (IPFS) to make it reproducible
