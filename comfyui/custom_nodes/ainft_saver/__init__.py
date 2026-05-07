import io
import json
import os
import time
import urllib.request
from pathlib import Path

import numpy as np
import torch
from PIL import Image
from PIL import ImageDraw, ImageFont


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


def _image_sha256_png(images) -> str:
    import hashlib

    buf = io.BytesIO()
    t = images
    if isinstance(t, (list, tuple)):
        t = t[0]
    if hasattr(t, "detach"):
        t = t.detach().cpu()
    if t.ndim == 4:
        t = t[0]
    arr = (t.numpy().clip(0.0, 1.0) * 255.0).astype(np.uint8)
    img = Image.fromarray(arr, mode="RGB")
    img.save(buf, format="PNG")
    return hashlib.sha256(buf.getvalue()).hexdigest()


def _pil_from_comfy_image(images) -> Image.Image:
    t = images
    if isinstance(t, (list, tuple)):
        t = t[0]
    if hasattr(t, "detach"):
        t = t.detach().cpu()
    if t.ndim == 4:
        t = t[0]
    arr = (t.numpy().clip(0.0, 1.0) * 255.0).astype(np.uint8)
    return Image.fromarray(arr, mode="RGB")


def _comfy_from_pil(img: Image.Image):
    arr = np.array(img.convert("RGB"), dtype=np.uint8)
    t = torch.from_numpy(arr.astype(np.float32) / 255.0)
    if t.ndim == 3:
        t = t.unsqueeze(0)  # [1,H,W,C]
    return t


def _find_font(size: int) -> ImageFont.ImageFont:
    candidates = [
        "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
        "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
        "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
        "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
    ]
    for p in candidates:
        try:
            if os.path.exists(p):
                return ImageFont.truetype(p, size=size)
        except Exception:
            pass
    return ImageFont.load_default()


def _wrap_text(draw: ImageDraw.ImageDraw, text: str, font: ImageFont.ImageFont, max_width: int):
    text = (text or "").strip()
    if not text:
        return []
    words = text.replace("\r", "").split()
    lines = []
    cur = ""
    for w in words:
        test = (cur + " " + w).strip()
        bbox = draw.textbbox((0, 0), test, font=font)
        if bbox[2] <= max_width or not cur:
            cur = test
            continue
        lines.append(cur)
        cur = w
    if cur:
        lines.append(cur)
    return lines


def _render_subtitles(img: Image.Image, subtitle_text: str, bar_height_pct: float, padding_px: int, font_size: int, stroke_width: int):
    w, h = img.size
    bar_h = int(round(h * float(bar_height_pct)))
    if bar_h < 48:
        bar_h = 48
    if bar_h > h:
        bar_h = h

    out = Image.new("RGB", (w, h + bar_h), (0, 0, 0))
    out.paste(img, (0, 0))

    draw = ImageDraw.Draw(out)
    font = _find_font(int(font_size))

    max_w = max(1, w - 2 * int(padding_px))
    lines = _wrap_text(draw, subtitle_text, font, max_w)
    if not lines:
        return out

    # Center vertically within the bar.
    line_h = draw.textbbox((0, 0), "Ag", font=font)[3]
    total_h = line_h * len(lines) + max(0, len(lines) - 1) * 4
    y = h + (bar_h - total_h) // 2
    for ln in lines:
        bbox = draw.textbbox((0, 0), ln, font=font, stroke_width=int(stroke_width))
        tw = bbox[2] - bbox[0]
        x = (w - tw) // 2
        draw.text(
            (x, y),
            ln,
            font=font,
            fill=(255, 255, 255),
            stroke_width=int(stroke_width),
            stroke_fill=(0, 0, 0),
        )
        y += line_h + 4
    return out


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
    "AINFTImageSHA256": None,
    "AINFTAddSubtitles": None,
    "AINFTSceneCard": None,
}

NODE_DISPLAY_NAME_MAPPINGS = {
    "AINFTIngestImage": "AI-NFT Ingest Image",
    "AINFTIngestFinalLatent": "AI-NFT Ingest Final Latent",
    "AINFTIngestStepLatent": "AI-NFT Ingest Step Latent",
    "AINFTIngestProvenance": "AI-NFT Ingest Provenance",
    "AINFTImageSHA256": "AI-NFT Image SHA256 (PNG)",
    "AINFTAddSubtitles": "AI-NFT Add Subtitles",
    "AINFTSceneCard": "AI-NFT Scene Card",
}


class AINFTImageSHA256:
    @classmethod
    def INPUT_TYPES(cls):
        return {"required": {"images": ("IMAGE",)}}

    RETURN_TYPES = ("STRING",)
    RETURN_NAMES = ("sha256_hex",)
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(self, images):
        return (_image_sha256_png(images),)


class AINFTProvenanceJSON:
    """
    Convenience node to build provenance_json in a stable shape.

    For multi-control ControlNet, pass a JSON array string in `controlnet_stack_json`, where each entry may include:
      {"model":"...", "weight":1.0, "input_image_sha256":"..."}
    """

    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "checkpoint": ("STRING", {"default": ""}),
                "seed": ("INT", {"default": 0, "min": 0, "max": 2**31 - 1}),
                "steps": ("INT", {"default": 25, "min": 1, "max": 200}),
                "cfg": ("FLOAT", {"default": 7.0, "min": 0.0, "max": 50.0}),
                "sampler": ("STRING", {"default": "euler"}),
                "scheduler": ("STRING", {"default": "normal"}),
                "prompt": ("STRING", {"multiline": True, "default": ""}),
            },
            "optional": {
                "negative_prompt": ("STRING", {"multiline": True, "default": ""}),
                "loras_json": ("STRING", {"multiline": True, "default": "[]"}),
                "controlnet_stack_json": ("STRING", {"multiline": True, "default": "[]"}),
            },
        }

    RETURN_TYPES = ("STRING",)
    RETURN_NAMES = ("provenance_json",)
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(
        self,
        checkpoint,
        seed,
        steps,
        cfg,
        sampler,
        scheduler,
        prompt,
        negative_prompt="",
        loras_json="[]",
        controlnet_stack_json="[]",
    ):
        ts = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        try:
            loras = json.loads((loras_json or "[]").strip() or "[]")
        except Exception:
            loras = []
        try:
            cn = json.loads((controlnet_stack_json or "[]").strip() or "[]")
        except Exception:
            cn = []
        prov = {
            "checkpoint": (checkpoint or "").strip(),
            "loras": loras if isinstance(loras, list) else [],
            "seed": int(seed),
            "steps": int(steps),
            "cfg": float(cfg),
            "sampler": (sampler or "").strip(),
            "scheduler": (scheduler or "").strip(),
            "prompt": (prompt or "").strip(),
            "negative_prompt": (negative_prompt or "").strip(),
            "timestamp": ts,
        }
        if isinstance(cn, list) and cn:
            prov["controlnet"] = cn
        return (json.dumps(prov, ensure_ascii=False),)


NODE_CLASS_MAPPINGS["AINFTImageSHA256"] = AINFTImageSHA256
NODE_CLASS_MAPPINGS["AINFTProvenanceJSON"] = AINFTProvenanceJSON

NODE_DISPLAY_NAME_MAPPINGS["AINFTProvenanceJSON"] = "AI-NFT Provenance JSON"


class AINFTAddSubtitles:
    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "images": ("IMAGE",),
                "subtitle_text": ("STRING", {"multiline": True, "default": ""}),
            },
            "optional": {
                "bar_height_pct": ("FLOAT", {"default": 0.2, "min": 0.0, "max": 0.6}),
                "padding_px": ("INT", {"default": 24, "min": 0, "max": 200}),
                "font_size": ("INT", {"default": 36, "min": 8, "max": 128}),
                "stroke_width": ("INT", {"default": 3, "min": 0, "max": 16}),
            },
        }

    RETURN_TYPES = ("IMAGE",)
    RETURN_NAMES = ("images",)
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(self, images, subtitle_text, bar_height_pct=0.2, padding_px=24, font_size=36, stroke_width=3):
        img = _pil_from_comfy_image(images)
        out = _render_subtitles(
            img,
            subtitle_text=subtitle_text,
            bar_height_pct=float(bar_height_pct),
            padding_px=int(padding_px),
            font_size=int(font_size),
            stroke_width=int(stroke_width),
        )
        return (_comfy_from_pil(out),)


class AINFTSceneCard:
    @classmethod
    def INPUT_TYPES(cls):
        return {
            "required": {
                "images": ("IMAGE",),
                "subtitle_text": ("STRING", {"multiline": True, "default": ""}),
                "base_provenance_json": ("STRING", {"multiline": True, "default": "{}"}),
            },
            "optional": {
                "scene_meta_json": ("STRING", {"multiline": True, "default": "{}"}),
                "source_frame_images": ("IMAGE",),
                "control_pose_sha256": ("STRING", {"default": ""}),
                "control_comp_sha256": ("STRING", {"default": ""}),
                "control_depth_sha256": ("STRING", {"default": ""}),
                "control_pose_model": ("STRING", {"default": "openpose"}),
                "control_comp_model": ("STRING", {"default": "canny"}),
                "control_depth_model": ("STRING", {"default": "midas"}),
                "control_pose_weight": ("FLOAT", {"default": 1.0, "min": 0.0, "max": 2.0}),
                "control_comp_weight": ("FLOAT", {"default": 0.8, "min": 0.0, "max": 2.0}),
                "control_depth_weight": ("FLOAT", {"default": 0.6, "min": 0.0, "max": 2.0}),
                "bar_height_pct": ("FLOAT", {"default": 0.2, "min": 0.0, "max": 0.6}),
                "padding_px": ("INT", {"default": 24, "min": 0, "max": 200}),
                "font_size": ("INT", {"default": 36, "min": 8, "max": 128}),
                "stroke_width": ("INT", {"default": 3, "min": 0, "max": 16}),
            },
        }

    RETURN_TYPES = ("IMAGE", "STRING")
    RETURN_NAMES = ("images", "provenance_json")
    FUNCTION = "run"
    CATEGORY = "AI_NFT"

    def run(
        self,
        images,
        subtitle_text,
        base_provenance_json,
        scene_meta_json="{}",
        source_frame_images=None,
        control_pose_sha256="",
        control_comp_sha256="",
        control_depth_sha256="",
        control_pose_model="openpose",
        control_comp_model="canny",
        control_depth_model="midas",
        control_pose_weight=1.0,
        control_comp_weight=0.8,
        control_depth_weight=0.6,
        bar_height_pct=0.2,
        padding_px=24,
        font_size=36,
        stroke_width=3,
    ):
        base = _load_provenance(base_provenance_json)
        try:
            scene_meta = json.loads((scene_meta_json or "{}").strip() or "{}")
        except Exception:
            scene_meta = {}
        if not isinstance(scene_meta, dict):
            scene_meta = {}

        source_sha = ""
        if source_frame_images is not None:
            try:
                source_sha = _image_sha256_png(source_frame_images)
            except Exception:
                source_sha = ""

        controls = []
        if (control_pose_sha256 or "").strip():
            controls.append(
                {
                    "id": "pose",
                    "model": (control_pose_model or "").strip(),
                    "weight": float(control_pose_weight),
                    "input_image_sha256": (control_pose_sha256 or "").strip(),
                }
            )
        if (control_comp_sha256 or "").strip():
            controls.append(
                {
                    "id": "composition",
                    "model": (control_comp_model or "").strip(),
                    "weight": float(control_comp_weight),
                    "input_image_sha256": (control_comp_sha256 or "").strip(),
                }
            )
        if (control_depth_sha256 or "").strip():
            controls.append(
                {
                    "id": "depth",
                    "model": (control_depth_model or "").strip(),
                    "weight": float(control_depth_weight),
                    "input_image_sha256": (control_depth_sha256 or "").strip(),
                }
            )

        # Render card image.
        img = _pil_from_comfy_image(images)
        out = _render_subtitles(
            img,
            subtitle_text=subtitle_text,
            bar_height_pct=float(bar_height_pct),
            padding_px=int(padding_px),
            font_size=int(font_size),
            stroke_width=int(stroke_width),
        )

        base["subtitle_text"] = (subtitle_text or "").strip()
        base["subtitle_style"] = {
            "bar_height_pct": float(bar_height_pct),
            "padding_px": int(padding_px),
            "font_size": int(font_size),
            "stroke_width": int(stroke_width),
        }
        if scene_meta:
            base["scene_meta"] = scene_meta
        if source_sha:
            base["source_frame_sha256"] = source_sha
        if controls:
            base["controls"] = controls

        return (_comfy_from_pil(out), json.dumps(base, ensure_ascii=False))


NODE_CLASS_MAPPINGS["AINFTAddSubtitles"] = AINFTAddSubtitles
NODE_CLASS_MAPPINGS["AINFTSceneCard"] = AINFTSceneCard
