<script lang="ts">
  import { onMount } from 'svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import { api, errorMessage } from '../lib/api';
  import { copy, eventLabels } from '../lib/i18n';
  import { mockRoutes } from '../lib/mock';
  import type { ImportPoint, Route, ScenarioCreated } from '../lib/types';

  const allEvents = ['deviation', 'gps_loss', 'outlier', 'delay'];

  let routes = $state<Route[]>([]);
  let selectedRoutes = $state<string[]>([]);
  let selectedEvents = $state<string[]>([...allEvents]);
  let busCount = $state(30);
  let seed = $state(42);
  let duration = $state(3600);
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
    selectedRoutes = routes.map((route) => route.id);
  });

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
      const result = await api.importTrack({
        name: file.name.replace(/\.csv$/i, ''),
        route_id: selectedRoutes[0] ?? routes[0]?.id ?? '',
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
      created = await api.createScenario({
        name: 'demo',
        bus_count: Number(busCount),
        route_ids: selectedRoutes,
        events: selectedEvents,
        seed: Number(seed),
        duration_s: Number(duration),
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
      toolname="create-routeproof-scenario"
      tooldescription="Create a deterministic route-control bus telemetry scenario with routes and ground-truth events."
      onsubmit={(event) => {
        event.preventDefault();
        void create();
      }}
    >
      <div class="grid gap-4 rounded-xl border border-border bg-surface p-4 sm:grid-cols-3">
        <label class="block text-xs text-muted">
          {copy.scenario.busCount}
          <input
            class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
            type="number"
            name="bus_count"
            toolparamdescription="Number of simulated buses, 1-500"
            min="1"
            max="500"
            bind:value={busCount}
          />
        </label>
        <label class="block text-xs text-muted">
          {copy.scenario.seed}
          <input
            class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
            type="number"
            name="seed"
            toolparamdescription="Deterministic random seed for the scenario"
            bind:value={seed}
          />
        </label>
        <label class="block text-xs text-muted">
          {copy.scenario.duration}
          <input
            class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
            type="number"
            name="duration_s"
            toolparamdescription="Scenario duration in seconds, a multiple of 60"
            min="60"
            step="60"
            bind:value={duration}
          />
        </label>
      </div>

      <div class="rounded-xl border border-border bg-surface p-4">
        <h2 class="text-sm font-semibold">{copy.scenario.routes}</h2>
        {#if routes.length === 0}
          <div class="mt-3">
            <EmptyState title={copy.common.empty} />
          </div>
        {:else}
          <div class="mt-3 flex flex-wrap gap-2">
            {#each routes as route}
              <button
                type="button"
                aria-pressed={selectedRoutes.includes(route.id)}
                class={`rounded-lg border px-3 py-2 text-xs transition ${
                  selectedRoutes.includes(route.id)
                    ? 'border-accent/50 bg-accent/15 text-accent'
                    : 'border-border bg-bg text-muted hover:text-text'
                }`}
                onclick={() => {
                  selectedRoutes = toggle(selectedRoutes, route.id);
                }}
              >
                {route.name}
              </button>
            {/each}
          </div>
        {/if}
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
                  : 'border-border bg-bg text-muted hover:text-text'
              }`}
              onclick={() => {
                selectedEvents = toggle(selectedEvents, event);
              }}
            >
              {eventLabels[event] ?? event}
            </button>
          {/each}
        </div>
      </div>

      <button
        type="submit"
        class="rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-white shadow-sm transition hover:bg-accent/90 disabled:opacity-50"
        disabled={creating || selectedRoutes.length === 0 || selectedEvents.length === 0}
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
