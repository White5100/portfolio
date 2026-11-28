<script lang="ts">
  import { onMount } from 'svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorBanner from '../components/ErrorBanner.svelte';
  import { api, errorMessage } from '../lib/api';
  import { copy, eventLabels } from '../lib/i18n';
  import type { EventType, ImportPoint, Route, ScenarioCreated } from '../lib/types';

  const allEvents: EventType[] = [
    'deviation',
    'gps_loss',
    'outlier',
    'delay',
    'accident',
    'congestion',
  ];

  let routes = $state<Route[]>([]);
  let selectedEvents = $state<EventType[]>(['deviation', 'gps_loss', 'outlier', 'delay']);
  let incidentCount = $state(4);
  let counts = $state<Record<string, number>>({});
  let routeQuery = $state('');
  let fleetOpen = $state(false);
  let seed = $state(6);
  let duration = $state(7200);
  let deviationM = $state(300);
  let deviationS = $state(120);
  let gpsInterval = $state(5);
  let gpsLoss = $state(360);
  let outlierM = $state(1000);
  let delayS = $state(420);
  let gpsDrop = $state(2);
  let creating = $state(false);
  let error = $state('');
  let routesLoading = $state(true);
  let created = $state<ScenarioCreated | null>(null);
  let latestScenarioID = $state('');
  let extraType = $state('deviation');
  let adding = $state(false);
  let extraStatus = $state('');
  let importing = $state(false);
  let importStatus = $state('');
  let importError = $state('');

  onMount(() => {
    void loadData();
  });

  async function loadData(): Promise<void> {
    error = '';
    routesLoading = true;
    try {
      const scenarios = await api.scenarios();
      scenarios.sort((a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime());
      latestScenarioID = scenarios[0]?.id ?? '';
    } catch {
      latestScenarioID = '';
    }
    try {
      routes = await api.routes();
    } catch (caught) {
      routes = [];
      error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}`;
      routesLoading = false;
      return;
    }
    // Распределяем 100 автобусов по маршрутам только при первой загрузке,
    // чтобы повтор не сбрасывал ручную настройку.
    if (Object.keys(counts).length > 0) {
      routesLoading = false;
      return;
    }
    const base = Math.floor(100 / Math.max(routes.length, 1));
    const extra = 100 % Math.max(routes.length, 1);
    counts = Object.fromEntries(
      routes.map((route, index) => [route.id, base + (index < extra ? 1 : 0)]),
    );
    routesLoading = false;
  }

  const totalBuses = $derived(
    routes.reduce((sum, route) => sum + Math.max(0, Number(counts[route.id] ?? 0)), 0),
  );
  const activeRouteCount = $derived(
    routes.filter((route) => Number(counts[route.id] ?? 0) > 0).length,
  );
  const filteredRoutes = $derived(
    routes.filter((route) => {
      const q = routeQuery.trim().toLowerCase();
      return q === '' || route.name.toLowerCase().includes(q) || route.id.toLowerCase().includes(q);
    }),
  );

  function setCount(routeID: string, value: number): void {
    counts[routeID] = Math.min(200, Math.max(0, Math.round(value)));
  }

  function adjust(routeID: string, delta: number): void {
    setCount(routeID, Number(counts[routeID] ?? 0) + delta);
  }

  function selectAllRoutes(): void {
    for (const route of routes) {
      if (Number(counts[route.id] ?? 0) === 0) {
        setCount(route.id, 1);
      }
    }
  }

  function oneBusPerRoute(): void {
    for (const route of routes) {
      setCount(route.id, 1);
    }
  }

  function distributeHundred(): void {
    const base = Math.floor(100 / Math.max(routes.length, 1));
    const extra = 100 % Math.max(routes.length, 1);
    for (const [index, route] of routes.entries()) {
      setCount(route.id, base + (index < extra ? 1 : 0));
    }
  }

  function clearFleet(): void {
    for (const route of routes) {
      setCount(route.id, 0);
    }
  }

  function toggle(list: EventType[], value: EventType): EventType[] {
    return list.includes(value) ? list.filter((item) => item !== value) : [...list, value];
  }

  function toggleEvent(value: EventType): void {
    selectedEvents = toggle(selectedEvents, value);
    if (selectedEvents.length > incidentCount) {
      incidentCount = selectedEvents.length;
    }
  }

  async function importFile(event: Event): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) {
      return;
    }
    importing = true;
    importError = '';
    importStatus = '';
    try {
      const points = parseFile(file.name, await file.text());
      if (points.length < 2) {
        throw new Error(copy.scenario.importTooFew);
      }
      const route = routes.find((item) => Number(counts[item.id] ?? 0) > 0) ?? routes[0];
      const result = await api.importTrack({
        name: file.name.replace(/\.(csv|json|geojson|gpx)$/i, ''),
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

  function isoAt(index: number): string {
    return new Date(Date.now() + index * 5000).toISOString();
  }

  function parseFile(name: string, text: string): ImportPoint[] {
    const lower = name.toLowerCase();
    if (lower.endsWith('.gpx')) {
      return parseGpx(text);
    }
    if (lower.endsWith('.json') || lower.endsWith('.geojson')) {
      return parseJson(text);
    }
    return parseCsv(text);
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

  function parseJson(text: string): ImportPoint[] {
    const data = JSON.parse(text) as unknown;
    const list: unknown[] = [];
    if (Array.isArray(data)) {
      list.push(...data);
    } else if (data && typeof data === 'object') {
      const object = data as Record<string, unknown>;
      if (object.type === 'FeatureCollection' && Array.isArray(object.features)) {
        for (const feature of object.features) {
          const geometry = (feature as Record<string, unknown>)?.geometry as
            | Record<string, unknown>
            | undefined;
          if (Array.isArray(geometry?.coordinates)) list.push(...geometry.coordinates);
        }
      } else if (object.geometry && typeof object.geometry === 'object') {
        const geometry = object.geometry as Record<string, unknown>;
        if (Array.isArray(geometry.coordinates)) list.push(...geometry.coordinates);
      } else if (Array.isArray(object.coordinates)) {
        list.push(...object.coordinates);
      } else if (Array.isArray(object.points)) {
        list.push(...object.points);
      }
    }
    const points: ImportPoint[] = [];
    list.forEach((item, index) => {
      if (Array.isArray(item)) {
        const lon = Number(item[0]);
        const lat = Number(item[1]);
        if (Number.isFinite(lon) && Number.isFinite(lat)) points.push({ ts: isoAt(index), lat, lon });
        return;
      }
      if (!item || typeof item !== 'object') return;
      const record = item as Record<string, unknown>;
      const lat = Number(record.lat ?? record.latitude);
      const lon = Number(record.lon ?? record.lng ?? record.longitude);
      if (!Number.isFinite(lat) || !Number.isFinite(lon)) return;
      const raw = record.ts ?? record.time ?? record.timestamp;
      const ts = typeof raw === 'string' && !Number.isNaN(new Date(raw).getTime()) ? raw : isoAt(index);
      points.push({ ts, lat, lon });
    });
    return points;
  }

  function parseGpx(text: string): ImportPoint[] {
    const doc = new DOMParser().parseFromString(text, 'application/xml');
    if (doc.querySelector('parsererror')) {
      throw new Error(copy.scenario.importBadFile);
    }
    const points: ImportPoint[] = [];
    doc.querySelectorAll('trkpt').forEach((node, index) => {
      const lat = Number(node.getAttribute('lat'));
      const lon = Number(node.getAttribute('lon'));
      if (!Number.isFinite(lat) || !Number.isFinite(lon)) return;
      const time = node.querySelector('time')?.textContent?.trim();
      points.push({
        ts: time && !Number.isNaN(new Date(time).getTime()) ? time : isoAt(index),
        lat,
        lon,
      });
    });
    return points;
  }

  // Жюри добавляет инцидент в готовый сценарий: симулятор пересобирает
  // движение и сразу запускает проверку.
  async function addIncident(): Promise<void> {
    if (!latestScenarioID) {
      extraStatus = copy.scenario.noScenarioYet;
      return;
    }
    adding = true;
    extraStatus = '';
    try {
      const result = await api.addIncident(latestScenarioID, extraType);
      extraStatus = `${copy.scenario.incidentAdded}: ${result.ground_truth_count}`;
    } catch (caught) {
      extraStatus = errorMessage(caught);
    } finally {
      adding = false;
    }
  }

  async function create(): Promise<void> {
    creating = true;
    error = '';
    created = null;
    try {
      const clamp = (value: number, min: number, max: number, fallback: number): number => {
        if (!Number.isFinite(value)) return fallback;
        return Math.min(max, Math.max(min, Math.round(value)));
      };
      const activeRoutes = routes
        .filter((route) => Number(counts[route.id] ?? 0) > 0)
        .map((route) => route.id);
      if (totalBuses === 0) {
        throw new Error(copy.scenario.noBuses);
      }
      created = await api.createScenario({
        name: 'demo',
        bus_count: totalBuses,
        bus_counts: Object.fromEntries(
          routes.map((route) => [route.id, Math.max(0, Number(counts[route.id] ?? 0))]),
        ),
        route_ids: activeRoutes,
        events: selectedEvents,
        incident_count: clamp(Number(incidentCount), 1, 20, 4),
        seed: Number(seed) || 42,
        duration_s: clamp(Number(duration), 60, 86400, 3600),
        deviation_m: clamp(Number(deviationM), 50, 1000, 300),
        deviation_s: clamp(Number(deviationS), 30, 600, 120),
        gps_interval_s: clamp(Number(gpsInterval), 2, 15, 5),
        gps_loss_s: clamp(Number(gpsLoss), 60, 1800, 360),
        outlier_m: clamp(Number(outlierM), 100, 5000, 1000),
        delay_s: clamp(Number(delayS), 60, 1800, 420),
        gps_drop_pct: clamp(Number(gpsDrop), 0, 20, 2),
      });
    } catch (caught) {
      error = errorMessage(caught);
    } finally {
      creating = false;
    }
  }
</script>

<svelte:window
  onkeydown={(event) => {
    if (event.key === 'Escape') fleetOpen = false;
  }}
/>

<section class="space-y-4">
  <header>
    <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.scenario.title}</h1>
    <p class="mt-1 text-sm text-muted">{copy.scenario.subtitle}</p>
  </header>

  {#if error}
    <ErrorBanner message={error} tone="danger" onretry={() => void loadData()} />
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
          accept=".csv,.json,.geojson,.gpx,text/csv,application/json,application/gpx+xml"
          class="sr-only"
          disabled={importing}
          onchange={importFile}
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
      novalidate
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
              min="60"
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
                toggleEvent(event);
              }}
            >
              {eventLabels[event] ?? event}
            </button>
          {/each}
        </div>
        <div class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-3">
          <label class="block text-xs text-muted">
            {copy.scenario.incidentCount}
            <input
              class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="number"
              min="1"
              max="20"
              bind:value={incidentCount}
            />
          </label>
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
              max="21600"
              step="60"
              bind:value={duration}
            />
          </label>
        </div>
        <p class="mt-2 text-[11px] leading-relaxed text-muted">{copy.scenario.incidentHint}</p>
      </div>

      <button
        type="button"
        class="flex w-full flex-col items-start gap-2 rounded-xl border border-border bg-surface p-4 text-left transition hover:bg-surface-2 sm:flex-row sm:items-center sm:justify-between sm:gap-3"
        onclick={() => (fleetOpen = true)}
      >
        <span class="w-full min-w-0 sm:w-auto">
          <span class="block text-sm font-semibold">{copy.scenario.fleet}</span>
          <span class="mt-1 block text-xs text-muted">{copy.scenario.perRoute}</span>
        </span>
        <span class="flex w-full flex-wrap gap-1 sm:w-auto sm:shrink-0 sm:justify-end">
          {#if routesLoading}
            <span class="rounded-md bg-surface-2 px-2 py-1 text-xs font-medium text-muted">
              {copy.common.loading}
            </span>
          {:else}
            <span class="rounded-md bg-accent-soft px-2 py-1 text-xs font-medium text-accent">
              {copy.scenario.activeRoutes}: {activeRouteCount}
            </span>
          <span class="rounded-md bg-accent-soft px-2 py-1 text-xs font-medium text-accent">
            {copy.scenario.total}: {totalBuses}
          </span>
          {/if}
        </span>
      </button>

      {#if fleetOpen}
        <div
          class="fixed inset-0 z-50 flex items-start justify-center bg-text/40 px-3 py-6 backdrop-blur-[2px]"
          role="presentation"
          onclick={(event) => {
            if (event.target === event.currentTarget) fleetOpen = false;
          }}
        >
          <div
            class="flex max-h-[85vh] w-full max-w-lg flex-col overflow-hidden rounded-xl border border-border bg-surface shadow-xl"
            role="dialog"
            aria-modal="true"
            aria-labelledby="fleet-title"
            tabindex="-1"
          >
            <div class="flex items-start justify-between gap-3 border-b border-border p-4">
              <div>
                <h2 id="fleet-title" class="text-sm font-semibold">{copy.scenario.fleet}</h2>
                <p class="mt-1 text-xs text-muted">
                  {copy.scenario.activeRoutes}: {activeRouteCount} · {copy.scenario.total}: {totalBuses}
                </p>
              </div>
              <button
                type="button"
                class="grid h-8 w-8 shrink-0 place-items-center rounded-lg border border-border text-muted hover:bg-surface-2 hover:text-text"
                aria-label={copy.common.close}
                onclick={() => (fleetOpen = false)}
              >
                ×
              </button>
            </div>
            <div class="border-b border-border p-4">
              <label class="block">
                <span class="sr-only">{copy.scenario.routeSearch}</span>
                <input
                  class="w-full rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text outline-none focus:border-accent"
                  type="search"
                  placeholder={copy.scenario.routeSearchPlaceholder}
                  bind:value={routeQuery}
                  onkeydown={(event) => {
                    if (event.key === 'Enter') event.preventDefault();
                  }}
                />
              </label>
              <div class="mt-2 flex flex-wrap gap-1.5">
                <button
                  type="button"
                  class="rounded-md border border-border bg-surface px-2.5 py-1.5 text-[11px] text-text hover:bg-surface-2"
                  onclick={selectAllRoutes}
                >
                  {copy.scenario.quickAll}
                </button>
                <button
                  type="button"
                  class="rounded-md border border-border bg-surface px-2.5 py-1.5 text-[11px] text-text hover:bg-surface-2"
                  onclick={oneBusPerRoute}
                >
                  {copy.scenario.quickOne}
                </button>
                <button
                  type="button"
                  class="rounded-md border border-border bg-surface px-2.5 py-1.5 text-[11px] text-text hover:bg-surface-2"
                  onclick={distributeHundred}
                >
                  {copy.scenario.quickHundred}
                </button>
                <button
                  type="button"
                  class="rounded-md border border-danger/30 bg-danger/5 px-2.5 py-1.5 text-[11px] text-danger hover:bg-danger/10"
                  onclick={clearFleet}
                >
                  {copy.scenario.quickClear}
                </button>
              </div>
            </div>
            <div class="scroll-visible flex-1 space-y-2 overflow-y-auto p-4">
              {#if filteredRoutes.length === 0}
                <p class="text-xs text-muted">{copy.filters.empty}</p>
              {:else}
                {#each filteredRoutes as route (route.id)}
                  {@const count = Number(counts[route.id] ?? 0)}
                  <div
                    class={`flex items-center justify-between gap-2 rounded-lg border px-3 py-2 ${
                      count > 0 ? 'border-accent/40 bg-accent/5' : 'border-border bg-surface-2'
                    }`}
                  >
                    <span class="min-w-0 text-sm">
                      <span class="block truncate font-medium">{route.name}</span>
                      <span class="text-[11px] text-muted">
                        {route.stops.length} {copy.scenario.stopsShort} ·
                        {count > 0 ? copy.scenario.routeActive : copy.scenario.routeInactive}
                      </span>
                    </span>
                    <span class="flex shrink-0 items-center gap-1">
                      <button
                        type="button"
                        class="grid h-9 w-9 place-items-center rounded-lg border border-border bg-surface text-base leading-none text-text hover:bg-surface-2 disabled:opacity-40"
                        aria-label={`${copy.scenario.removeBus}: ${route.name}`}
                        disabled={count === 0}
                        onclick={() => adjust(route.id, -1)}
                      >
                        −
                      </button>
                      <label>
                        <span class="sr-only">{copy.scenario.busCount}: {route.name}</span>
                        <input
                          class="w-14 rounded-lg border border-border bg-surface px-1.5 py-1.5 text-center text-sm tabular-nums outline-none focus:border-accent"
                          type="number"
                          min="0"
                          max="200"
                          name={`buses_${route.id}`}
                          toolparamdescription={`Number of buses on route ${route.name}`}
                          value={count}
                          oninput={(event) =>
                            setCount(route.id, Number(event.currentTarget.value))}
                          onkeydown={(event) => {
                            if (event.key === 'Enter') event.preventDefault();
                          }}
                        />
                      </label>
                      <button
                        type="button"
                        class="grid h-9 w-9 place-items-center rounded-lg border border-border bg-surface text-base leading-none text-text hover:bg-surface-2"
                        aria-label={`${copy.scenario.addBus}: ${route.name}`}
                        onclick={() => adjust(route.id, 1)}
                      >
                        +
                      </button>
                    </span>
                  </div>
                {/each}
              {/if}
            </div>
            <div class="border-t border-border p-4">
              <button
                type="button"
                class="w-full rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white hover:bg-accent/90"
                onclick={() => (fleetOpen = false)}
              >
                {copy.common.close}
              </button>
            </div>
          </div>
        </div>
      {/if}

      <button
        type="submit"
        class="w-full rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-white shadow-sm transition hover:bg-accent/90 disabled:opacity-50 sm:w-auto"
        disabled={creating || totalBuses === 0 || selectedEvents.length === 0}
      >
        {creating ? copy.scenario.creating : copy.scenario.create}
      </button>
    </form>

    <aside class="space-y-3">
      <div class="rounded-xl border border-border bg-surface p-4">
        <h2 class="text-sm font-semibold">{copy.scenario.editorTitle}</h2>
        <p class="mt-1 text-[11px] leading-relaxed text-muted">{copy.scenario.editorHint}</p>
        <div class="mt-3 flex flex-wrap gap-2">
          <select
            class="rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text outline-none focus:border-accent"
            bind:value={extraType}
            disabled={adding}
          >
            {#each allEvents as event}
              <option value={event}>{eventLabels[event] ?? event}</option>
            {/each}
          </select>
          <button
            type="button"
            class="rounded-lg border border-accent/40 bg-accent/10 px-3 py-2 text-xs font-medium text-accent transition hover:bg-accent/20 disabled:opacity-50"
            disabled={adding || !latestScenarioID}
            onclick={() => void addIncident()}
          >
            {adding ? copy.scenario.editorAdding : copy.scenario.editorAdd}
          </button>
        </div>
        {#if extraStatus}
          <p class="mt-2 text-xs text-muted">{extraStatus}</p>
        {/if}
      </div>

      {#if created}
        <div class="rounded-lg border border-success/40 bg-success/10 p-4">
          <h2 class="text-sm font-semibold text-success">{copy.scenario.created}</h2>
          <dl class="mt-3 space-y-1 text-xs text-muted">
            <div class="flex justify-between gap-3">
              <dt class="shrink-0">ID</dt>
              <dd class="min-w-0 text-right break-all text-text">{created.id}</dd>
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
