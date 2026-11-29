import type { Point, Route, Stop } from './types';

/** Совпадение остановок разных маршрутов: один и тот же физический пункт. */
const SAME_POINT_M = 45;
const SAME_NAME_M = 700;

export type StopRef = Pick<Stop, 'id' | 'name' | 'lon' | 'lat'>;

function distanceM(lon1: number, lat1: number, lon2: number, lat2: number): number {
  const midLat = ((lat1 + lat2) / 2) * (Math.PI / 180);
  const dx = (lon2 - lon1) * 111_320 * Math.cos(midLat);
  const dy = (lat2 - lat1) * 110_540;
  return Math.hypot(dx, dy);
}

function normalizeName(name: string): string {
  return name
    .trim()
    .toLowerCase()
    .replace(/[«»"'`]/g, '')
    .replace(/\s+/g, ' ');
}

export function sameStop(candidate: StopRef, stop: StopRef): boolean {
  if (candidate.id === stop.id) {
    return true;
  }
  const distance = distanceM(candidate.lon, candidate.lat, stop.lon, stop.lat);
  if (distance <= SAME_POINT_M) {
    return true;
  }
  return normalizeName(candidate.name) === normalizeName(stop.name) && distance <= SAME_NAME_M;
}

/** Маршруты, которые проходят через эту остановку (в любом направлении). */
export function routeIDsServingStop(routes: Route[], stop: StopRef): Set<string> {
  const ids = new Set<string>();
  for (const route of routes) {
    if (route.stops.some((candidate) => sameStop(candidate, stop))) {
      ids.add(route.id);
    }
  }
  return ids;
}

/**
 * Автобусы, которые ходят через остановку. Это не «кто сейчас рядом», а весь
 * подвижной состав маршрутов, где остановка есть: так оператор видит, какие
 * номера пересекаются на этом пункте.
 */
export function busesServingStop(routes: Route[], buses: Point[], stop: StopRef): Point[] {
  const routeIDs = routeIDsServingStop(routes, stop);
  return buses
    .filter((bus) => bus.route_id !== undefined && routeIDs.has(bus.route_id))
    .sort((a, b) => a.vehicle_id.localeCompare(b.vehicle_id, 'ru', { numeric: true }));
}
