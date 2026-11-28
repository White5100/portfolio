#!/usr/bin/env python3
"""Build the dark 2GIS-like basemap and its AVIF placeholders.

The demo ships a local raster basemap (no runtime tiles). This script takes the
prefetched OSM snapshots from ``demo/map-source``, recolors them into a dark
palette and writes two AVIF variants into ``client/public/map``:

* ``<name>.avif`` — full-quality image, loaded in the background;
* ``<name>-low.avif`` — small, heavily compressed placeholder shown at once.

Usage (from the repository root):

    python scripts/build-map-assets.py

Requires Pillow with AVIF support: ``pip install pillow pillow-avif-plugin``.
"""

from __future__ import annotations

from pathlib import Path

import numpy as np
from PIL import Image

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "demo" / "map-source"
TARGET = ROOT / "client" / "public" / "map"

PALETTE = {
    "land_dark": (0x19, 0x1E, 0x27),
    "land_light": (0x3A, 0x41, 0x4D),
    "ink_dark": (0x8A, 0x93, 0xA1),
    "ink_light": (0xC2, 0xCA, 0xD7),
    "water_dark": (0x10, 0x21, 0x34),
    "water_light": (0x14, 0x2C, 0x43),
    "green_dark": (0x1E, 0x2A, 0x20),
    "green_light": (0x1E, 0x2A, 0x20),
    "warm_dark": (0x4F, 0x52, 0x57),
    "warm_light": (0x6F, 0x73, 0x7B),
}

# Full-quality width and the placeholder width for each layer.
LAYERS = {
    "surgut-network": {"quality": 58, "low_width": 1280, "low_quality": 42},
    "surgut-wide": {"quality": 52, "low_width": 1024, "low_quality": 40},
    "surgut-detail": {"quality": 54, "low_width": 1600, "low_quality": 42},
}


def lerp(a: tuple[int, int, int], b: tuple[int, int, int], t: np.ndarray) -> np.ndarray:
    start = np.array(a, dtype=np.float32) / 255.0
    end = np.array(b, dtype=np.float32) / 255.0
    return start + (end - start) * t[..., None]


def recolor_strip(rgb: np.ndarray) -> np.ndarray:
    """Map one strip of OSM Carto pixels to the dark palette."""
    rgb = rgb.astype(np.float32) / 255.0
    r, g, b = rgb[..., 0], rgb[..., 1], rgb[..., 2]
    high = rgb.max(2)
    low = rgb.min(2)
    delta = high - low
    sat = np.where(high > 0, delta / np.maximum(high, 1e-6), 0)

    hue = np.zeros_like(high)
    colored = delta > 1e-6
    idx = colored & (high == r)
    hue[idx] = ((g[idx] - b[idx]) / delta[idx]) % 6
    idx = colored & (high == g)
    hue[idx] = (b[idx] - r[idx]) / delta[idx] + 2
    idx = colored & (high == b)
    hue[idx] = (r[idx] - g[idx]) / delta[idx] + 4
    hue = hue / 6

    # Pale land and white roads differ mostly in brightness; keep that relation
    # but compress it into a narrow dark band and let roads stay readable.
    tone = np.clip((high - 0.895) / 0.105, 0, 1) ** 1.35
    out = lerp(PALETTE["land_dark"], PALETTE["land_light"], tone)

    warm = (sat > 0.18) & ((hue < 0.14) | (hue > 0.94)) & (high > 0.6)
    water = (sat > 0.10) & (hue > 0.44) & (hue < 0.64)
    green = (sat > 0.10) & (hue > 0.16) & (hue < 0.46) & ~water
    ink = (sat < 0.30) & (high < 0.40)

    out[warm] = lerp(PALETTE["warm_dark"], PALETTE["warm_light"], tone)[warm]
    out[green] = lerp(PALETTE["green_dark"], PALETTE["green_light"], tone)[green]
    out[water] = lerp(
        PALETTE["water_dark"], PALETTE["water_light"], np.clip(high / 0.9, 0, 1)
    )[water]
    ink_tone = np.clip(high / 0.55, 0, 1)
    out[ink] = lerp(PALETTE["ink_dark"], PALETTE["ink_light"], ink_tone)[ink]

    return np.clip(out * 255, 0, 255).astype(np.uint8)


def recolor(image: Image.Image) -> Image.Image:
    pixels = np.asarray(image.convert("RGB"))
    result = np.empty_like(pixels)
    strip = 512
    for top in range(0, pixels.shape[0], strip):
        result[top : top + strip] = recolor_strip(pixels[top : top + strip])
    return Image.fromarray(result)


def save_avif(image: Image.Image, path: Path, quality: int) -> None:
    image.save(path, format="AVIF", quality=quality, speed=6)
    print(f"{path.relative_to(ROOT)}: {image.width}x{image.height}, {path.stat().st_size // 1024} KiB")


def main() -> None:
    TARGET.mkdir(parents=True, exist_ok=True)
    for name, options in LAYERS.items():
        source = SOURCE / f"{name}.webp"
        if not source.exists():
            raise SystemExit(f"missing source image: {source}")
        dark = recolor(Image.open(source))
        save_avif(dark, TARGET / f"{name}.avif", options["quality"])

        width = min(options["low_width"], dark.width)
        height = round(dark.height * width / dark.width)
        low = dark.resize((width, height), Image.LANCZOS)
        save_avif(low, TARGET / f"{name}-low.avif", options["low_quality"])


if __name__ == "__main__":
    main()
