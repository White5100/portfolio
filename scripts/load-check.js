import http from 'k6/http';
import { check, sleep } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://127.0.0.1:8080';
const BUSES = Number(__ENV.BUSES || 100);
const VUS = Number(__ENV.VUS || 20);
const DURATION = __ENV.DURATION || '30s';
const ROUTE_IDS = (__ENV.ROUTE_IDS || 'route-10,route-31,route-45').split(',');

export const options = {
  scenarios: {
    state: {
      executor: 'constant-vus',
      exec: 'state',
      vus: VUS,
      duration: DURATION,
    },
    trips: {
      executor: 'constant-vus',
      exec: 'trips',
      vus: VUS,
      duration: DURATION,
      startTime: '2s',
    },
  },
  thresholds: {
    'http_req_duration{endpoint:state}': ['p(95)<300'],
    'http_req_duration{endpoint:trips}': ['p(95)<800'],
    http_req_failed: ['rate<0.01'],
  },
};

export function setup() {
  const response = http.post(
    `${BASE_URL}/api/scenarios`,
    JSON.stringify({
      name: 'load-k6',
      bus_count: BUSES,
      route_ids: ROUTE_IDS,
      events: ['deviation', 'gps_loss', 'outlier', 'delay'],
      incident_count: 4,
      seed: 42,
      duration_s: 3600,
    }),
    { headers: { 'Content-Type': 'application/json' } },
  );
  check(response, { 'scenario created': (result) => result.status === 201 });
  const scenarioID = response.json('id');
  if (!scenarioID) {
    throw new Error(`scenario was not created: HTTP ${response.status}`);
  }
  return { scenarioID, buses: BUSES };
}

export function state(data) {
  const response = http.get(`${BASE_URL}/api/scenarios/${data.scenarioID}/state`, {
    tags: { endpoint: 'state' },
  });
  check(response, {
    'state 200': (result) => result.status === 200,
    'state returns the requested fleet': (result) => {
      if (result.status !== 200) {
        return false;
      }
      try {
        const buses = result.json('buses');
        return Array.isArray(buses) && buses.length === data.buses;
      } catch {
        return false;
      }
    },
  });
  sleep(1);
}

export function trips(data) {
  const response = http.get(`${BASE_URL}/api/trips?scenario_id=${data.scenarioID}`, {
    tags: { endpoint: 'trips' },
  });
  check(response, {
    'trips 200': (result) => result.status === 200,
    'trips match the requested fleet': (result) => {
      if (result.status !== 200) {
        return false;
      }
      try {
        const trips = result.json();
        return Array.isArray(trips) && trips.length === data.buses;
      } catch {
        return false;
      }
    },
  });
  sleep(1);
}
