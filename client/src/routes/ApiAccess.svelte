<script lang="ts">
  import { onMount } from 'svelte';
  import ErrorBanner from '../components/ErrorBanner.svelte';
  import { api, errorMessage } from '../lib/api';
  import { copy } from '../lib/i18n';
  import type { Health, Route, Scenario, ScenarioCreated } from '../lib/types';

  let health = $state<Health | null>(null);
  let routes = $state<Route[]>([]);
  let scenarios = $state<Scenario[]>([]);
  let latest = $state('');
  let loading = $state(true);
  let error = $state('');
  let creating = $state(false);
  let created = $state<ScenarioCreated | null>(null);
  let copied = $state('');

  const endpoints = [
    { method: 'GET', path: '/api/health', text: 'Health и commit' },
    { method: 'GET', path: '/api/routes', text: 'Маршруты и остановки' },
    { method: 'GET', path: '/api/scenarios', text: 'Список сценариев' },
    { method: 'POST', path: '/api/scenarios', text: 'Создать сценарий' },
    { method: 'GET', path: '/api/scenarios/{id}/state', text: 'Позиции автобусов' },
    { method: 'GET', path: '/api/trips?scenario_id={id}', text: 'Рейсы и вердикты' },
    { method: 'GET', path: '/api/reports/trips.csv?scenario_id={id}', text: 'CSV-отчёт' },
  ];

  // Примеры должны работать и на локальном стенде, и в проде.
  const origin = typeof location === 'undefined' ? 'https://cool-domain.online' : location.origin;
  const curlExample = `curl ${origin}/api/health
curl ${origin}/api/routes
curl "${origin}/api/scenarios"
curl -X POST ${origin}/api/scenarios \\
  -H "Content-Type: application/json" \\
  -d '{"name":"demo","bus_count":100,"route_ids":["route-10"],"events":["deviation"],"incident_count":1,"seed":42,"duration_s":3600}'`;

  async function copyText(text: string, key: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(text);
      copied = key;
      setTimeout(() => {
        if (copied === key) copied = '';
      }, 1500);
    } catch {
      copied = '';
    }
  }

  onMount(() => {
    void load();
  });

  async function load(): Promise<void> {
    loading = true;
    error = '';
    try {
      const [h, r, s] = await Promise.all([api.health(), api.routes(), api.scenarios()]);
      health = h;
      routes = r;
      scenarios = s;
      latest = s[0]?.id ?? '';
    } catch (caught) {
      error = errorMessage(caught);
    } finally {
      loading = false;
    }
  }

  async function simulate(): Promise<void> {
    creating = true;
    error = '';
    created = null;
    try {
      created = await api.createScenario({
        name: 'api-demo',
        bus_count: 100,
        route_ids: routes.map((route) => route.id),
        events: ['deviation', 'gps_loss', 'outlier', 'delay'],
        seed: 42,
        duration_s: 3600,
        gps_drop_pct: 2,
      });
    } catch (caught) {
      error = errorMessage(caught);
    } finally {
      creating = false;
    }
  }
</script>

<section class="space-y-4">
  <header>
    <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.api.title}</h1>
    <p class="mt-1 text-sm text-muted">{copy.api.subtitle}</p>
  </header>

  {#if error}
    <ErrorBanner message={error} tone="danger" onretry={() => void load()} />
  {/if}

  <div class="grid gap-3 sm:grid-cols-3">
    <div class="rounded-xl border border-border bg-surface p-4">
      <div class="text-[11px] uppercase tracking-wide text-muted">{copy.api.status}</div>
      <div class="mt-1 flex items-center gap-2 text-sm font-medium">
        <span class={`h-2 w-2 rounded-full ${health?.status === 'ok' ? 'bg-success' : 'bg-warning'}`}></span>
        {loading ? copy.common.loading : health?.status === 'ok' ? copy.api.online : copy.api.offline}
      </div>
      <div class="mt-1 font-mono text-[11px] text-muted">{health?.commit ?? '—'}</div>
    </div>
    <div class="rounded-xl border border-border bg-surface p-4">
      <div class="text-[11px] uppercase tracking-wide text-muted">{copy.api.routesCount}</div>
      <div class="mt-1 text-2xl font-semibold tabular-nums">{routes.length}</div>
    </div>
    <div class="rounded-xl border border-border bg-surface p-4">
      <div class="text-[11px] uppercase tracking-wide text-muted">{copy.api.scenariosCount}</div>
      <div class="mt-1 text-2xl font-semibold tabular-nums">{scenarios.length}</div>
      <div class="mt-1 truncate font-mono text-[11px] text-muted">{latest || '—'}</div>
    </div>
  </div>

  <div class="rounded-xl border border-border bg-surface p-4">
    <h2 class="text-sm font-semibold">{copy.api.download}</h2>
    <div class="mt-3 flex flex-wrap gap-2">
      <a class="rounded-lg border border-border bg-surface-2 px-3 py-2 text-xs text-text hover:bg-surface" href="/api/routes" download="routes.json">{copy.api.routesJson}</a>
      <a class="rounded-lg border border-border bg-surface-2 px-3 py-2 text-xs text-text hover:bg-surface" href="/api/scenarios" download="scenarios.json">{copy.api.scenariosJson}</a>
      <a class="rounded-lg border border-border bg-surface-2 px-3 py-2 text-xs text-text hover:bg-surface" href="/api/trips" download="trips.json">{copy.api.tripsJson}</a>
      {#if latest}
        <a class="rounded-lg border border-border bg-surface-2 px-3 py-2 text-xs text-text hover:bg-surface" href={api.reportURL(latest, 'csv')}>{copy.api.csv}</a>
        <a class="rounded-lg border border-border bg-surface-2 px-3 py-2 text-xs text-text hover:bg-surface" href={api.reportURL(latest, 'json')}>{copy.api.json}</a>
      {/if}
      <a class="rounded-lg border border-border bg-surface-2 px-3 py-2 text-xs text-text hover:bg-surface" href="/api/health" target="_blank" rel="noopener noreferrer">{copy.api.health}</a>
    </div>
  </div>

  <div class="rounded-xl border border-border bg-surface p-4">
    <h2 class="text-sm font-semibold">{copy.api.endpoints}</h2>
    <div class="scroll-visible mt-3 overflow-x-auto">
      <table class="w-full min-w-[560px] text-left text-xs">
        <thead class="text-muted">
          <tr class="border-b border-border">
            <th class="px-2 py-2 font-medium">{copy.api.method}</th>
            <th class="px-2 py-2 font-medium">{copy.api.path}</th>
            <th class="px-2 py-2 font-medium">{copy.api.purpose}</th>
            <th class="px-2 py-2 font-medium"></th>
          </tr>
        </thead>
        <tbody>
          {#each endpoints as endpoint}
            <tr class="border-b border-border/60 last:border-0">
              <td class="px-2 py-2">
                <span
                  class={`rounded px-1.5 py-0.5 font-mono text-[10px] ${
                    endpoint.method === 'GET'
                      ? 'bg-success/10 text-success'
                      : 'bg-warning/10 text-warning'
                  }`}
                >
                  {endpoint.method}
                </span>
              </td>
              <td class="px-2 py-2 font-mono text-[11px] whitespace-nowrap text-text">{endpoint.path}</td>
              <td class="px-2 py-2 text-muted">{endpoint.text}</td>
              <td class="px-2 py-2 text-right">
                <button
                  type="button"
                  class="rounded border border-border px-2 py-1.5 text-[10px] text-muted hover:text-text"
                  onclick={() => void copyText(`${origin}${endpoint.path}`, endpoint.path)}
                >
                  {copied === endpoint.path ? copy.api.copied : copy.api.copy}
                </button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>

  <div class="rounded-xl border border-border bg-surface p-4">
    <h2 class="text-sm font-semibold">{copy.api.simulate}</h2>
    <p class="mt-1 text-xs text-muted">{copy.api.simulateHint}</p>
    <button
      type="button"
      class="mt-3 rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white transition hover:bg-accent/90 disabled:opacity-50"
      onclick={() => void simulate()}
      disabled={creating || routes.length === 0}
    >
      {creating ? copy.api.creating : copy.api.simulateButton}
    </button>
    {#if created}
      <div class="mt-3 rounded-lg border border-success/40 bg-success/10 p-3 text-xs">
        <p class="font-medium text-success">{copy.api.created}: {created.id}</p>
        <p class="mt-1 text-muted">{created.bus_count} {copy.api.buses}, {created.points} {copy.api.points}</p>
        <a class="mt-2 inline-block text-accent underline underline-offset-2" href="#/">{copy.api.openLive}</a>
      </div>
    {/if}
  </div>

  <div class="rounded-xl border border-border bg-surface p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="text-sm font-semibold">{copy.api.examples}</h2>
      <button
        type="button"
        class="rounded border border-border px-2 py-1 text-[11px] text-muted hover:text-text"
        onclick={() => void copyText(curlExample, 'curl')}
      >
        {copied === 'curl' ? copy.api.copied : copy.api.copy}
      </button>
    </div>
    <pre class="scroll-visible mt-3 overflow-x-auto rounded-lg bg-surface-2 p-3 text-[11px] leading-relaxed text-text">{curlExample}</pre>
    <div class="mt-3 flex flex-wrap gap-3">
      <a
        class="text-xs text-accent underline underline-offset-2"
        href="/openapi.yaml"
        download="openapi.yaml"
      >
        {copy.api.downloadOpenapi}
      </a>
      <a
        class="text-xs text-accent underline underline-offset-2"
        href="https://gitlab.com/niktar411/routeproof/-/blob/main/api/openapi.yaml"
        target="_blank"
        rel="noopener noreferrer"
      >
        {copy.api.openapi}
      </a>
    </div>
  </div>
</section>
