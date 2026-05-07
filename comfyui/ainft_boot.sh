#!/usr/bin/env sh
set -eu

# ComfyUI bootstrap for v3.2.1+
# - installs/updates custom nodes repositories listed in COMFYUI_CUSTOM_NODES (JSON array)
# - keeps installs persistent inside the comfyui-data volume
# - ensures shared dirs exist (outputs, caches, etc)
#
# Expected COMFYUI_CUSTOM_NODES entry shape:
#   [{"id":"repo-id","url":"https://github.com/user/repo","ref":"main","update":true}, ...]
#
# Notes:
# - This runs inside the container before /start.sh.
# - Repos are cloned into /comfyui/custom_nodes/<id> (inside the comfyui-data volume).

# Image scans nodes from /workspace/custom_nodes (see ComfyUI logs).
# Persist installed repos in the volume and symlink into the scan dir.
SCAN_ROOT="/workspace/custom_nodes"
VOLUME_ROOT="/comfyui/custom_nodes"
NODES_JSON="${COMFYUI_CUSTOM_NODES:-[]}"

mkdir -p "$SCAN_ROOT" "$VOLUME_ROOT"
mkdir -p /comfyui/output/ainft || true
mkdir -p /comfyui/hf-cache /comfyui/torch-cache || true
mkdir -p /comfyui/tmp /comfyui/aux_ckpts || true
mkdir -p /workspace/models/controlnet || true

export SCAN_ROOT VOLUME_ROOT NODES_JSON
python3 - <<'PY'
import json, os, subprocess, sys

scan_root = os.environ.get("SCAN_ROOT", "/workspace/custom_nodes")
root = os.environ.get("VOLUME_ROOT", "/comfyui/custom_nodes")
raw = os.environ.get("NODES_JSON", "[]").strip()

def run(cmd, cwd=None):
    subprocess.check_call(cmd, cwd=cwd)

def safe_id(s: str) -> str:
    out = []
    for ch in s:
        if ch.isalnum() or ch in ("-", "_", "."):
            out.append(ch)
        else:
            out.append("_")
    return "".join(out)[:80] or "repo"

try:
    data = json.loads(raw) if raw else []
except Exception as e:
    print(f"[ainft_boot] invalid COMFYUI_CUSTOM_NODES json: {e}", file=sys.stderr)
    sys.exit(2)

if not isinstance(data, list):
    print("[ainft_boot] COMFYUI_CUSTOM_NODES must be a JSON array", file=sys.stderr)
    sys.exit(2)

for entry in data:
    if not isinstance(entry, dict):
        continue
    rid = safe_id(str(entry.get("id") or ""))
    url = str(entry.get("url") or "").strip()
    ref = str(entry.get("ref") or "main").strip()
    update = bool(entry.get("update", True))
    if not rid:
        # derive id from repo url
        rid = safe_id(url.rsplit("/", 1)[-1].removesuffix(".git"))
    if not url:
        continue

    dest = os.path.join(root, rid)
    if not os.path.exists(dest):
        print(f"[ainft_boot] cloning {url} -> {dest} ({ref})")
        run(["git", "clone", "--depth", "1", "--branch", ref, url, dest])
    elif update:
        print(f"[ainft_boot] updating {dest}")
        run(["git", "fetch", "--all", "--tags"], cwd=dest)
        # hard reset to remote ref (developer env; avoids manual merge prompts)
        run(["git", "reset", "--hard", f"origin/{ref}"], cwd=dest)
    else:
        print(f"[ainft_boot] keeping {dest} (update=false)")

    # Ensure ComfyUI can see it.
    link = os.path.join(scan_root, rid)
    if not os.path.exists(link):
        try:
            os.symlink(dest, link)
            print(f"[ainft_boot] linked {link} -> {dest}")
        except Exception as e:
            print(f"[ainft_boot] WARN: failed to symlink {link} -> {dest}: {e}", file=sys.stderr)

print("[ainft_boot] done")
PY
