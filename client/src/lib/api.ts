import type {
  Health,
  Point,
  Quality,
  Route,
  Scenario,
  ScenarioCreated,
  ScenarioParams,
  ScenarioState,
  Trip,
} from './types';

const base = '/api';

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
    try {
      const body = (await response.json()) as { error?: { message?: string } };
      message = body.error?.message ?? message;
    } catch {
      // ignore non-JSON errors
    }
    throw new Error(message);
  }

  return (await response.json()) as T;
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
  state: (id: string, at?: string) =>
    request<ScenarioState>(`/scenarios/${id}/state${at ? `?t=${encodeURIComponent(at)}` : ''}`),
  quality: (id: string) => request<Quality>(`/scenarios/${id}/quality`),
  trips: (scenarioID?: string) =>
    request<Trip[]>(`/trips${scenarioID ? `?scenario_id=${encodeURIComponent(scenarioID)}` : ''}`),
  trip: (id: string) => request<Trip>(`/trips/${id}`),
  tripPoints: (id: string) => request<Point[]>(`/trips/${id}/points`),
  reportURL: (scenarioID: string, format: 'json' | 'csv') =>
    `${base}/reports/trips${format === 'csv' ? '.csv' : ''}?scenario_id=${encodeURIComponent(scenarioID)}`,
};

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : 'Неизвестная ошибка';
}
