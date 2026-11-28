<script lang="ts">
  import { onMount } from 'svelte';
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

  onMount(async () => {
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
  });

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
    <div class="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-xs text-danger">
      {error}
    </div>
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
    <h2 class="text-sm font-semibold">{copy.api.examples}</h2>
    <pre class="mt-3 overflow-x-auto rounded-lg bg-surface-2 p-3 text-[11px] leading-relaxed text-text">{`curl https://cool-domain.online/api/health
curl https://cool-domain.online/api/routes
curl "https://cool-domain.online/api/scenarios"
curl -X POST https://cool-domain.online/api/scenarios \\
  -H "Content-Type: application/json" \\
  -d '{"name":"demo","bus_count":100,"route_ids":["route-10"],"events":["deviation"],"seed":42,"duration_s":3600}'`}</pre>
    <a
      class="mt-3 inline-block text-xs text-accent underline underline-offset-2"
      href="https://gitlab.com/niktar411/routeproof/-/blob/main/api/openapi.yaml"
      target="_blank"
      rel="noopener noreferrer"
    >
      {copy.api.openapi}
    </a>
  </div>
</section>
