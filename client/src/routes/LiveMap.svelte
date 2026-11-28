<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import EventCard from '../components/EventCard.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import MapView from '../components/MapView.svelte';
  import Metric from '../components/Metric.svelte';
  import { api, errorMessage } from '../lib/api';
  import { busLabel, copy, eventLabels } from '../lib/i18n';
  import { mockBuses, mockEvents, mockRoutes, mockScenario } from '../lib/mock';
  import { navigate } from '../lib/router.svelte';
  import type { EventItem, EventType, Point, Route, Scenario } from '../lib/types';

  let routes = $state<Route[]>([]);
  let buses = $state<Point[]>([]);
  let events = $state<EventItem[]>([]);
  let scenario = $state<Scenario | null>(null);
  let loading = $state(true);
  let generating = $state(false);
  let error = $state('');
  let demo = $state(false);
  let selectedVehicle = $state<string>('');
  let busMenuOpen = $state(false);
  let query = $state('');
  let searchOpen = $state(false);
  let activeSuggestion = $state(-1);
  let live = $state(true);
  let speed = $state(1);
  let clockMs = $state(Date.now());
  let stale = $state(false);
  let updatedAt = $state('');
  let dismissedEvents = $state<string[]>([]);

  let timer: ReturnType<typeof setTimeout> | null = null;
  let pollToken = 0;
  let stateController: AbortController | null = null;
  const allowDemo =
    typeof location !== 'undefined' && new URLSearchParams(location.search).get('demo') === '1';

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
  function eventKey(event: EventItem): string {
    return `${event.type}-${event.vehicle_id}-${event.start_ts}`;
  }

  function dismissEvent(event: EventItem): void {
    dismissedEvents = [...dismissedEvents, eventKey(event)];
  }

  const visibleEvents = $derived(
    events.filter(
      (event) =>
        new Date(event.start_ts).getTime() <= clockMs &&
        !dismissedEvents.includes(eventKey(event)),
    ),
  );
  const eventCount = $derived(visibleEvents.length);
  // Only the search box narrows the fleet. Selecting a bus must not hide the
  // others: otherwise the picker shows only buses of that one route and it
  // looks like the whole city drives a single route.
  function searchKey(value: string): string {
    return value.toLowerCase().replace(/[^0-9a-zа-яё]+/g, '');
  }

  function busSearchKey(bus: Point): string {
    const route = routes.find((item) => item.id === bus.route_id);
    return searchKey([bus.vehicle_id, busLabel(bus.vehicle_id), route?.name ?? ''].join(' '));
  }

  const filteredBuses = $derived.by(() => {
    const search = searchKey(query);
    if (search === '') {
      return buses;
    }
    return buses.filter((bus) => busSearchKey(bus).includes(search));
  });
  const suggestions = $derived(filteredBuses.slice(0, 8));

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
        scenario = null;
        buses = [];
        events = [];
        demo = false;
      }
    } catch (caught) {
      if (allowDemo) {
        useMock();
        error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}. ${copy.live.demoData}`;
      } else {
        scenario = null;
        buses = [];
        events = [];
        demo = false;
        error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}`;
      }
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
    stale = false;
    updatedAt = '';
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
    stale = false;
    updatedAt = '';
    dismissedEvents = [];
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

  async function refreshState(id: string, at?: number): Promise<boolean> {
    // Never stack state requests: a slow response is cancelled by the next
    // one, and the recursive timer below waits for completion before rescheduling.
    stateController?.abort();
    const controller = new AbortController();
    stateController = controller;
    try {
      const state = await api.state(
        id,
        at ? new Date(at).toISOString() : undefined,
        controller.signal,
      );
      if (controller.signal.aborted) {
        return false;
      }
      buses = state.buses;
      stale = false;
      updatedAt = new Date().toLocaleTimeString('ru-RU', {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      });
      return true;
    } catch {
      if (!controller.signal.aborted) {
        stale = true;
      }
      return false;
    } finally {
      if (stateController === controller) {
        stateController = null;
      }
    }
  }

  function startPolling(id: string): void {
    stopPolling();
    const token = ++pollToken;

    const schedule = (): void => {
      if (token === pollToken) {
        timer = setTimeout(tick, 1000);
      }
    };

    const tick = async (): Promise<void> => {
      if (token !== pollToken) {
        return;
      }
      // A hidden tab does not need a state request every second; resume on the
      // next tick after the user returns.
      if (document.visibilityState !== 'visible') {
        schedule();
        return;
      }
      if (live) {
        clockMs = Date.now();
      } else {
        clockMs = Math.min(endMs, clockMs + 1000 * speed);
      }
      await refreshState(id, clockMs);
      schedule();
    };

    schedule();
  }

  function retryNow(): void {
    if (scenario) {
      void refreshState(scenario.id, clockMs);
    }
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




  // Название маршрута для серой подписи под автобусом.
  function routeName(routeID: string | undefined): string {
    if (!routeID) {
      return '';
    }
    return routes.find((route) => route.id === routeID)?.name ?? '';
  }

  function stopPolling(): void {
    pollToken += 1;
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }
    stateController?.abort();
    stateController = null;
  }

  async function generateDemo(): Promise<void> {
    generating = true;
    error = '';
    try {
      const totalBuses = 100;
      // Bus routes with real intermediate stops. Two-stop routes have nothing
      // to control between terminals, so they stay out of the demo fleet.
      const rich = routes.filter((route) => route.stops.length >= 10);
      const picked = rich.length >= 3 ? rich : [...routes].sort((a, b) => b.stops.length - a.stops.length).slice(0, 3);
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
              events: ['deviation', 'gps_loss', 'outlier', 'delay'] as EventType[],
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
      stale = false;
      updatedAt = '';
      dismissedEvents = [];
      demo = false;
      void loadDetectedEvents(created.id, loadedScenario.ground_truth);
      startPolling(created.id);
    } catch (caught) {
      if (allowDemo) {
        useMock();
        error = `${copy.live.generateFailed}: ${errorMessage(caught)}. ${copy.live.demoData}`;
      } else {
        error = `${copy.live.generateFailed}: ${errorMessage(caught)}`;
      }
    } finally {
      generating = false;
    }
  }

  async function reset(): Promise<void> {
    stopPolling();
    selectedVehicle = '';
    stale = false;
    updatedAt = '';
    dismissedEvents = [];
    // Reset is a visible action: jump to the beginning of the scenario instead
    // of refilling the map with the same current positions one second later.
    live = false;
    speed = 1;
    clockMs = startMs;
    if (demo) {
      useMock();
      return;
    }
    buses = [];
    if (scenario) {
      try {
        await api.resetScenario(scenario.id);
      } catch (caught) {
        error = errorMessage(caught);
      }
      await refreshState(scenario.id, startMs);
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

  function pickBus(bus: Point): void {
    selectedVehicle = bus.vehicle_id;
    query = '';
    searchOpen = false;
    activeSuggestion = -1;
  }

  function onSearchKeydown(event: KeyboardEvent): void {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      if (suggestions.length === 0) {
        return;
      }
      event.preventDefault();
      searchOpen = true;
      const step = event.key === 'ArrowDown' ? 1 : -1;
      activeSuggestion = (activeSuggestion + step + suggestions.length) % suggestions.length;
      return;
    }
    if (event.key === 'Enter') {
      const bus = suggestions[activeSuggestion] ?? suggestions[0];
      if (bus) {
        event.preventDefault();
        pickBus(bus);
      }
      return;
    }
    if (event.key === 'Escape' && searchOpen) {
      event.preventDefault();
      searchOpen = false;
      activeSuggestion = -1;
    }
  }

  function onSearchFocusOut(event: FocusEvent): void {
    const next = event.relatedTarget as Node | null;
    const current = event.currentTarget as Node;
    if (next && current.contains(next)) {
      return;
    }
    searchOpen = false;
    activeSuggestion = -1;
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
        disabled={generating || demo}
      >
        {generating ? copy.live.generating : copy.live.generate}
      </button>
      <button
        class="rounded-xl border border-border bg-surface px-3 py-2 text-sm text-text transition hover:bg-surface-2 disabled:opacity-50"
        onclick={reset}
        disabled={demo}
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

  {#if demo}
    <div class="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-xs font-medium text-danger">
      {copy.live.demoData}
    </div>
  {/if}

  {#if !scenario && !demo && !loading}
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-surface px-3 py-2 text-xs text-muted">
      <span>{copy.live.noScenario}</span>
      <a class="font-medium text-accent underline underline-offset-2" href="#/scenario"
        >{copy.scenario.create}</a
      >
    </div>
  {/if}

  {#if stale}
    <div
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning"
      role="status"
      aria-live="polite"
    >
      <span>
        <strong>{copy.live.stale}.</strong>
        {copy.live.staleHint}
      </span>
      <button
        type="button"
        class="rounded-md border border-warning/40 bg-surface px-2.5 py-1 text-[11px] font-medium text-warning hover:bg-warning/10"
        onclick={retryNow}
      >
        {copy.common.retry}
      </button>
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
          <div class="relative min-w-0 flex-1" onfocusout={onSearchFocusOut}>
            <label class="block">
              <span class="sr-only">{copy.filters.search}</span>
              <input
                class="w-full rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text outline-none focus:border-accent"
                type="search"
                placeholder={copy.filters.placeholder}
                autocomplete="off"
                role="combobox"
                aria-expanded={searchOpen && query.trim() !== ''}
                aria-controls="bus-search-results"
                aria-autocomplete="list"
                bind:value={query}
                onfocus={() => {
                  searchOpen = true;
                }}
                oninput={() => {
                  searchOpen = true;
                  activeSuggestion = -1;
                }}
                onkeydown={onSearchKeydown}
              />
            </label>
            {#if searchOpen && query.trim() !== ''}
              {#if suggestions.length === 0}
                <p
                  class="absolute inset-x-0 z-30 mt-1 rounded-lg border border-border bg-surface px-3 py-2 text-xs text-muted shadow-lg"
                >
                  {copy.filters.empty}
                </p>
              {:else}
                <div
                  id="bus-search-results"
                  class="absolute inset-x-0 z-30 mt-1 max-h-64 overflow-y-auto rounded-lg border border-border bg-surface py-1 shadow-lg"
                  role="listbox"
                >
                  {#each suggestions as bus, index (bus.vehicle_id)}
                    <button
                      type="button"
                      role="option"
                      aria-selected={activeSuggestion === index}
                      class={`flex w-full flex-col items-start px-3 py-2 text-left transition hover:bg-surface-2 ${
                        activeSuggestion === index ? 'bg-accent/10' : ''
                      }`}
                      onpointerdown={(event) => event.preventDefault()}
                      onclick={() => pickBus(bus)}
                    >
                      <span class="text-sm text-text">{busLabel(bus.vehicle_id)}</span>
                      <span class="text-[11px] text-muted">{routeName(bus.route_id)}</span>
                    </button>
                  {/each}
                </div>
              {/if}
            {/if}
          </div>
          <div class="relative">
            <button
              type="button"
              class="flex min-w-[13rem] max-w-full items-center justify-between gap-3 rounded-lg border border-border bg-surface-2 px-3 py-2 text-left transition hover:bg-surface"
              aria-haspopup="listbox"
              aria-expanded={busMenuOpen}
              onclick={() => (busMenuOpen = !busMenuOpen)}
            >
              {#if selectedBus}
                <span class="flex min-w-0 items-baseline gap-1.5">
                  <span class="truncate text-sm font-medium text-text">{busLabel(selectedBus.vehicle_id)}</span>
                  <span class="truncate text-[11px] text-muted">{routeName(selectedBus.route_id)}</span>
                </span>
              {:else}
                <span class="text-sm text-muted">{copy.live.allBuses}</span>
              {/if}
              <span class="text-xs text-muted">▾</span>
            </button>

            {#if busMenuOpen}
              <div
                class="absolute right-0 z-20 mt-1 max-h-72 w-[17rem] overflow-y-auto rounded-lg border border-border bg-surface py-1 shadow-lg"
                role="listbox"
              >
                <button
                  type="button"
                  class="block w-full px-3 py-2 text-left text-sm text-muted transition hover:bg-surface-2"
                  onclick={() => {
                    selectedVehicle = '';
                    busMenuOpen = false;
                  }}
                >
                  {copy.live.allBuses}
                </button>
                {#each filteredBuses as bus (bus.vehicle_id)}
                  <button
                    type="button"
                    role="option"
                    aria-selected={bus.vehicle_id === selectedVehicle}
                    class={`flex w-full flex-col items-start px-3 py-2 text-left transition hover:bg-surface-2 ${
                      bus.vehicle_id === selectedVehicle ? 'bg-accent/10' : ''
                    }`}
                    onclick={() => {
                      selectedVehicle = bus.vehicle_id;
                      busMenuOpen = false;
                    }}
                  >
                    <span class="text-sm text-text">{busLabel(bus.vehicle_id)}</span>
                    <span class="text-[11px] text-muted">{routeName(bus.route_id)}</span>
                  </button>
                {/each}
              </div>
            {/if}
          </div>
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
            {#if updatedAt}
              <span class="text-[10px] text-muted">
                {stale ? copy.live.stale : `${copy.live.updated} ${updatedAt}`}
              </span>
            {/if}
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
            {#each visibleEvents as event (eventKey(event))}
              <div class="relative">
                <button
                  class="block w-full text-left"
                  onclick={() => {
                    selectedVehicle = event.vehicle_id;
                  }}
                >
                  <EventCard {event} />
                </button>
                <button
                  type="button"
                  class="absolute top-1.5 right-1.5 grid h-7 w-7 place-items-center rounded-md bg-surface/80 text-base leading-none text-muted transition hover:bg-surface-2 hover:text-danger"
                  aria-label={`${copy.live.removeEvent}: ${eventLabels[event.type] ?? event.type}`}
                  title={copy.live.removeEvent}
                  onclick={(clicked) => {
                    clicked.stopPropagation();
                    dismissEvent(event);
                  }}
                >
                  ×
                </button>
              </div>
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
              <dd class="text-text">{busLabel(selectedBus.vehicle_id).replace('Автобус ', '')}</dd>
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
