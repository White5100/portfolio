import type {
  Health,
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
  TrafficLight,
  Trip,
} from './types';

const base = '/api';
// A screen must not stay in "loading" forever when a service accepts the
// connection and never answers. Exposed so tests do not wait 15 seconds.
export const apiConfig = { timeoutMs: 15_000 };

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
  const controller = new AbortController();
  const timeout = setTimeout(() => {
    controller.abort(new DOMException('Request timed out', 'TimeoutError'));
  }, apiConfig.timeoutMs);
  // A caller signal (for example the polling canceller) still aborts the
  // request, while the timeout prevents an endless wait on its own.
  const external = init?.signal;
  const forwardAbort = (): void => controller.abort(external?.reason);
  if (external) {
    if (external.aborted) {
      forwardAbort();
    } else {
      external.addEventListener('abort', forwardAbort, { once: true });
    }
  }

  try {
    const response = await fetch(`${base}${path}`, {
      ...init,
      headers: {
        'Content-Type': 'application/json',
        ...(init?.headers ?? {}),
      },
      signal: controller.signal,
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
  } finally {
    clearTimeout(timeout);
    external?.removeEventListener('abort', forwardAbort);
  }
}

/** Load the local traffic-light overlay. It is a static asset, not an API
 * endpoint, but it still goes through this module so components never call
 * `fetch` directly. */
export async function loadTrafficLights(): Promise<TrafficLight[]> {
  const response = await fetch('/data/traffic-lights.json', {
    signal: AbortSignal.timeout(apiConfig.timeoutMs),
  });
  if (!response.ok) {
    return [];
  }
  const data: unknown = await response.json();
  if (!Array.isArray(data)) {
    return [];
  }
  return data.filter(
    (item): item is TrafficLight =>
      typeof item === 'object' &&
      item !== null &&
      typeof (item as TrafficLight).id === 'string' &&
      typeof (item as TrafficLight).lat === 'number' &&
      typeof (item as TrafficLight).lon === 'number',
  );
}

export const api = {
  health: () => request<Health>('/health'),
  routes: () => request<Route[]>('/routes'),
  scenarios: () => request<Scenario[]>('/scenarios'),
  scenario: (id: string) => request<Scenario>(`/scenarios/${id}`),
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
  quality: (id: string) => request<Quality>(`/scenarios/${id}/quality`),
  trips: (scenarioID?: string) =>
    request<Trip[]>(`/trips${scenarioID ? `?scenario_id=${encodeURIComponent(scenarioID)}` : ''}`),
  trip: (id: string) => request<Trip>(`/trips/${id}`),
  tripPoints: (id: string) => request<Point[]>(`/trips/${id}/points`),
  recheck: (id: string, thresholds: Record<string, number>) =>
    request<RecheckResult>(`/scenarios/${id}/recheck`, {
      method: 'POST',
      body: JSON.stringify(thresholds),
    }),
  reportURL: (scenarioID: string, format: 'json' | 'csv') =>
    `${base}/reports/trips${format === 'csv' ? '.csv' : ''}?scenario_id=${encodeURIComponent(scenarioID)}`,
};

export function errorMessage(error: unknown): string {
  if (error instanceof Error && error.name === 'TimeoutError') {
    return 'Превышено время ожидания ответа';
  }
  return error instanceof Error ? error.message : 'Неизвестная ошибка';
}
