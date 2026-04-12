#!/usr/bin/env python3
"""Write a minimal valid 128x128 RGB PNG (gray-blue) for Tauri bundle."""
import struct
import zlib
from pathlib import Path


def _chunk(tag: bytes, data: bytes) -> bytes:
    crc = zlib.crc32(tag + data) & 0xFFFFFFFF
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", crc)


def make_png(w: int, h: int) -> bytes:
    rgb = bytes([100, 108, 128])
    rows = [b"\x00" + rgb * w for _ in range(h)]
    raw = b"".join(rows)
    compressed = zlib.compress(raw, 9)
    return (
        b"\x89PNG\r\n\x1a\n"
        + _chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
        + _chunk(b"IDAT", compressed)
        + _chunk(b"IEND", b"")
    )


def main() -> None:
    out_dir = Path(__file__).resolve().parent.parent / "src-tauri" / "icons"
    out_dir.mkdir(parents=True, exist_ok=True)
    (out_dir / "32x32.png").write_bytes(make_png(32, 32))
    p128 = make_png(128, 128)
    (out_dir / "128x128.png").write_bytes(p128)
    (out_dir / "icon.png").write_bytes(p128)
    try:
        from PIL import Image
        import io

        img = Image.open(io.BytesIO(p128)).convert("RGBA")
        img.save(out_dir / "icon.ico", format="ICO", sizes=[(32, 32), (48, 48), (128, 128)])
    except ImportError:
        pass


if __name__ == "__main__":
    main()
