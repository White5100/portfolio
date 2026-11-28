<script lang="ts">
  import { onMount } from 'svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import { api, errorMessage } from '../lib/api';
  import { copy, eventLabels } from '../lib/i18n';
  import { mockRoutes } from '../lib/mock';
  import type { ImportPoint, Route, ScenarioCreated } from '../lib/types';

  const allEvents = ['deviation', 'gps_loss', 'outlier', 'delay'];

  let routes = $state<Route[]>([]);
  let selectedEvents = $state<string[]>([...allEvents]);
  let counts = $state<Record<string, number>>({});
  let routeQuery = $state('');
  let seed = $state(42);
  let duration = $state(3600);
  let deviationM = $state(300);
  let deviationS = $state(120);
  let gpsInterval = $state(5);
  let gpsLoss = $state(360);
  let outlierM = $state(1000);
  let delayS = $state(420);
  let gpsDrop = $state(2);
  let creating = $state(false);
  let error = $state('');
  let created = $state<ScenarioCreated | null>(null);
  let importing = $state(false);
  let importStatus = $state('');
  let importError = $state('');

  onMount(async () => {
    try {
      routes = await api.routes();
    } catch {
      routes = mockRoutes;
    }
    const base = Math.floor(100 / Math.max(routes.length, 1));
    const extra = 100 % Math.max(routes.length, 1);
    counts = Object.fromEntries(
      routes.map((route, index) => [route.id, base + (index < extra ? 1 : 0)]),
    );
  });

  const totalBuses = $derived(
    routes.reduce((sum, route) => sum + Math.max(0, Number(counts[route.id] ?? 0)), 0),
  );
  const filteredRoutes = $derived(
    routes.filter((route) => {
      const q = routeQuery.trim().toLowerCase();
      return q === '' || route.name.toLowerCase().includes(q) || route.id.toLowerCase().includes(q);
    }),
  );

  function toggle(list: string[], value: string): string[] {
    return list.includes(value) ? list.filter((item) => item !== value) : [...list, value];
  }

  async function importCsv(event: Event): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) {
      return;
    }
    importing = true;
    importError = '';
    importStatus = '';
    try {
      const points = parseCsv(await file.text());
      if (points.length < 2) {
        throw new Error(copy.scenario.importTooFew);
      }
      const route = routes.find((item) => Number(counts[item.id] ?? 0) > 0) ?? routes[0];
      const result = await api.importTrack({
        name: file.name.replace(/\.csv$/i, ''),
        route_id: route?.id ?? '',
        points,
      });
      importStatus = `${copy.scenario.importDone}: ${result.points} ${copy.scenario.importPoints} · ${result.id}`;
      created = {
        id: result.id,
        name: result.name,
        status: result.status,
        bus_count: 1,
        points: result.points,
        ground_truth_count: 0,
      };
    } catch (caught) {
      importError = errorMessage(caught);
    } finally {
      importing = false;
      input.value = '';
    }
  }

  // CSV columns: time, lat, lon. Semicolon or comma, header row optional.
  function parseCsv(text: string): ImportPoint[] {
    const points: ImportPoint[] = [];
    for (const line of text.split(/\r?\n/)) {
      if (line.trim() === '') {
        continue;
      }
      const cells = line.split(/[;,]/).map((cell) => cell.trim());
      if (cells.length < 3) {
        continue;
      }
      const lat = Number(cells[1]);
      const lon = Number(cells[2]);
      // A header row falls out naturally: "lat"/"lon" are not numbers.
      if (!Number.isFinite(lat) || !Number.isFinite(lon)) {
        continue;
      }
      let ts = cells[0].replace(' ', 'T');
      if (!/(Z|[+-]\d{2}:?\d{2})$/.test(ts)) {
        ts += 'Z';
      }
      points.push({ ts, lat, lon });
    }
    return points;
  }

  async function create(): Promise<void> {
    creating = true;
    error = '';
    created = null;
    try {
      const activeRoutes = routes
        .filter((route) => Number(counts[route.id] ?? 0) > 0)
        .map((route) => route.id);
      created = await api.createScenario({
        name: 'demo',
        bus_count: totalBuses,
        bus_counts: Object.fromEntries(
          routes.map((route) => [route.id, Math.max(0, Number(counts[route.id] ?? 0))]),
        ),
        route_ids: activeRoutes,
        events: selectedEvents,
        seed: Number(seed),
        duration_s: Number(duration),
        deviation_m: Number(deviationM),
        deviation_s: Number(deviationS),
        gps_interval_s: Number(gpsInterval),
        gps_loss_s: Number(gpsLoss),
        outlier_m: Number(outlierM),
        delay_s: Number(delayS),
        gps_drop_pct: Number(gpsDrop),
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
    <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.scenario.title}</h1>
    <p class="mt-1 text-sm text-muted">{copy.scenario.subtitle}</p>
  </header>

  {#if error}
    <div class="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-xs text-danger">
      {error}
    </div>
  {/if}

  <div class="rounded-xl border border-border bg-surface p-4">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div class="min-w-0">
        <h2 class="text-sm font-semibold">{copy.scenario.importTitle}</h2>
        <p class="mt-1 text-[11px] text-muted">{copy.scenario.importHint}</p>
      </div>
      <label
        class={`cursor-pointer rounded-lg border border-border bg-bg px-3 py-2 text-xs text-text transition hover:bg-surface-2 ${
          importing ? 'pointer-events-none opacity-60' : ''
        }`}
      >
        {importing ? copy.scenario.importing : copy.scenario.importButton}
        <input
          type="file"
          accept=".csv,text/csv"
          class="sr-only"
          disabled={importing}
          onchange={importCsv}
        />
      </label>
    </div>
    {#if importError}
      <p class="mt-2 text-xs text-danger">{importError}</p>
    {/if}
    {#if importStatus}
      <p class="mt-2 text-xs text-accent">{importStatus}</p>
    {/if}
  </div>

  <div class="grid gap-4 xl:grid-cols-[minmax(0,1fr)_360px]">
    <form
      class="space-y-4"
      aria-label={copy.scenario.title}
      toolname="create-route-control-scenario"
      tooldescription="Create a deterministic bus telemetry scenario with routes, per-route fleet counts and ground-truth events."
      onsubmit={(event) => {
        event.preventDefault();
        void create();
      }}
    >
      <div class="rounded-xl border border-border bg-surface p-4">
        <h2 class="text-sm font-semibold">{copy.scenario.tuning}</h2>
        <div class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3">
          <label class="block text-xs text-muted">
            {copy.scenario.deviationM}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="50"
              max="1000"
              step="50"
              bind:value={deviationM}
            />
          </label>
          <label class="block text-xs text-muted">
            {copy.scenario.deviationS}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="30"
              max="600"
              step="30"
              bind:value={deviationS}
            />
          </label>
          <label class="block text-xs text-muted">
            {copy.scenario.gpsInterval}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="2"
              max="15"
              bind:value={gpsInterval}
            />
          </label>
          <label class="block text-xs text-muted">
            {copy.scenario.gpsLoss}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="30"
              max="1800"
              step="60"
              bind:value={gpsLoss}
            />
          </label>
          <label class="block text-xs text-muted">
            {copy.scenario.outlierM}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="100"
              max="5000"
              step="100"
              bind:value={outlierM}
            />
          </label>
          <label class="block text-xs text-muted">
            {copy.scenario.delayS}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="60"
              max="1800"
              step="60"
              bind:value={delayS}
            />
          </label>
          <label class="block text-xs text-muted">
            {copy.scenario.gpsDrop}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="0"
              max="20"
              step="1"
              bind:value={gpsDrop}
            />
          </label>
        </div>
      </div>

      <div class="rounded-xl border border-border bg-surface p-4">
        <h2 class="text-sm font-semibold">{copy.scenario.events}</h2>
        <div class="mt-3 flex flex-wrap gap-2">
          {#each allEvents as event}
            <button
              type="button"
              aria-pressed={selectedEvents.includes(event)}
              class={`rounded-lg border px-3 py-2 text-xs transition ${
                selectedEvents.includes(event)
                  ? 'border-warning/50 bg-warning/10 text-warning'
                  : 'border-border bg-surface-2 text-muted hover:text-text'
              }`}
              onclick={() => {
                selectedEvents = toggle(selectedEvents, event);
              }}
            >
              {eventLabels[event] ?? event}
            </button>
          {/each}
        </div>
        <div class="mt-4 grid grid-cols-2 gap-3">
          <label class="block text-xs text-muted">
            {copy.scenario.seed}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              bind:value={seed}
            />
            <span class="mt-1 block text-[11px] leading-snug text-muted">{copy.scenario.seedHint}</span>
          </label>
          <label class="block text-xs text-muted">
            {copy.scenario.duration}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="60"
              step="60"
              bind:value={duration}
            />
          </label>
        </div>
      </div>

      <details class="rounded-xl border border-border bg-surface">
        <summary class="flex cursor-pointer list-none items-center justify-between gap-3 p-4">
          <div class="min-w-0">
            <span class="text-sm font-semibold">{copy.scenario.fleet}</span>
            <p class="mt-1 text-xs text-muted">{copy.scenario.perRoute}</p>
          </div>
          <span class="shrink-0 rounded-md bg-accent-soft px-2 py-1 text-xs font-medium text-accent">
            {copy.scenario.total}: {totalBuses}
          </span>
        </summary>
        <div class="border-t border-border p-4">
          <label class="block">
            <span class="sr-only">{copy.scenario.routeSearch}</span>
            <input
              class="w-full rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="search"
              placeholder={copy.scenario.routeSearchPlaceholder}
              bind:value={routeQuery}
            />
          </label>
          {#if filteredRoutes.length === 0}
            <p class="mt-3 text-xs text-muted">{copy.filters.empty}</p>
          {:else}
            <div class="scrollbar-thin mt-3 max-h-[360px] space-y-2 overflow-y-auto pr-1">
              {#each filteredRoutes as route (route.id)}
                <label class="flex items-center justify-between gap-3 rounded-lg border border-border bg-surface-2 px-3 py-2">
                  <span class="min-w-0 text-sm">
                    <span class="block truncate font-medium">{route.name}</span>
                    <span class="text-[11px] text-muted">{route.stops.length} {copy.scenario.stopsShort}</span>
                  </span>
                  <input
                    class="w-20 rounded-lg border border-border bg-surface px-2 py-1.5 text-right text-sm tabular-nums outline-none focus:border-accent"
                    type="number"
                    min="0"
                    max="200"
                    name={`buses_${route.id}`}
                    toolparamdescription={`Number of buses on route ${route.name}`}
                    bind:value={counts[route.id]}
                  />
                </label>
              {/each}
            </div>
          {/if}
        </div>
      </details>

      <button
        type="submit"
        class="w-full rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-white shadow-sm transition hover:bg-accent/90 disabled:opacity-50 sm:w-auto"
        disabled={creating || totalBuses === 0 || selectedEvents.length === 0}
      >
        {creating ? copy.scenario.creating : copy.scenario.create}
      </button>
    </form>

    <aside class="space-y-3">
      {#if created}
        <div class="rounded-lg border border-success/40 bg-success/10 p-4">
          <h2 class="text-sm font-semibold text-success">{copy.scenario.created}</h2>
          <dl class="mt-3 space-y-1 text-xs text-muted">
            <div class="flex justify-between gap-2">
              <dt>ID</dt>
              <dd class="text-text">{created.id}</dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt>{copy.live.buses}</dt>
              <dd class="text-text">{created.bus_count}</dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt>{copy.live.points}</dt>
              <dd class="text-text">{created.points}</dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt>{copy.live.groundTruth}</dt>
              <dd class="text-text">{created.ground_truth_count}</dd>
            </div>
          </dl>
          <a
            class="mt-4 block rounded-lg border border-accent/40 bg-accent/10 px-3 py-2 text-center text-xs font-medium text-accent transition hover:bg-accent/20"
            href="#/"
          >
            {copy.scenario.openLive}
          </a>
        </div>
      {:else}
        <div class="rounded-xl border border-border bg-surface p-4 text-xs text-muted">
          <p>{copy.scenario.hint1}</p>
          <p class="mt-2">{copy.scenario.hint2}</p>
        </div>
      {/if}
    </aside>
  </div>
</section>
