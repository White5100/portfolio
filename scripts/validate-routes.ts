import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const EXPECTED_ROUTES = 37;
const EXPECTED_STOPS = 772;
const MAX_STOP_DISTANCE_M = 60;
const MIN_STOPS_PER_ROUTE = 3;

type Point = [number, number];
type Stop = { id: string; name: string; lon: number; lat: number };
type Route = { id: string; name: string; geometry: Point[]; stops: Stop[] };

const dir = join(import.meta.dir, '..', 'demo', 'routes');
const routes: Route[] = readdirSync(dir)
  .filter((file) => file.endsWith('.json'))
  .map((file) => JSON.parse(readFileSync(join(dir, file), 'utf8')) as Route);

function distanceToSegment(lon: number, lat: number, a: Point, b: Point): number {
  const cos = Math.cos((lat * Math.PI) / 180);
  const px = (lon - a[0]) * cos;
  const py = lat - a[1];
  const bx = (b[0] - a[0]) * cos;
  const by = b[1] - a[1];
  const length = bx * bx + by * by;
  const t = length === 0 ? 0 : Math.max(0, Math.min(1, (px * bx + py * by) / length));
  return Math.hypot(px - bx * t, py - by * t) * 111320;
}

const failures: string[] = [];
const warnings: string[] = [];

if (routes.length !== EXPECTED_ROUTES) {
  failures.push(`routes: ${routes.length}, expected ${EXPECTED_ROUTES}`);
}
const stops = routes.reduce((sum, route) => sum + route.stops.length, 0);
if (stops !== EXPECTED_STOPS) {
  failures.push(`stops: ${stops}, expected ${EXPECTED_STOPS}`);
}

const ids = new Set<string>();
for (const route of routes) {
  if (ids.has(route.id)) {
    failures.push(`duplicate route id: ${route.id}`);
  }
  ids.add(route.id);
  if (route.geometry.length < 2) {
    failures.push(`${route.id}: geometry has fewer than 2 points`);
    continue;
  }
  for (const stop of route.stops) {
    let best = Number.POSITIVE_INFINITY;
    for (let i = 1; i < route.geometry.length; i += 1) {
      best = Math.min(best, distanceToSegment(stop.lon, stop.lat, route.geometry[i - 1], route.geometry[i]));
    }
    if (best > MAX_STOP_DISTANCE_M) {
      failures.push(`${route.id} ${stop.name}: ${best.toFixed(1)} m from geometry (max ${MAX_STOP_DISTANCE_M})`);
    }
  }
  if (route.stops.length < MIN_STOPS_PER_ROUTE) {
    failures.push(
      `${route.id}: ${route.stops.length} stops, expected at least ${MIN_STOPS_PER_ROUTE}`,
    );
  }
  const stopIDs = new Set<string>();
  for (const stop of route.stops) {
    if (stopIDs.has(stop.id)) {
      failures.push(`${route.id}: duplicate stop id ${stop.id}`);
    }
    stopIDs.add(stop.id);
  }
  for (let i = 1; i < route.stops.length; i += 1) {
    if (route.stops[i].scheduled_offset_s < route.stops[i - 1].scheduled_offset_s) {
      failures.push(
        `${route.id} ${route.stops[i].name}: scheduled_offset_s decreases at seq ${i + 1}`,
      );
    }
  }
}

const geometryOwners = new Map<string, string>();
for (const route of routes) {
  const key = JSON.stringify(route.geometry);
  const owner = geometryOwners.get(key);
  if (owner) {
    failures.push(`${route.id}: same geometry as ${owner}`);
  } else {
    geometryOwners.set(key, route.id);
  }
}

for (const warning of warnings) {
  process.stdout.write(`warn  ${warning}\n`);
}
for (const failure of failures) {
  process.stderr.write(`FAIL  ${failure}\n`);
}
if (failures.length > 0) {
  process.exit(1);
}
process.stdout.write(`Routes OK: ${routes.length} routes, ${stops} stops, all stops within ${MAX_STOP_DISTANCE_M} m.\n`);
