import type { components } from './api-schema';

// API shapes come from api/openapi.yaml. Regenerate with `bun run gen:api`;
// do not copy these fields by hand, otherwise client and server drift again.
type Schemas = components['schemas'];

export type Stop = Schemas['Stop'];
export type Schedule = Schemas['Schedule'];

/** The contract types geometry as number[][]; the client relies on lon/lat pairs. */
export type Route = Omit<Schemas['Route'], 'geometry'> & {
  geometry: [number, number][];
};

// Defaults are applied by the simulator, so a request may omit them even
// though openapi-typescript marks every defaulted property as required.
type ScenarioParamsSchema = Schemas['ScenarioParams'];
type OptionalScenarioParams =
  | 'name'
  | 'incident_count'
  | 'deviation_m'
  | 'deviation_s'
  | 'gps_interval_s'
  | 'gps_loss_s'
  | 'outlier_m'
  | 'delay_s'
  | 'gps_drop_pct';
export type ScenarioParams = Omit<ScenarioParamsSchema, OptionalScenarioParams> &
  Partial<Pick<ScenarioParamsSchema, OptionalScenarioParams>>;

/** Stored params may omit fields whose defaults the simulator applies at run time. */
export type Scenario = Omit<Schemas['Scenario'], 'params'> & { params: ScenarioParams };
export type ScenarioCreated = Schemas['ScenarioCreated'];

export type Point = Schemas['Point'];
export type ScenarioState = Schemas['ScenarioState'];

export type EventItem = Schemas['Event'];
export type EventType = EventItem['type'];

export type TripMetrics = Schemas['TripMetrics'];
export type Trip = Schemas['Trip'];
export type Quality = Schemas['Quality'];
export type RecheckResult = Schemas['RecheckResult'];

export type ImportPoint = Schemas['ImportTrackRequest']['points'][number];
export type ImportResult = Schemas['ImportTrackResult'];

export type Health = Schemas['Health'];

/** Local static map overlay, not part of the public API contract. */
export interface TrafficLight {
  id: string;
  lat: number;
  lon: number;
}
