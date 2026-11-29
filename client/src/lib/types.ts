import type { components } from './api-schema';

export interface Stop {
  id: string;
  name: string;
  lon: number;
  lat: number;
  seq: number;
  scheduled_offset_s: number;
}

/** Incident type is owned by the OpenAPI contract, not duplicated by hand. */
export type EventType = NonNullable<components['schemas']['Event']['type']>;

export interface Schedule {
  trip_id: string;
  direction: string;
  start_time: string;
  interval_s: number;
}

/** User-defined checkpoint (acceptance criterion A). */
export interface ControlPoint {
  id: string;
  name: string;
  lon: number;
  lat: number;
  seq: number;
  scheduled_offset_s: number;
}

export interface Route {
  id: string;
  name: string;
  direction?: 'forward' | 'reverse' | 'loop' | '';
  geometry: [number, number][];
  stops: Stop[];
  control_points?: ControlPoint[];
  schedule: Schedule[];
}

export interface ScenarioParams {
  name: string;
  bus_count: number;
  bus_counts?: Record<string, number>;
  route_ids: string[];
  events: EventType[];
  incident_count?: number;
  seed: number;
  duration_s: number;
  deviation_m?: number;
  deviation_s?: number;
  gps_interval_s?: number;
  gps_interval_min_s?: number;
  gps_interval_max_s?: number;
  gps_loss_s?: number;
  outlier_m?: number;
  delay_s?: number;
  gps_drop_pct?: number;
}

export interface Scenario {
  id: string;
  name: string;
  params: ScenarioParams;
  seed: number;
  status: string;
  ground_truth: EventItem[];
  created_at: string;
}

export interface ScenarioCreated {
  id: string;
  name: string;
  status: string;
  bus_count: number;
  points: number;
  ground_truth_count: number;
}

/** One row of an uploaded GPS track. */
export interface ImportPoint {
  ts: string;
  lat: number;
  lon: number;
  speed_kmh?: number;
  course?: number;
  trip_id?: string;
  vehicle_id?: string;
}

export interface ImportResult {
  id: string;
  name: string;
  status: string;
  route_id: string;
  vehicle_id: string;
  vehicles?: number;
  trips?: number;
  points: number;
  duration_s: number;
  ground_truth_count: number;
}

export interface Point {
  vehicle_id: string;
  route_id?: string;
  ts: string;
  lat: number;
  lon: number;
  speed_kmh: number;
  course: number;
  outlier?: boolean;
}

export interface ScenarioState {
  scenario_id: string;
  status: string;
  ts: string;
  buses: Point[];
}

export interface EventItem {
  type: EventType;
  vehicle_id: string;
  start_ts: string;
  end_ts: string;
  duration_s: number;
  max_distance_m: number;
  cause?: string;
  segment?: Record<string, unknown>;
  severity: 'info' | 'warning' | 'critical';
  ground_truth: boolean;
  visual_only?: boolean;
  detected: boolean;
  explanation: string;
  evidence?: Record<string, unknown>;
}

export interface TripMetrics {
  stops_passed_pct: number;
  stops_passed?: number;
  stops_total?: number;
  stops_in_time?: number;
  avg_delay_s: number;
  max_deviation_m: number;
  events_count: number;
  on_time_pct: number;
}

/** One acceptance criterion with its threshold and the observed value. */
export interface RuleCheck {
  enabled: boolean;
  applicable: boolean;
  ok: boolean;
  threshold?: number;
  actual?: number;
  passed?: number;
  total?: number;
  in_time?: number;
  violations?: string[];
}

export interface VerdictRules {
  combine: 'or' | 'and';
  early_tolerance_s: number;
  late_tolerance_s: number;
  stop_radius_m: number;
  control_point_radius_m: number;
  deviation: RuleCheck;
  control_points: RuleCheck;
  stops: RuleCheck;
}

export interface Trip {
  id: string;
  scenario_id: string;
  route_id: string;
  vehicle_id: string;
  scheduled_start: string;
  actual_start: string;
  actual_end: string;
  verdict: 'pass' | 'fail';
  reasons: string[];
  metrics: TripMetrics;
  rules?: VerdictRules;
  events?: EventItem[];
}

export interface Quality {
  scenario_id: string;
  precision: number;
  recall: number;
  f1: number;
  matched: number;
  missed: number;
  false_positives: number;
  ground_truth: number;
  detected: number;
}

/** Optional rule overrides for a what-if recompute. */
export interface VerdictThresholds {
  deviation_threshold_m?: number;
  min_duration_s?: number;
  gps_gap_s?: number;
  stop_radius_m?: number;
  control_point_radius_m?: number;
  schedule_tolerance_s?: number;
  schedule_early_s?: number;
  stops_threshold_pct?: number;
  control_points_enabled?: boolean;
  stops_enabled?: boolean;
  combine_mode?: 'or' | 'and';
}

/** Rules that were actually applied to the recomputed scenario. */
export interface AppliedRules {
  deviation_threshold_m: number;
  min_duration_s: number;
  gps_gap_s: number;
  stop_radius_m: number;
  control_point_radius_m: number;
  schedule_tolerance_s: number;
  schedule_early_s: number;
  stops_threshold_pct: number;
  control_points_enabled: boolean;
  stops_enabled: boolean;
  combine_mode: 'or' | 'and';
}

/** Result of a what-if recompute with different rule thresholds. */
export interface RecheckResult {
  scenario_id: string;
  quality: Quality;
  trips_pass: number;
  trips_fail: number;
  events: number;
  config: AppliedRules;
}

export interface Health {
  service: string;
  status: string;
  version: string;
  commit: string;
  downstream?: Record<string, { status: string; db?: string; error?: string }>;
}

/** Problem stretch between two stops, aggregated from the scenario events. */
export interface Hotspot {
  route_id: string;
  from_seq: number;
  to_seq: number;
  from_stop: string;
  to_stop: string;
  count: number;
  critical: number;
  types: string[];
}
