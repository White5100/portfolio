#!/usr/bin/env python3
"""Encode the local OSM basemap into progressive AVIF variants.

The demo ships a light OSM snapshot (no runtime tiles). ``fetch-map-tiles.py``
prefetches the wide z13 image; the central z14 patch is kept in the repository
as ``surgut-detail.webp``. This script writes two AVIF sizes for each layer into
``client/public/map``:

* ``<name>-low.avif`` — small, heavily compressed placeholder painted at once;
* ``<name>.avif`` — full-quality image, loaded in the background.

Both variants come from the same source, so roads, labels and objects keep
exactly the same position while the sharp image replaces the placeholder.

Usage (from the repository root):

    python scripts/build-map-assets.py

Requires Pillow with AVIF support: ``pip install pillow pillow-avif-plugin``.
"""

from __future__ import annotations

from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "demo" / "map-source"
TARGET = ROOT / "client" / "public" / "map"

# Full-quality settings and the placeholder size for each layer.
LAYERS = {
    "surgut-network": {"quality": 60, "low_width": 1280, "low_quality": 42},
    "surgut-detail": {"quality": 54, "low_width": 1600, "low_quality": 42},
}


def save_avif(image: Image.Image, path: Path, quality: int) -> None:
    image.save(path, format="AVIF", quality=quality, speed=6)
    print(
        f"{path.relative_to(ROOT)}: {image.width}x{image.height}, "
        f"{path.stat().st_size // 1024} KiB"
    )


def main() -> None:
    TARGET.mkdir(parents=True, exist_ok=True)
    for name, options in LAYERS.items():
        source = SOURCE / f"{name}.webp"
        if not source.exists():
            raise SystemExit(f"missing source image: {source}")
        image = Image.open(source).convert("RGB")
        save_avif(image, TARGET / f"{name}.avif", options["quality"])

        width = min(options["low_width"], image.width)
        height = round(image.height * width / image.width)
        low = image.resize((width, height), Image.LANCZOS)
        save_avif(low, TARGET / f"{name}-low.avif", options["low_quality"])


if __name__ == "__main__":
    main()
