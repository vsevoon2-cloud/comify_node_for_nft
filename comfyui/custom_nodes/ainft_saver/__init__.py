import json
import os
import time
import urllib.request
from pathlib import Path

import numpy as np
import torch
from PIL import Image


def _post_json(url: str, payload: dict) -> dict:
    raw = json.dumps(payload).encode("utf-8")
    req = urllib.request.Request(url, data=raw, headers={"Content-Type": "application/json"}, method="POST")
    with urllib.request.urlopen(req, timeout=30) as resp:
        body = resp.read()
        try:
            return json.loads(body.decode("utf-8"))
        except Exception:
            return {"raw": body.decode("utf-8", errors="replace")}


def _ensure_dir(p: Path) -> None:
    p.mkdir(parents=True, exist_ok=True)


def _save_image_png(images, out_path: Path) -> None:
    # ComfyUI IMAGE: torch tensor [B,H,W,C] float 0..1
    t = images
    if isinstance(t, (list, tuple)):
        t = t[0]
    if hasattr(t, "detach"):
        t = t.detach().cpu()
    if t.ndim == 4:
        t = t[0]
    arr = (t.numpy().clip(0.0, 1.0) * 255.0).astype(np.uint8)
    img = Image.fromarray(arr, mode="RGB")
    img.save(str(out_path), format="PNG")


def _save_latent_pt(latent, out_path: Path) -> None:
    # ComfyUI LATENT: dict with 'samples' tensor; keep as-is.
    torch.save(latent, str(out_path))


def _load_provenance(provenance_json: str) -> dict:
    provenance_json = (provenance_json or "").strip()
    if not provenance_json:
        return {}
    return json.loads(provenance_json)


def _default_task_id() -> str:
    return f"comfy_{int(time.time())}"


class AINFTIngestImage:
    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "images": ("IMAGE",),
                "task_id": ("STRING", {"default": _default_task_id()}),
                "asset_id": ("STRING", {"default": ""}),
                "provenance_json": ("STRING", {"multiline": True, "default": "{}"}),
            }
        }

    RETURN_TYPES = ("STRING",)
    RETURN_NAMES = ("asset_id",)
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(self, images, task_id, asset_id, provenance_json):
        ingest_url = os.getenv("COMFYUI_INGEST_URL", "").strip()
        if not ingest_url:
            raise RuntimeError("COMFYUI_INGEST_URL is not set")

        prov = _load_provenance(provenance_json)
        shared_root = Path(os.getenv("COMFYUI_SHARED_DIR", "/comfyui"))
        rel_dir = Path("output") / "ainft" / (asset_id or "pending")
        abs_dir = shared_root / rel_dir
        _ensure_dir(abs_dir)

        out_file = abs_dir / "image.png"
        _save_image_png(images, out_file)

        payload = {
            "task_id": task_id,
            "asset_id": asset_id,
            "kind": "image",
            "provenance": prov,
            "file_path": str(rel_dir / "image.png").replace("\\", "/"),
        }
        resp = _post_json(ingest_url, payload)
        new_asset_id = resp.get("asset_id") or asset_id

        # If server generated asset_id, move output folder to stable name (best-effort).
        if (asset_id or "") == "" and new_asset_id:
            try:
                stable_dir = shared_root / Path("output") / "ainft" / new_asset_id
                _ensure_dir(stable_dir.parent)
                abs_dir.rename(stable_dir)
            except Exception:
                pass

        return (new_asset_id,)


class AINFTIngestFinalLatent:
    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "latents": ("LATENT",),
                "task_id": ("STRING", {"default": _default_task_id()}),
                "asset_id": ("STRING", {"default": ""}),
                "provenance_json": ("STRING", {"multiline": True, "default": "{}"}),
            }
        }

    RETURN_TYPES = ("STRING",)
    RETURN_NAMES = ("asset_id",)
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(self, latents, task_id, asset_id, provenance_json):
        ingest_url = os.getenv("COMFYUI_INGEST_URL", "").strip()
        if not ingest_url:
            raise RuntimeError("COMFYUI_INGEST_URL is not set")
        prov = _load_provenance(provenance_json)

        shared_root = Path(os.getenv("COMFYUI_SHARED_DIR", "/comfyui"))
        rel_dir = Path("output") / "ainft" / (asset_id or "pending") / "latents"
        abs_dir = shared_root / rel_dir
        _ensure_dir(abs_dir)

        out_file = abs_dir / "final_latent.pt"
        _save_latent_pt(latents, out_file)

        payload = {
            "task_id": task_id,
            "asset_id": asset_id,
            "kind": "final_latent",
            "provenance": prov,
            "file_path": str(rel_dir / "final_latent.pt").replace("\\", "/"),
        }
        resp = _post_json(ingest_url, payload)
        new_asset_id = resp.get("asset_id") or asset_id
        return (new_asset_id,)


class AINFTIngestStepLatent:
    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "latents": ("LATENT",),
                "step_number": ("INT", {"default": 5, "min": 0, "max": 1000}),
                "task_id": ("STRING", {"default": _default_task_id()}),
                "asset_id": ("STRING", {"default": ""}),
                "provenance_json": ("STRING", {"multiline": True, "default": "{}"}),
            }
        }

    RETURN_TYPES = ("STRING",)
    RETURN_NAMES = ("asset_id",)
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(self, latents, step_number, task_id, asset_id, provenance_json):
        ingest_url = os.getenv("COMFYUI_INGEST_URL", "").strip()
        if not ingest_url:
            raise RuntimeError("COMFYUI_INGEST_URL is not set")
        prov = _load_provenance(provenance_json)

        shared_root = Path(os.getenv("COMFYUI_SHARED_DIR", "/comfyui"))
        rel_dir = Path("output") / "ainft" / (asset_id or "pending") / "latents"
        abs_dir = shared_root / rel_dir
        _ensure_dir(abs_dir)

        out_file = abs_dir / f"step_{int(step_number):03d}.pt"
        _save_latent_pt(latents, out_file)

        payload = {
            "task_id": task_id,
            "asset_id": asset_id,
            "kind": "step_latent",
            "step_number": int(step_number),
            "provenance": prov,
            "file_path": str(rel_dir / out_file.name).replace("\\", "/"),
        }
        resp = _post_json(ingest_url, payload)
        new_asset_id = resp.get("asset_id") or asset_id
        return (new_asset_id,)


class AINFTIngestProvenance:
    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "task_id": ("STRING", {"default": _default_task_id()}),
                "asset_id": ("STRING", {"default": ""}),
                "provenance_json": ("STRING", {"multiline": True, "default": "{}"}),
            }
        }

    RETURN_TYPES = ("STRING",)
    RETURN_NAMES = ("asset_id",)
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(self, task_id, asset_id, provenance_json):
        ingest_url = os.getenv("COMFYUI_INGEST_URL", "").strip()
        if not ingest_url:
            raise RuntimeError("COMFYUI_INGEST_URL is not set")
        prov = _load_provenance(provenance_json)
        payload = {
            "task_id": task_id,
            "asset_id": asset_id,
            "kind": "provenance",
            "provenance": prov,
        }
        resp = _post_json(ingest_url, payload)
        new_asset_id = resp.get("asset_id") or asset_id
        return (new_asset_id,)


NODE_CLASS_MAPPINGS = {
    "AINFTIngestImage": AINFTIngestImage,
    "AINFTIngestFinalLatent": AINFTIngestFinalLatent,
    "AINFTIngestStepLatent": AINFTIngestStepLatent,
    "AINFTIngestProvenance": AINFTIngestProvenance,
}

NODE_DISPLAY_NAME_MAPPINGS = {
    "AINFTIngestImage": "AI-NFT Ingest Image",
    "AINFTIngestFinalLatent": "AI-NFT Ingest Final Latent",
    "AINFTIngestStepLatent": "AI-NFT Ingest Step Latent",
    "AINFTIngestProvenance": "AI-NFT Ingest Provenance",
}

