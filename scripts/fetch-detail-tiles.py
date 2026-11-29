#!/usr/bin/env python3
"""Prefetch a sharper z15 detail patch of central Surgut (build time only)."""

from __future__ import annotations

import time
import urllib.request
from pathlib import Path
from tempfile import gettempdir

from PIL import Image

ROOT = Path(__file__).resolve().parent.parent
TARGET = ROOT / "demo" / "map-source" / "surgut-detail.webp"
CACHE = Path(gettempdir()) / "routeproof-osm-tiles"

ZOOM = 15
X0, X1 = 23059, 23081
Y0, Y1 = 9268, 9287
TILE = 256
USER_AGENT = "RouteProof-demo-prefetch/1.0 (contact: niktar411@yandex.ru)"


def fetch(x: int, y: int) -> Image.Image:
    CACHE.mkdir(parents=True, exist_ok=True)
    cached = CACHE / f"{ZOOM}-{x}-{y}.png"
    if not cached.exists():
        url = f"https://tile.openstreetmap.org/{ZOOM}/{x}/{y}.png"
        request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
        last_error: Exception | None = None
        for attempt in range(4):
            try:
                with urllib.request.urlopen(request, timeout=30) as response:
                    cached.write_bytes(response.read())
                break
            except Exception as error:
                last_error = error
                time.sleep(1 + attempt)
        else:
            raise SystemExit(f"failed to download tile {x}/{y}: {last_error}")
        time.sleep(0.05)
    return Image.open(cached).convert("RGB")


def main() -> None:
    width = (X1 - X0 + 1) * TILE
    height = (Y1 - Y0 + 1) * TILE
    canvas = Image.new("RGB", (width, height))
    for x in range(X0, X1 + 1):
        for y in range(Y0, Y1 + 1):
            canvas.paste(fetch(x, y), ((x - X0) * TILE, (y - Y0) * TILE))
        print(f"row {x - X0 + 1}/{X1 - X0 + 1}")
    canvas.save(TARGET, quality=90, method=6)
    print(f"{TARGET.relative_to(ROOT)}: {canvas.width}x{canvas.height}, {TARGET.stat().st_size // 1024} KiB")


if __name__ == "__main__":
    main()
