import { describe, expect, test } from 'bun:test';
import { busesServingStop, sameStop } from './stops';
import type { Point, Route, Stop } from './types';

function stop(id: string, name: string, lon: number, lat: number): Stop {
  return { id, name, lon, lat, seq: 1, scheduled_offset_s: 0 };
}

function route(id: string, stops: Stop[]): Route {
  return { id, name: id, geometry: [], stops, schedule: [] };
}

function bus(vehicleID: string, routeID: string): Point {
  return {
    vehicle_id: vehicleID,
    route_id: routeID,
    ts: '2026-01-01T00:00:00Z',
    lat: 61.25,
    lon: 73.4,
    speed_kmh: 20,
    course: 0,
  };
}

describe('bus stop matching', () => {
  const park = stop('a-1', 'Парк', 73.4, 61.25);

  test('same physical stop across route records matches by distance or name', () => {
    expect(sameStop(stop('b-9', 'Парк', 73.4001, 61.2501), park)).toBe(true);
    expect(sameStop(stop('c-3', 'Другое имя', 73.4002, 61.2502), park)).toBe(true);
    expect(sameStop(stop('d-4', 'Парк', 73.5, 61.25), park)).toBe(false);
  });

  test('returns buses of every route that serves the stop', () => {
    const routes = [
      route('r-10', [park]),
      route('r-31', [stop('b-1', 'Парк', 73.4001, 61.2501)]),
      route('r-99', [stop('c-1', 'Рынок', 73.45, 61.26)]),
    ];
    const buses = [bus('bus-9', 'r-10'), bus('bus-1', 'r-31'), bus('bus-5', 'r-99')];
    expect(busesServingStop(routes, buses, park).map((item) => item.vehicle_id)).toEqual([
      'bus-1',
      'bus-9',
    ]);
  });
});
