import type { EventItem, Point, Stop, TrafficLight } from './types';

/** A point projected into the map SVG coordinate space. */
export type ScreenPoint = { x: number; y: number };

/** A bitmap patch placed in SVG coordinates. */
export type MapRect = { x: number; y: number; width: number; height: number };

export type RoutePath = {
  id: string;
  name: string;
  points: ScreenPoint[];
  stops: Array<Stop & ScreenPoint>;
};

export type BusMarker = Point & {
  x: number;
  y: number;
  rawX: number;
  rawY: number;
  routeX: number | null;
  routeY: number | null;
  distanceM: number;
  offRoute: boolean;
  outlier: boolean;
  forward: boolean;
};

export type IncidentSegment = {
  key: string;
  points: ScreenPoint[];
  color: string;
  label: string;
  x: number;
  y: number;
};

export type EventMarker = EventItem & ScreenPoint & { color: string };

export type TrafficLightMarker = TrafficLight & ScreenPoint;

export type ArrowMarker = { x: number; y: number; angle: number };

export type DirectedArrow = ArrowMarker & { color: string };
