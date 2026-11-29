import type {
  ControlPoint,
  Health,
  Hotspot,
  ImportPoint,
  ImportResult,
  Point,
  Quality,
  RecheckResult,
  Route,
  Scenario,
  ScenarioCreated,
  ScenarioParams,
  ScenarioState,
  Schedule,
  Stop,
  Trip,
  VerdictThresholds,
} from './types';

const base = '/api';

/** API failure with the HTTP status and the machine-readable error code. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(message: string, status: number, code = '') {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${base}${path}`, {
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });

  if (!response.ok) {
    let message = `HTTP ${response.status}`;
    let code = '';
    try {
      const body = (await response.json()) as { error?: { message?: string; code?: string } };
      message = body.error?.message ?? message;
      code = body.error?.code ?? code;
    } catch {
      // ignore non-JSON errors
    }
    throw new ApiError(message, response.status, code);
  }

  return (await response.json()) as T;
}

// Импортированный трек приходит без ground truth; старые записи могли
// сохранить null. Приводим к массиву один раз на границе API.
function normalizeScenario(scenario: Scenario): Scenario {
  return {
    ...scenario,
    ground_truth: Array.isArray(scenario.ground_truth) ? scenario.ground_truth : [],
  };
}

export const api = {
  health: () => request<Health>('/health'),
  routes: () => request<Route[]>('/routes'),
  scenarios: async () => (await request<Scenario[]>('/scenarios')).map(normalizeScenario),
  scenario: async (id: string) => normalizeScenario(await request<Scenario>(`/scenarios/${id}`)),
  createScenario: (params: ScenarioParams) =>
    request<ScenarioCreated>('/scenarios', {
      method: 'POST',
      body: JSON.stringify(params),
    }),
  startScenario: (id: string) =>
    request<{ id: string; status: string }>(`/scenarios/${id}/start`, { method: 'POST' }),
  resetScenario: (id: string) =>
    request<{ id: string; status: string }>(`/scenarios/${id}/reset`, { method: 'POST' }),
  state: (id: string, at?: string, signal?: AbortSignal) =>
    request<ScenarioState>(`/scenarios/${id}/state${at ? `?t=${encodeURIComponent(at)}` : ''}`, {
      signal,
    }),
  importTrack: (payload: { name: string; route_id: string; points: ImportPoint[] }) =>
    request<ImportResult>('/import', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  importRoute: (payload: {
    id: string;
    name: string;
    direction?: string;
    geometry: string;
    stops?: Stop[];
    schedule?: Schedule[];
    control_points?: ControlPoint[];
  }) =>
    request<Route>('/routes', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  importCSV: (payload: {
    name: string;
    route_id: string;
    csv: string;
    vehicle_id?: string;
    timezone_offset_min?: number;
  }) =>
    request<ImportResult>('/import/csv', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  quality: (id: string) => request<Quality>(`/scenarios/${id}/quality`),
  updateControlPoints: (id: string, points: ControlPoint[]) =>
    request<{ route_id: string; control_points: ControlPoint[] }>(`/routes/${id}/control-points`, {
      method: 'PUT',
      body: JSON.stringify({ control_points: points }),
    }),
  hotspots: (id: string) => request<Hotspot[]>(`/scenarios/${id}/hotspots`),
  addIncident: (id: string, type: string) =>
    request<{ id: string; ground_truth_count: number; added: string }>(
      `/scenarios/${id}/incidents`,
      { method: 'POST', body: JSON.stringify({ type }) },
    ),
  trips: (scenarioID?: string) =>
    request<Trip[]>(`/trips${scenarioID ? `?scenario_id=${encodeURIComponent(scenarioID)}` : ''}`),
  trip: (id: string) => request<Trip>(`/trips/${id}`),
  tripPoints: (id: string) => request<Point[]>(`/trips/${id}/points`),
  recheck: (id: string, thresholds: VerdictThresholds) =>
    request<RecheckResult>(`/scenarios/${id}/recheck`, {
      method: 'POST',
      body: JSON.stringify(thresholds),
    }),
  reportURL: (scenarioID: string, format: 'json' | 'csv') =>
    `${base}/reports/trips${format === 'csv' ? '.csv' : ''}?scenario_id=${encodeURIComponent(scenarioID)}`,
};

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : 'Неизвестная ошибка';
}
