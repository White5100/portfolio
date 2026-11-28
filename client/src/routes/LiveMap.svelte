<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import EventCard from '../components/EventCard.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import MapView from '../components/MapView.svelte';
  import Metric from '../components/Metric.svelte';
  import { api, errorMessage } from '../lib/api';
  import { copy, eventLabels } from '../lib/i18n';
  import { mockBuses, mockEvents, mockRoutes, mockScenario } from '../lib/mock';
  import { navigate } from '../lib/router.svelte';
  import type { EventItem, Point, Route, Scenario } from '../lib/types';

  let routes = $state<Route[]>([]);
  let buses = $state<Point[]>([]);
  let events = $state<EventItem[]>([]);
  let scenario = $state<Scenario | null>(null);
  let loading = $state(true);
  let generating = $state(false);
  let error = $state('');
  let demo = $state(false);
  let selectedVehicle = $state<string>('');
  let query = $state('');
  let live = $state(true);
  let speed = $state(1);
  let clockMs = $state(Date.now());

  let timer: ReturnType<typeof setInterval> | null = null;

  const startMs = $derived(
    scenario ? new Date(scenario.created_at).getTime() - 120_000 : Date.now(),
  );
  const endMs = $derived(
    scenario ? startMs + scenario.params.duration_s * 1000 : Date.now() + 3_600_000,
  );
  const clockLabel = $derived(
    new Date(clockMs).toLocaleTimeString('ru-RU', {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }),
  );
  const startLabel = $derived(
    new Date(startMs).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }),
  );
  const endLabel = $derived(
    new Date(endMs).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }),
  );

  const selectedBus = $derived(
    buses.find((bus) => bus.vehicle_id === selectedVehicle) ?? null,
  );
  const selectedRoute = $derived(selectedBus?.route_id ?? '');
  const visibleEvents = $derived(
    events.filter((event) => new Date(event.start_ts).getTime() <= clockMs),
  );
  const eventCount = $derived(visibleEvents.length);
  const filteredBuses = $derived(
    buses.filter((bus) => {
      const search = query.trim().toLowerCase();
      const matchesSearch = search === '' || bus.vehicle_id.toLowerCase().includes(search);
      const matchesSelection = selectedRoute === '' || bus.route_id === selectedRoute;
      return matchesSearch && matchesSelection;
    }),
  );

  onMount(() => {
    void load();
  });

  onDestroy(() => {
    stopPolling();
  });

  async function load(): Promise<void> {
    loading = true;
    error = '';
    try {
      const [loadedRoutes, scenarios] = await Promise.all([api.routes(), api.scenarios()]);
      routes = loadedRoutes;
      scenarios.sort(
        (a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime(),
      );
      if (scenarios.length > 0) {
        await selectScenario(scenarios[0].id);
      } else {
        useMock();
      }
    } catch (caught) {
      useMock();
      error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}. ${copy.live.apiFallback}`;
    } finally {
      loading = false;
    }
  }

  function useMock(): void {
    routes = mockRoutes;
    buses = mockBuses;
    events = mockEvents;
    scenario = mockScenario;
    demo = true;
  }

  async function selectScenario(id: string): Promise<void> {
    const loadedScenario = await api.scenario(id);
    const initial = initialClock(loadedScenario);
    const state = await api.state(
      id,
      initial.live ? undefined : new Date(initial.at).toISOString(),
    );
    scenario = loadedScenario;
    events = sortEvents(loadedScenario.ground_truth);
    buses = state.buses;
    live = initial.live;
    speed = 1;
    clockMs = initial.at;
    demo = false;
    // Detected events and polling are not on the critical render path.
    void loadDetectedEvents(id, loadedScenario.ground_truth);
    startPolling(id);
  }

  // A freshly created scenario often has all incidents still ahead of "now".
  // Open it at the last incident instead of an empty event feed; "Сейчас"
  // remains one click away.
  function initialClock(loaded: Scenario): { at: number; live: boolean } {
    const now = Date.now();
    const starts = loaded.ground_truth
      .map((event) => new Date(event.start_ts).getTime())
      .filter((value) => Number.isFinite(value));
    if (starts.length === 0) {
      return { at: now, live: true };
    }
    if (starts.every((value) => value <= now)) {
      return { at: now, live: true };
    }
    const end =
      new Date(loaded.created_at).getTime() +
      Math.max(loaded.params.duration_s, 60) * 1000 -
      120_000;
    return { at: end, live: false };
  }

  function sortEvents(list: EventItem[]): EventItem[] {
    return [...list].sort(
      (a, b) => new Date(a.start_ts).getTime() - new Date(b.start_ts).getTime(),
    );
  }

  async function loadDetectedEvents(id: string, groundTruth: EventItem[]): Promise<void> {
    try {
      const trips = await api.trips(id);
      const detected = trips.flatMap((trip) => trip.events ?? []);
      if (detected.length > 0) {
        // Road markers (accident/congestion) are visual-only and never detected,
        // so keep them next to the checker's events.
        events = sortEvents([
          ...detected,
          ...groundTruth.filter((event) => event.visual_only),
        ]);
      }
    } catch {
      // Keep the ground truth as a fallback for the event feed.
    }
  }

  async function refreshState(id: string, at?: number): Promise<void> {
    try {
      const state = await api.state(id, at ? new Date(at).toISOString() : undefined);
      buses = state.buses;
    } catch {
      // Keep the last known positions; the UI already shows the API status.
    }
  }

  function startPolling(id: string): void {
    stopPolling();
    timer = setInterval(() => {
      if (live) {
        clockMs = Date.now();
      } else {
        clockMs = Math.min(endMs, clockMs + 1000 * speed);
      }
      void refreshState(id, clockMs);
    }, 1000);
  }

  function setSpeed(value: number): void {
    speed = value;
    if (live) {
      clockMs = Date.now();
      live = false;
    }
  }

  function seek(value: number): void {
    live = false;
    clockMs = Math.max(startMs, Math.min(endMs, value));
    if (scenario) {
      void refreshState(scenario.id, clockMs);
    }
  }

  function goLive(): void {
    live = true;
    speed = 1;
    clockMs = Date.now();
    if (scenario) {
      void refreshState(scenario.id, clockMs);
    }
  }


  // "Маршрут №10" -> " · №10" для подписи автобуса в списке.
  function routeShort(routeID: string | undefined): string {
    if (!routeID) {
      return '';
    }
    const name = routes.find((route) => route.id === routeID)?.name ?? '';
    const short = name.replace(/^Маршрут\s*/, '').trim();
    return short === '' ? '' : ` · ${short}`;
  }

  function stopPolling(): void {
    if (timer) {
      clearInterval(timer);
      timer = null;
    }
  }

  async function generateDemo(): Promise<void> {
    generating = true;
    error = '';
    try {
      const totalBuses = 100;
      // Demo runs on the three routes with the most stops: a two-stop route has
      // nothing to control between terminals.
      const picked = [...routes].sort((a, b) => b.stops.length - a.stops.length).slice(0, 3);
      const base = Math.floor(totalBuses / Math.max(picked.length, 1));
      const extra = totalBuses % Math.max(picked.length, 1);
      const params =
        picked.length > 0
          ? {
              name: 'demo',
              bus_count: totalBuses,
              bus_counts: Object.fromEntries(
                picked.map((route, index) => [route.id, base + (index < extra ? 1 : 0)]),
              ),
              route_ids: picked.map((route) => route.id),
              events: ['deviation', 'gps_loss', 'outlier', 'delay'],
              incident_count: 4,
              // Seed 6 is the rehearsal seed: 4 of 4 events, no false positives.
              seed: 6,
              // Long OSM routes need two hours for every bus to finish a lap.
              duration_s: 7200,
            }
          : mockScenario.params;
      const created = await api.createScenario(params);
      await api.startScenario(created.id);
      const loadedScenario = await api.scenario(created.id);
      const initial = initialClock(loadedScenario);
      const state = await api.state(
        created.id,
        initial.live ? undefined : new Date(initial.at).toISOString(),
      );
      scenario = loadedScenario;
      events = sortEvents(loadedScenario.ground_truth);
      buses = state.buses;
      live = initial.live;
      speed = 1;
      clockMs = initial.at;
      demo = false;
      void loadDetectedEvents(created.id, loadedScenario.ground_truth);
      startPolling(created.id);
    } catch (caught) {
      useMock();
      error = `${copy.live.generateFailed}: ${errorMessage(caught)}. ${copy.live.localDemo}`;
    } finally {
      generating = false;
    }
  }

  async function reset(): Promise<void> {
    stopPolling();
    selectedVehicle = '';
    if (demo) {
      useMock();
      return;
    }
    // The server keeps the scenario points on reset and only flips the status,
    // so the map must resume polling — otherwise it stays blank until F5.
    buses = [];
    if (scenario) {
      try {
        await api.resetScenario(scenario.id);
      } catch (caught) {
        error = errorMessage(caught);
      }
      startPolling(scenario.id);
    }
  }

  async function openTrip(vehicleID: string): Promise<void> {
    if (!scenario) {
      return;
    }
    try {
      const trips = await api.trips(scenario.id);
      const trip = trips.find((item) => item.vehicle_id === vehicleID);
      if (trip) {
        navigate(`/trip/${trip.id}`);
        return;
      }
    } catch {
      // Fall through to the mock trip.
    }
    navigate(`/trip/trip_${scenario.id}_${vehicleID}`);
  }
</script>

<section class="space-y-4">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.live.title}</h1>
        <span class="rounded-md border border-warning/30 bg-warning/10 px-2 py-0.5 text-[10px] font-medium text-warning">
          {copy.live.synthetic}
        </span>
      </div>
      <p class="mt-1 text-sm text-muted">{copy.live.subtitle}</p>
    </div>
    <div class="flex flex-wrap gap-2">
      <button
        class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white shadow-sm transition hover:bg-accent/90 disabled:opacity-50"
        onclick={generateDemo}
        disabled={generating}
      >
        {generating ? copy.live.generating : copy.live.generate}
      </button>
      <button
        class="rounded-xl border border-border bg-surface px-3 py-2 text-sm text-text transition hover:bg-surface-2"
        onclick={reset}
      >
        {copy.live.reset}
      </button>
    </div>
  </header>

  {#if error}
    <div class="rounded-lg border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
      {error}
    </div>
  {/if}

  <div class="grid gap-4 xl:grid-cols-[minmax(0,1fr)_340px]">
    <div class="flex flex-col gap-3">
      <div class="order-1 grid grid-cols-3 gap-2 sm:gap-3">
        <Metric label={copy.live.routes} value={String(routes.length)} hint={demo ? copy.common.demoMode : copy.common.live} />
        <Metric label={copy.live.buses} value={String(buses.length)} hint={scenario ? `${scenario.params.bus_count} ${copy.live.points}` : ''} />
        <Metric
          label={copy.live.events}
          value={String(eventCount)}
          hint={scenario ? `${eventCount} ${copy.live.ofTrips} ${scenario.params.incident_count ?? scenario.ground_truth.length} ${copy.live.incidents}` : ''}
          tone={eventCount > 0 ? 'warning' : 'default'}
        />
      </div>

      <div class="order-3 rounded-xl border border-border bg-surface p-3 sm:order-2">
        <div class="flex flex-wrap items-center gap-2">
          <label class="min-w-0 flex-1">
            <span class="sr-only">{copy.filters.search}</span>
            <input
              class="w-full rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text outline-none focus:border-accent"
              type="search"
              placeholder={copy.filters.placeholder}
              bind:value={query}
            />
          </label>
          <label>
            <span class="sr-only">{copy.live.selectBus}</span>
            <select
              class="max-w-[15rem] rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text outline-none focus:border-accent"
              bind:value={selectedVehicle}
            >
              <option value="">{copy.live.allBuses}</option>
              {#each buses as bus (bus.vehicle_id)}
                <option value={bus.vehicle_id}>
                  {bus.vehicle_id}{routeShort(bus.route_id)}
                </option>
              {/each}
            </select>
          </label>
          <span class="text-xs text-muted tabular-nums">
            {filteredBuses.length} / {buses.length}
          </span>
        </div>
      </div>

      <div class="order-4 rounded-xl border border-border bg-surface p-3 sm:order-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-baseline gap-2">
            <span class="font-mono text-lg tabular-nums text-text">{clockLabel}</span>
            <span class="text-[11px] text-muted">
              {live ? copy.live.liveNow : `${copy.live.playing} ×${speed}`}
            </span>
          </div>
          <div class="flex flex-wrap items-center gap-1">
            {#each [1, 2, 5, 10] as value}
              <button
                type="button"
                aria-pressed={!live && speed === value}
                class={`rounded-md border px-2 py-1 text-xs tabular-nums transition ${
                  !live && speed === value
                    ? 'border-accent/50 bg-accent-soft text-accent'
                    : 'border-border bg-surface-2 text-muted hover:text-text'
                }`}
                onclick={() => setSpeed(value)}
              >
                ×{value}
              </button>
            {/each}
            <button
              type="button"
              class="rounded-md border border-border bg-surface-2 px-2 py-1 text-xs text-text transition hover:bg-surface disabled:opacity-50"
              onclick={goLive}
              disabled={live}
            >
              {copy.live.liveNow}
            </button>
          </div>
        </div>
        <label class="mt-3 block">
          <span class="sr-only">{copy.live.timeline}</span>
          <input
            type="range"
            min={startMs}
            max={endMs}
            step="1000"
            value={clockMs}
            oninput={(event) => seek(Number(event.currentTarget.value))}
            class="w-full accent-[var(--color-accent)]"
          />
        </label>
        <div class="flex justify-between text-[10px] text-muted tabular-nums">
          <span>{startLabel}</span>
          <span>{endLabel}</span>
        </div>
      </div>

      <div class="order-2 sm:order-4">
        <MapView
          {routes}
          buses={filteredBuses}
          events={visibleEvents}
          height="560px"
          {selectedVehicle}
          highlightRoute={selectedRoute}
          deviationThresholdM={50}
          onselect={(vehicleID) => {
            selectedVehicle = vehicleID;
          }}
          onclear={() => (selectedVehicle = '')}
        />
      </div>
    </div>

    <aside class="space-y-3">
      <div class="rounded-xl border border-border bg-surface p-3">
        <div class="mb-2 flex items-center justify-between">
          <h2 class="text-sm font-semibold">{copy.live.events}</h2>
          <span class="text-[11px] text-muted">{visibleEvents.length}</span>
        </div>
        {#if loading}
          <div class="py-6 text-center text-xs text-muted">{copy.common.loading}</div>
        {:else if visibleEvents.length === 0}
          <EmptyState title={copy.live.noEvents} hint={copy.live.addEventHint} />
        {:else}
          <div class="scrollbar-thin max-h-[480px] space-y-2 overflow-y-auto pr-1">
            {#each visibleEvents as event}
              <button
                class="block w-full text-left"
                onclick={() => {
                  selectedVehicle = event.vehicle_id;
                }}
              >
                <EventCard {event} />
              </button>
            {/each}
          </div>
        {/if}
      </div>

      <div class="rounded-xl border border-border bg-surface p-3">
        <h2 class="text-sm font-semibold">{copy.live.selectBus}</h2>
        {#if selectedBus}
          <dl class="mt-2 space-y-1 text-xs text-muted">
            <div class="flex justify-between gap-2">
              <dt>{copy.reports.vehicle}</dt>
              <dd class="text-text">{selectedBus.vehicle_id}</dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt>{copy.reports.route}</dt>
              <dd class="text-text">
                {(routes.find((r) => r.id === selectedBus?.route_id)?.name ?? selectedBus.route_id ?? '—').replace(/^Маршрут\s*/, '')}
              </dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt>{copy.common.speed}</dt>
              <dd class="text-text">{Math.round(selectedBus.speed_kmh)} {copy.common.kmh}</dd>
            </div>
          </dl>
          <button
            class="mt-3 w-full rounded-lg border border-accent/40 bg-accent/10 px-3 py-2 text-xs font-medium text-accent transition hover:bg-accent/20"
            onclick={() => void openTrip(selectedBus.vehicle_id)}
          >
            {copy.live.openTrip}
          </button>
          <button
            type="button"
            class="mt-2 w-full rounded-lg border border-border px-3 py-2 text-xs text-muted transition hover:text-text"
            onclick={() => (selectedVehicle = '')}
          >
            {copy.live.showAll}
          </button>
        {:else}
          <p class="mt-2 text-xs text-muted">
            {copy.live.selectHint}
          </p>
        {/if}
      </div>

      {#if scenario}
        <div class="rounded-xl border border-border bg-surface p-3 text-xs text-muted">
          <div class="flex justify-between gap-2">
            <span>{copy.live.scenario}</span>
            <span class="text-text">{scenario.id}</span>
          </div>
          <div class="mt-1 flex justify-between gap-2">
            <span>{copy.common.seedLabel}</span>
            <span class="text-text">{scenario.seed}</span>
          </div>
          <div class="mt-1 flex flex-wrap gap-1">
            {#each scenario.params.events as event}
              <span class="rounded border border-border px-1.5 py-0.5 text-[10px]">
                {eventLabels[event] ?? event}
              </span>
            {/each}
          </div>
        </div>
      {/if}
    </aside>
  </div>
</section>
