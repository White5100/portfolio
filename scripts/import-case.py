#!/usr/bin/env python3
"""Convert the case bundle (two WKT geometries, stop CSV, schedule XLS) into
RouteProof route JSON files.

The customer sends:
  - geometry_forward (LINESTRING).json   WKT LINESTRING in lon lat order
  - geometry_reverse (LINESTRING).json
  - op_coordinates.csv                   direction,point_order,name,latitude,longitude,...
  - Расписание.xls                       BIFF8, stops + dwell + arrival times

The output is two route records (forward/reverse) in the same shape as
demo/routes/*.json. They can be loaded with POST /api/routes:

  curl -X POST "$BASE/api/routes" -H 'Content-Type: application/json' \
       --data-binary @out/case-2-forward.json

The XLS reader is intentionally self-contained (OLE + BIFF8) because common
libraries reject this file; it only needs the stdlib and `olefile` if the
schedule is an XLS. Pass --schedule-json to skip the XLS.
"""

from __future__ import annotations

import argparse
import csv
import json
import math
import re
import struct
import sys
import zipfile
from pathlib import Path

try:
    import olefile
except ImportError:  # pragma: no cover - only needed for the XLS path
    olefile = None


def parse_wkt(path: Path) -> list[tuple[float, float]]:
    raw = path.read_text(encoding="utf-8-sig").strip()
    start, end = raw.find("("), raw.rfind(")")
    if not raw.upper().startswith("LINESTRING") or start < 0 or end <= start:
        raise SystemExit(f"{path}: expected a WKT LINESTRING")
    points = []
    for chunk in raw[start + 1 : end].split(","):
        parts = chunk.split()
        if len(parts) < 2:
            raise SystemExit(f"{path}: bad point {chunk!r}")
        points.append((float(parts[0]), float(parts[1])))  # lon, lat
    if len(points) < 2:
        raise SystemExit(f"{path}: fewer than two points")
    return points


def haversine(a: tuple[float, float], b: tuple[float, float]) -> float:
    r = 6371000.0
    lat1, lon1 = math.radians(a[1]), math.radians(a[0])
    lat2, lon2 = math.radians(b[1]), math.radians(b[0])
    dlat, dlon = lat2 - lat1, lon2 - lon1
    h = math.sin(dlat / 2) ** 2 + math.cos(lat1) * math.cos(lat2) * math.sin(dlon / 2) ** 2
    return 2 * r * math.asin(math.sqrt(h))


def distance_to_route(point: tuple[float, float], route: list[tuple[float, float]]) -> float:
    lat, lon = point[1], point[0]
    kx = math.cos(math.radians(lat)) * 111320.0
    ky = 110540.0
    best = float("inf")
    for (alon, alat), (blon, blat) in zip(route, route[1:]):
        px, py = (lon - alon) * kx, (lat - alat) * ky
        bx, by = (blon - alon) * kx, (blat - alat) * ky
        length = bx * bx + by * by
        t = 0.0 if length == 0 else max(0.0, min(1.0, (px * bx + py * by) / length))
        best = min(best, math.hypot(px - t * bx, py - t * by))
    return best


def read_stops(path: Path, geometries: dict[str, list[tuple[float, float]]]) -> dict[str, list[dict]]:
    rows = list(csv.DictReader(path.open(encoding="utf-8-sig", newline="")))
    if not rows:
        raise SystemExit(f"{path}: no rows")
    result: dict[str, list[dict]] = {"forward": [], "reverse": []}
    for row in rows:
        direction = (row.get("direction") or "").strip().lower()
        if direction not in result:
            continue
        a = (float(row["longitude"]), float(row["latitude"]))  # lon, lat as labelled
        b = (float(row["latitude"]), float(row["longitude"]))  # the case file is swapped
        route = geometries.get(direction, [])
        best = a
        if route:
            if distance_to_route(b, route) < distance_to_route(a, route):
                best = b
        result[direction].append(
            {
                "order": int(row["point_order"]),
                "name": (row.get("name") or "").strip(),
                "lon": best[0],
                "lat": best[1],
            }
        )
    for direction in result:
        result[direction].sort(key=lambda item: item["order"])
    return result


# --- Minimal OLE + BIFF8 reader -------------------------------------------------


def read_ole_stream(path: Path, name: str = "Workbook") -> bytes:
    if olefile is None:
        raise SystemExit("XLS import needs the 'olefile' package: pip install olefile")
    with olefile.OleFileIO(str(path)) as ole:
        return ole.openstream(name).read()


def rk_value(rk: int) -> float:
    if rk & 0x02:
        value = rk >> 2
        if value & 0x20000000:
            value -= 0x40000000
        return float(value)
    return struct.unpack("<d", struct.pack("<Q", (rk & 0xFFFFFFFC) << 32))[0]


def parse_biff(path: Path) -> list[list[str]]:
    data = read_ole_stream(path)
    records = []
    pos = 0
    while pos + 4 <= len(data):
        record_type, length = struct.unpack_from("<HH", data, pos)
        records.append((pos, record_type, data[pos + 4 : pos + 4 + length]))
        pos += 4 + length

    strings: list[str] = []
    for _, record_type, body in records:
        if record_type != 0x00FC:
            continue
        total, unique = struct.unpack_from("<II", body, 0)
        cursor = 8
        for _ in range(unique):
            cch, flags = struct.unpack_from("<HB", body, cursor)
            cursor += 3
            runs = 0
            ext = 0
            if flags & 0x08:
                runs = struct.unpack_from("<H", body, cursor)[0]
                cursor += 2
            if flags & 0x04:
                ext = struct.unpack_from("<I", body, cursor)[0]
                cursor += 4
            if flags & 0x01:
                value = body[cursor : cursor + cch * 2].decode("utf-16-le", "replace")
                cursor += cch * 2
            else:
                value = body[cursor : cursor + cch].decode("cp1251", "replace")
                cursor += cch
            cursor += runs * 4 + ext
            strings.append(value)

    sheet_offset = None
    for _, record_type, body in records:
        if record_type == 0x0085:  # BOUNDSHEET
            sheet_offset = struct.unpack_from("<I", body, 0)[0]
            break
    if sheet_offset is None:
        raise SystemExit(f"{path}: no worksheet")

    start = next(i for i, (offset, _, _) in enumerate(records) if offset == sheet_offset)
    cells: dict[tuple[int, int], str] = {}
    for _, record_type, body in records[start:]:
        if record_type == 0x000A:  # EOF
            break
        if record_type == 0x00FD:  # LABELSST
            row, col, _, index = struct.unpack_from("<HHHI", body, 0)
            cells[(row, col)] = strings[index]
        elif record_type == 0x0204:  # LABEL
            row, col, _, cch = struct.unpack_from("<HHHH", body, 0)
            flags = body[8]
            payload = body[9:]
            if flags & 0x01:
                cells[(row, col)] = payload[: cch * 2].decode("utf-16-le", "replace")
            else:
                cells[(row, col)] = payload[:cch].decode("cp1251", "replace")
        elif record_type == 0x0203:  # NUMBER
            row, col, _, value = struct.unpack_from("<HHHd", body, 0)
            cells[(row, col)] = str(value)
        elif record_type == 0x027E:  # RK
            row, col, _, rk = struct.unpack_from("<HHHI", body, 0)
            cells[(row, col)] = str(rk_value(rk))
        elif record_type == 0x00BD:  # MULRK
            row, col = struct.unpack_from("<HH", body, 0)
            count = (len(body) - 6) // 6
            for i in range(count):
                rk = struct.unpack_from("<I", body, 4 + i * 6 + 2)[0]
                cells[(row, col + i)] = str(rk_value(rk))
        elif record_type == 0x0006:  # FORMULA
            row, col, _ = struct.unpack_from("<HHH", body, 0)
            result = body[6:14]
            if result[6:8] != b"\xff\xff":
                cells[(row, col)] = str(struct.unpack("<d", result)[0])

    if not cells:
        return []
    max_row = max(row for row, _ in cells)
    max_col = max(col for _, col in cells)
    return [[cells.get((row, col), "") for col in range(max_col + 1)] for row in range(max_row + 1)]


def clock_to_seconds(value: str) -> int | None:
    value = (value or "").strip()
    if not re.fullmatch(r"\d{1,2}:\d{2}", value):
        return None
    hours, minutes = value.split(":")
    return int(hours) * 3600 + int(minutes) * 60


def read_schedule_xls(path: Path) -> dict[str, dict]:
    rows = parse_biff(path)
    result: dict[str, dict] = {}
    direction = None
    run_starts: list[int] = []
    for row in rows:
        cells = [str(cell).strip() for cell in row]
        if not any(cells):
            direction = None
            run_starts = []
            continue
        if cells[0] == "Остановка":
            direction = None
            continue
        if len(cells) > 4 and cells[4] in ("Прямое", "Обратное"):
            current = "forward" if cells[4] == "Прямое" else "reverse"
            if current not in result:
                result[current] = {"departures": [], "stops": []}
            if not result[current]["departures"]:
                times = [clock_to_seconds(cell) for cell in cells[5:] if clock_to_seconds(cell) is not None]
                result[current]["departures"] = times
            direction = current
        if direction is None or not cells[0]:
            continue
        dwell = float(cells[1]) if cells[1] else 0.0
        distance = float(cells[2]) if cells[2] else 0.0
        result[direction]["stops"].append(
            {
                "name": cells[0],
                "dwell_min": dwell,
                "distance_km": distance,
                "arrivals": [clock_to_seconds(cell) for cell in cells[5:]],
            }
        )
    return result


def read_routes_payload(path: Path) -> dict:
    if path.suffix.lower() == ".zip":
        with zipfile.ZipFile(path) as archive:
            names = [name for name in archive.namelist() if name.endswith("data/routes.json")]
            if not names:
                raise SystemExit(f"{path}: no data/routes.json in the zip")
            return json.loads(archive.read(names[0]))
    return json.loads(path.read_text(encoding="utf-8"))


def import_routes_payload(payload: dict, out_dir: Path, prefix: str) -> list[Path]:
    """Convert the RNIS routes.json (Приобье/Мегион) into route files.

    Its shape is [lat, lon] and its stops carry offset_min; both are converted
    to the RouteProof model. A route with several variants gets a suffix.
    """
    written: list[Path] = []
    for route in payload.get("routes", []):
        number = route.get("route_number", "route")
        counters: dict[str, int] = {"forward": 0, "reverse": 0}
        for variant in route.get("variants", []):
            direction = variant.get("direction", "forward")
            counters[direction] = counters.get(direction, 0) + 1
            suffix = "" if len(route.get("variants", [])) == 1 else f"-{counters[direction]}"
            route_id = f"{prefix}-{number}-{direction}{suffix}"
            shape = variant.get("shape") or []
            geometry = [[float(lon), float(lat)] for lat, lon in shape]
            stops = []
            for index, stop in enumerate(variant.get("stops", [])):
                stops.append(
                    {
                        "id": stop.get("stop_id") or f"{route_id}-{index + 1}",
                        "name": stop.get("stop_name") or f"Остановка {index + 1}",
                        "lon": float(stop["lon"]),
                        "lat": float(stop["lat"]),
                        "seq": index + 1,
                        "scheduled_offset_s": int(round(float(stop.get("offset_min", 0)) * 60)),
                    }
                )
            schedule = [
                {
                    "trip_id": f"{route_id}-{index + 1}",
                    "direction": direction,
                    "start_time": departure,
                    "interval_s": 0,
                }
                for index, departure in enumerate(variant.get("departures", []))
            ]
            warnings = []
            for stop in stops:
                distance = distance_to_route((stop["lon"], stop["lat"]), [(lon, lat) for lon, lat in geometry])
                if distance > 100:
                    warnings.append((stop["name"], distance))
            name = f"Маршрут {number} ({'прямое' if direction == 'forward' else 'обратное'})"
            if suffix:
                name += f", вариант {counters[direction]}"
            route = {
                "id": route_id,
                "name": name,
                "direction": direction,
                "geometry": geometry,
                "stops": stops,
                "schedule": schedule,
                "control_points": [],
            }
            path = out_dir / f"{route_id}.json"
            path.write_text(json.dumps(route, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
            written.append(path)
            print(f"{path}: {len(geometry)} geometry points, {len(stops)} stops, {len(schedule)} departures")
            for stop_name, distance in warnings:
                print(f"  warn: stop {stop_name!r} is {distance:.0f} m from the geometry")
    return written


def fallback_offset(distance_km: float, speed_kmh: float = 22.0) -> int:
    return int(round(distance_km / speed_kmh * 3600))


def build_route(
    route_id: str,
    name: str,
    direction: str,
    geometry: list[tuple[float, float]],
    stops: list[dict],
    schedule: dict | None,
) -> dict:
    schedule = schedule or {"departures": [], "stops": []}
    departures = schedule.get("departures") or []
    first_departure = departures[0] if departures else None
    planned = schedule.get("stops") or []
    out_stops = []
    cumulative = 0.0
    for index, stop in enumerate(stops):
        planned_stop = planned[index] if index < len(planned) else None
        if planned_stop and first_departure is not None and planned_stop["arrivals"]:
            arrival = planned_stop["arrivals"][0]
            offset = (arrival - first_departure) if arrival is not None else None
        else:
            offset = None
        if offset is None:
            offset = fallback_offset(cumulative)
        out_stops.append(
            {
                "id": f"{route_id}-{index + 1}",
                "name": stop["name"] or (planned_stop or {}).get("name", f"Остановка {index + 1}"),
                "lon": stop["lon"],
                "lat": stop["lat"],
                "seq": index + 1,
                "scheduled_offset_s": int(offset),
            }
        )
        if planned_stop:
            cumulative += planned_stop["distance_km"]
    out_schedule = []
    for index, departure in enumerate(departures):
        out_schedule.append(
            {
                "trip_id": f"{route_id}-{index + 1}",
                "direction": direction,
                "start_time": f"{departure // 3600:02d}:{(departure % 3600) // 60:02d}",
                "interval_s": 0,
            }
        )
    distance_warnings = []
    for stop in out_stops:
        distance = distance_to_route((stop["lon"], stop["lat"]), geometry)
        if distance > 100:
            distance_warnings.append((stop["name"], distance))
    return {
        "id": route_id,
        "name": name,
        "direction": direction,
        "geometry": [[lon, lat] for lon, lat in geometry],
        "stops": out_stops,
        "schedule": out_schedule,
        "control_points": [],
        "_warnings": distance_warnings,
    }


def main() -> int:
    parser = argparse.ArgumentParser(description="Convert the case bundle to RouteProof routes")
    parser.add_argument("--dir", default=".", help="directory with the case files")
    parser.add_argument("--forward", default="geometry_forward (LINESTRING).json")
    parser.add_argument("--reverse", default="geometry_reverse (LINESTRING).json")
    parser.add_argument("--stops", default="op_coordinates.csv")
    parser.add_argument("--schedule", default="Расписание.xls")
    parser.add_argument("--schedule-json", help="optional JSON with forward/reverse departures")
    parser.add_argument("--routes-json", help="RNIS routes.json or the case2-data.zip; converts its routes instead of the WKT/CSV/XLS bundle")
    parser.add_argument("--routes-prefix", default="rnis", help="id prefix for routes from --routes-json")
    parser.add_argument("--id", default="case-2")
    parser.add_argument("--name", default="Маршрут №2 (Ханты-Мансийск)")
    parser.add_argument("--out", default="demo/case-routes")
    args = parser.parse_args()

    base = Path(args.dir)
    out_dir = Path(args.out)
    out_dir.mkdir(parents=True, exist_ok=True)

    if args.routes_json:
        payload = read_routes_payload(Path(args.routes_json))
        written = import_routes_payload(payload, out_dir, args.routes_prefix)
        print()
        print("Load them with:")
        for path in written:
            print(f"  curl -X POST \"$BASE/api/routes\" -H 'Content-Type: application/json' --data-binary @{path}")
        return 0

    forward_geometry = parse_wkt(base / args.forward)
    reverse_geometry = parse_wkt(base / args.reverse)
    stops = read_stops(base / args.stops, {"forward": forward_geometry, "reverse": reverse_geometry})

    if args.schedule_json:
        payload = json.loads(Path(args.schedule_json).read_text(encoding="utf-8"))
        schedule = payload
    else:
        schedule = read_schedule_xls(base / args.schedule)

    for direction, geometry in (("forward", forward_geometry), ("reverse", reverse_geometry)):
        route_id = f"{args.id}-{direction}"
        route_name = f"{args.name} ({'прямое' if direction == 'forward' else 'обратное'})"
        route = build_route(route_id, route_name, direction, geometry, stops.get(direction, []), schedule.get(direction))
        warnings = route.pop("_warnings", [])
        path = out_dir / f"{route_id}.json"
        path.write_text(json.dumps(route, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(f"{path}: {len(route['geometry'])} geometry points, {len(route['stops'])} stops, {len(route['schedule'])} departures")
        for stop_name, distance in warnings:
            print(f"  warn: stop {stop_name!r} is {distance:.0f} m from the geometry")
    print()
    print("Load them with:")
    for direction in ("forward", "reverse"):
        print(f"  curl -X POST \"$BASE/api/routes\" -H 'Content-Type: application/json' --data-binary @{out_dir / f'{args.id}-{direction}.json'}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
