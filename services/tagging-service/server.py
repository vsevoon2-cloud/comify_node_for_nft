"""gRPC tagging service using Florence-2 for auto tags."""

from __future__ import annotations

import io
import logging
import os
import re
from concurrent import futures

import grpc
import requests
import torch
from PIL import Image
from transformers import AutoModelForCausalLM, AutoProcessor

from tagging.v1 import tagging_pb2, tagging_pb2_grpc

logging.basicConfig(level=logging.INFO)
log = logging.getLogger("tagging")

DEVICE = torch.device("cuda" if torch.cuda.is_available() else "cpu")
MODEL_ID = os.environ.get("FLORENCE_MODEL", "microsoft/Florence-2-base")


def _load_model():
    processor = AutoProcessor.from_pretrained(MODEL_ID, trust_remote_code=True)
    model = AutoModelForCausalLM.from_pretrained(
        MODEL_ID, trust_remote_code=True
    ).to(DEVICE)
    model.eval()
    return processor, model


PROCESSOR = None
MODEL = None


def _ensure_model():
    global PROCESSOR, MODEL
    if PROCESSOR is None or MODEL is None:
        log.info("loading Florence-2 from %s", MODEL_ID)
        PROCESSOR, MODEL = _load_model()


def _caption_to_tags(caption: str) -> list[tuple[str, float]]:
    caption = re.sub(r"\s+", " ", caption).strip()
    if not caption:
        return []
    parts = re.split(r"[,;]", caption)
    tags: list[tuple[str, float]] = []
    for p in parts:
        w = p.strip().lower()
        if len(w) < 2:
            continue
        tags.append((w, 0.85))
    if not tags:
        for w in caption.lower().split():
            if len(w) > 2:
                tags.append((w, 0.6))
    return tags[:24]


def _run_florence(image: Image.Image) -> list[tuple[str, float]]:
    _ensure_model()
    assert PROCESSOR is not None and MODEL is not None
    task = "<CAPTION>"
    raw = PROCESSOR(text=task, images=image, return_tensors="pt")
    inputs = {k: v.to(DEVICE) if hasattr(v, "to") else v for k, v in raw.items()}
    gen = MODEL.generate(
        input_ids=inputs["input_ids"],
        pixel_values=inputs["pixel_values"],
        max_new_tokens=128,
        num_beams=3,
    )
    text = PROCESSOR.batch_decode(gen, skip_special_tokens=False)[0]
    caption = ""
    try:
        parsed = PROCESSOR.post_process_generation(
            text, task=task, image_size=(image.width, image.height)
        )
        if isinstance(parsed, dict):
            caption = next(iter(parsed.values()), "") or ""
        elif isinstance(parsed, str):
            caption = parsed
        else:
            caption = str(parsed)
    except Exception:
        log.exception("post_process_generation failed; using raw decode")
        caption = PROCESSOR.batch_decode(gen, skip_special_tokens=True)[0]
    return _caption_to_tags(caption)


def _load_image(req: tagging_pb2.GenerateTagsRequest) -> Image.Image:
    src = req.WhichOneof("source")
    if src == "image_bytes":
        return Image.open(io.BytesIO(req.image_bytes)).convert("RGB")
    if src == "image_uri":
        r = requests.get(req.image_uri, timeout=120)
        r.raise_for_status()
        return Image.open(io.BytesIO(r.content)).convert("RGB")
    raise ValueError("missing image source")


class TaggingServicer(tagging_pb2_grpc.TaggingServiceServicer):
    def GenerateTags(self, request, context):
        try:
            image = _load_image(request)
            pairs = _run_florence(image)
        except Exception as e:
            log.exception("GenerateTags failed (returning empty tags): %s", e)
            return tagging_pb2.GenerateTagsResponse()

        resp = tagging_pb2.GenerateTagsResponse()
        for value, conf in pairs:
            t = resp.tags.add()
            t.value = value
            t.confidence = conf
        return resp


def serve():
    listen = os.environ.get("GRPC_LISTEN", "0.0.0.0:50053")
    if listen.startswith(":"):
        listen = "0.0.0.0" + listen
    srv = grpc.server(futures.ThreadPoolExecutor(max_workers=4))
    tagging_pb2_grpc.add_TaggingServiceServicer_to_server(TaggingServicer(), srv)
    srv.add_insecure_port(listen)
    log.info("tagging gRPC listening on %s", listen)
    srv.start()
    srv.wait_for_termination()


if __name__ == "__main__":
    serve()
