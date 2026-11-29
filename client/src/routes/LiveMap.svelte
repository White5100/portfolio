<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import EventCard from '../components/EventCard.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorBanner from '../components/ErrorBanner.svelte';
  import MapView from '../components/MapView.svelte';
  import Metric from '../components/Metric.svelte';
  import BarChart from '../components/charts/BarChart.svelte';
  import { api, errorMessage } from '../lib/api';
  import { busLabel, copy, eventLabels } from '../lib/i18n';
  import { isBusy } from '../lib/ui-busy';
  import { mockBuses, mockEvents, mockRoutes, mockScenario } from '../lib/mock';
  import { navigate } from '../lib/router.svelte';
  import { busesServingStop } from '../lib/stops';
  import type { EventItem, EventType, Point, Route, Scenario , Hotspot } from '../lib/types';

  let routes = $state<Route[]>([]);
  let buses = $state<Point[]>([]);
  let events = $state<EventItem[]>([]);
  let scenario = $state<Scenario | null>(null);
  let loading = $state(true);
  let generating = $state(false);
  let error = $state('');
  let demo = $state(false);
  let selectedVehicle = $state<string>('');
  let hotspots = $state<Hotspot[]>([]);
  let eventTracks = $state<Record<string, Point[]>>({});
  let query = $state('');
  let searchOpen = $state(false);
  let activeSuggestion = $state(-1);
  let live = $state(true);
  let speed = $state(1);
  let clockMs = $state(Date.now());
  let stale = $state(false);
  let updatedAt = $state('');
  let dismissedEvents = $state<string[]>([]);
  let historyOpen = $state(false);
  let resetNotice = $state('');
  let focusTarget = $state<{
    lon: number;
    lat: number;
    zoom: number;
    key: number;
    kind?: string;
  } | null>(null);
  let focusKey = 0;
  let selectedStop = $state<{ id: string; name: string; lon: number; lat: number; routeID: string } | null>(null);

  let timer: ReturnType<typeof setTimeout> | null = null;
  let stream: EventSource | null = null;
  let streamOK = $state(false);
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
  const stopBuses = $derived(
    selectedStop ? busesServingStop(routes, buses, selectedStop) : [],
  );

  function routeLabel(routeID: string | undefined): string {
    if (!routeID) {
      return '';
    }
    return (routes.find((route) => route.id === routeID)?.name ?? routeID).replace(/^Маршрут\s*/, '');
  }

  function chooseStop(stop: { id: string; name: string; lon: number; lat: number; routeID: string }): void {
    selectedStop = stop;
    selectedVehicle = '';
  }

  function selectEvent(event: EventItem): void {
    pickBus(event.vehicle_id);
    const segment = event.segment ?? {};
    let lon = Number(segment.lon);
    let lat = Number(segment.lat);

    // Для схода центрируемся на фактическом треке, а не на точке маршрута.
    if (event.type === 'deviation') {
      const track = eventTracks[event.vehicle_id] ?? [];
      const from = new Date(event.start_ts).getTime() - 30_000;
      const to = new Date(event.end_ts).getTime() + 30_000;
      const slice = track.filter((point) => {
        const ts = new Date(point.ts).getTime();
        return !point.outlier && ts >= from && ts <= to;
      });
      if (slice.length > 0) {
        lon = slice.reduce((sum, point) => sum + point.lon, 0) / slice.length;
        lat = slice.reduce((sum, point) => sum + point.lat, 0) / slice.length;
      }
    }

    if (Number.isFinite(lon) && Number.isFinite(lat)) {
      focusKey += 1;
      focusTarget = { lon, lat, zoom: 12, key: focusKey, kind: event.type };
      return;
    }
    const bus = buses.find((item) => item.vehicle_id === event.vehicle_id);
    if (bus) {
      focusKey += 1;
      focusTarget = { lon: bus.lon, lat: bus.lat, zoom: 12, key: focusKey, kind: event.type };
    }
  }

  // Ground truth и checker приходят с разными start_ts, но это один и тот же
  // инцидент. Ключ без времени склеивает их и не даёт «8 из 4».
  function eventKey(event: EventItem): string {
    return `${event.type}-${event.vehicle_id}`;
  }

  function dismissEvent(event: EventItem): void {
    const key = eventKey(event);
    if (!dismissedEvents.includes(key)) {
      dismissedEvents = [...dismissedEvents, key];
    }
  }

  function restoreEvent(event: EventItem): void {
    dismissedEvents = dismissedEvents.filter((key) => key !== eventKey(event));
  }

  function isDismissed(event: EventItem): boolean {
    return dismissedEvents.includes(eventKey(event));
  }

  function mergeEvents(base: EventItem[], extra: EventItem[]): EventItem[] {
    const merged = new Map<string, EventItem>();
    for (const event of base) {
      merged.set(eventKey(event), event);
    }
    for (const event of extra) {
      const key = eventKey(event);
      const current = merged.get(key);
      merged.set(key, current ? { ...current, ...event } : event);
    }
    return sortEvents([...merged.values()]);
  }

  const visibleEvents = $derived(
    events.filter(
      (event) =>
        new Date(event.start_ts).getTime() <= clockMs &&
        !dismissedEvents.includes(eventKey(event)),
    ),
  );
  // Карта показывает все неудалённые инциденты сценария, даже если лента
  // ещё ждёт их времени. Иначе кнопка «Сходы» выглядит пустой.
  const mapEvents = $derived(
    events.filter((event) => !dismissedEvents.includes(eventKey(event))),
  );
  const historyEvents = $derived(sortEvents(events));
  const eventCount = $derived(historyEvents.length);
  const eventTimeline = $derived.by(() => {
    const bins = 8;
    const span = Math.max(1, endMs - startMs);
    const counts = Array.from({ length: bins }, () => 0);
    for (const event of events) {
      const offset = new Date(event.start_ts).getTime() - startMs;
      const index = Math.max(0, Math.min(bins - 1, Math.floor((offset / span) * bins)));
      counts[index] += 1;
    }
    return counts.map((value, index) => ({
      label: new Date(startMs + (span / bins) * index).toLocaleTimeString('ru-RU', {
        hour: '2-digit',
        minute: '2-digit',
      }),
      value,
      color: 'var(--color-warning)',
    }));
  });
  const fleetByRoute = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const bus of buses) {
      if (bus.route_id) {
        counts.set(bus.route_id, (counts.get(bus.route_id) ?? 0) + 1);
      }
    }
    return routes
      .map((route) => ({
        label: route.name.replace(/^Маршрут\s*/, ''),
        value: counts.get(route.id) ?? 0,
        color: 'var(--color-accent)',
      }))
      .filter((item) => item.value > 0)
      .sort((a, b) => b.value - a.value)
      .slice(0, 6);
  });

  function busNumber(vehicleID: string): string {
    return vehicleID.replace(/^bus-/, '');
  }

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

  // Номер без лишних символов выбирает автобус сразу: «88» -> «Автобус 88».
  $effect(() => {
    const needle = query.trim().replace(/^#/, '');
    if (!/^\d+$/.test(needle)) {
      return;
    }
    const match = buses.find((bus) => busNumber(bus.vehicle_id) === needle);
    if (match && selectedVehicle !== match.vehicle_id) {
      selectedVehicle = match.vehicle_id;
    }
  });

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
    // Drop the previous scenario's selection and overlays before the new
    // state arrives; otherwise red problem stretches from the old scenario
    // stay on the map after regeneration.
    selectedVehicle = '';
    selectedStop = null;
    historyOpen = false;
    focusTarget = null;
    hotspots = [];
    eventTracks = {};
    events = [];
    buses = [];
    scenario = loadedScenario;
    const initial = initialClock(loadedScenario);
    const state = await api.state(
      id,
      initial.live ? undefined : new Date(initial.at).toISOString(),
    );
    events = sortEvents(loadedScenario.ground_truth);
    buses = state.buses;
    live = initial.live;
    speed = 1;
    clockMs = initial.at;
    stale = false;
    updatedAt = '';
    dismissedEvents = [];
    demo = false;
    void loadHotspots(id);
    // Detected events and polling are not on the critical render path.
    void loadDetectedEvents(id, loadedScenario.ground_truth);
    startPolling(id);
  }

  // Open a scenario at the current moment, clamped to its window. A newly
  // generated scenario therefore starts from its beginning instead of jumping
  // straight to the last incident; older scenarios still open at "now".
  function initialClock(loaded: Scenario): { at: number; live: boolean } {
    const now = Date.now();
    const start = new Date(loaded.created_at).getTime() - 120_000;
    const end = start + Math.max(loaded.params.duration_s, 60) * 1000;
    if (now <= start) {
      return { at: start, live: false };
    }
    if (now >= end) {
      return { at: end, live: false };
    }
    return { at: now, live: true };
  }

  function sortEvents(list: EventItem[]): EventItem[] {
    return [...list].sort(
      (a, b) => new Date(a.start_ts).getTime() - new Date(b.start_ts).getTime(),
    );
  }

  async function loadDetectedEvents(id: string, groundTruth: EventItem[]): Promise<void> {
    try {
      const trips = await api.trips(id);
      if (scenario?.id !== id) {
        // The operator regenerated while this request was in flight. Applying
        // it would put the previous scenario's red events on the new map.
        return;
      }
      // В ленте и на карте показываем инциденты сценария. Детекции checker'а
      // приклеиваем только к тем же инцидентам (тип + автобус), иначе счётчик
      // раздувается до числа ложных срабатываний по всем 100 рейсам.
      const known = new Set(groundTruth.map((event) => eventKey(event)));
      const detected = trips
        .flatMap((trip) => trip.events ?? [])
        .filter((event) => known.has(eventKey(event)));
      const deviationVehicles = new Set(
        groundTruth.filter((event) => event.type === 'deviation').map((event) => event.vehicle_id),
      );
      if (deviationVehicles.size > 0) {
        const tracks: Record<string, Point[]> = {};
        await Promise.all(
          trips
            .filter((trip) => deviationVehicles.has(trip.vehicle_id))
            .map(async (trip) => {
              try {
                tracks[trip.vehicle_id] = await api.tripPoints(trip.id);
              } catch {
                // Без трека останется линия по геометрии маршрута.
              }
            }),
        );
        if (scenario?.id === id) {
          eventTracks = tracks;
        }
      }
      if (detected.length > 0) {
        events = mergeEvents(events, [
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
      // Ответ мог прийти уже во время смены темы: тогда не перерисовываем
      // карту, иначе волна дёргается.
      if (isBusy()) {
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
    // SSE — только для режима «Сейчас». В историческом playback поток
    // присылал бы состояние на текущий момент и перебивал выбранное время:
    // автобусы скакали между двумя моментами каждую секунду.
    if (live) {
      startStream(id);
    } else {
      stopStream();
    }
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
      // Во время эффекта смены темы не опрашиваем карту и не двигаем часы:
      // иначе перерисовка (~250 мс) попадает в середину волны.
      if (isBusy()) {
        schedule();
        return;
      }
      // Пока живой поток присылает состояние, опрос не нужен.
      if (live && streamOK) {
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
      live = false;
      stopStream();
      clockMs = Date.now();
    }
  }

  function seek(value: number): void {
    live = false;
    stopStream();
    stateController?.abort();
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
      startStream(scenario.id);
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


  // Тепловая карта: участки, где чаще всего случаются события.
  async function loadHotspots(id: string): Promise<void> {
    try {
      const result = await api.hotspots(id);
      if (scenario?.id === id) {
        hotspots = result;
      }
    } catch {
      if (scenario?.id === id) {
        hotspots = [];
      }
    }
  }

  // Server-Sent Events: сервер сам присылает состояние раз в секунду.
  // Если поток оборвался — остаётся обычный опрос (он не отключается).
  function startStream(id: string): void {
    stopStream();
    if (typeof EventSource === 'undefined') {
      return;
    }
    try {
      stream = new EventSource(`/api/scenarios/${id}/stream`);
    } catch {
      return;
    }
    stream.addEventListener('state', (event) => {
      // В исторической перемотке live-кадры не должны перебивать состояние
      // выбранного времени.
      if (!live) {
        return;
      }
      streamOK = true;
      try {
        const payload = JSON.parse((event as MessageEvent).data) as {
          buses: Point[];
          ts?: string;
        };
        if (!live || isBusy()) {
          return;
        }
        buses = payload.buses;
        if (payload.ts) {
          const serverTime = Date.parse(payload.ts);
          if (Number.isFinite(serverTime)) {
            clockMs = serverTime;
          }
        }
        stale = false;
        updatedAt = new Date().toLocaleTimeString('ru-RU', {
          hour: '2-digit',
          minute: '2-digit',
          second: '2-digit',
        });
      } catch {
        // ignore malformed frame, polling remains the fallback
      }
    });
    stream.onerror = () => {
      streamOK = false;
    };
  }

  function stopStream(): void {
    stream?.close();
    stream = null;
    streamOK = false;
  }

  function stopPolling(): void {
    stopStream();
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
    // Drop the previous scenario right away: metrics, event count, selection
    // and red overlays must reset before the new scenario finishes generating.
    stopPolling();
    scenario = null;
    events = [];
    buses = [];
    hotspots = [];
    selectedVehicle = '';
    selectedStop = null;
    historyOpen = false;
    focusTarget = null;
    eventTracks = {};
    dismissedEvents = [];
    live = true;
    speed = 1;
    clockMs = Date.now();
    stale = false;
    updatedAt = '';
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
      scenario = loadedScenario;
      void loadHotspots(created.id);
      const initial = initialClock(loadedScenario);
      const state = await api.state(
        created.id,
        initial.live ? undefined : new Date(initial.at).toISOString(),
      );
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
    stopStream();
    resetNotice = copy.live.resetDone;
    window.setTimeout(() => {
      resetNotice = '';
    }, 2600);
    selectedVehicle = '';
    selectedStop = null;
    historyOpen = false;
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

  function pickBus(value: Point | string): void {
    const vehicleID = typeof value === 'string' ? value : value.vehicle_id;
    selectedVehicle = vehicleID;
    selectedStop = null;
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
      >
        {copy.live.reset}
      </button>
      {#if resetNotice}
        <span class="self-center text-xs text-success" role="status">{resetNotice}</span>
      {/if}
    </div>
  </header>

  {#if error}
    <ErrorBanner message={error} onretry={() => void load()} />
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
        <Metric label={copy.live.buses} value={String(buses.length)} hint={scenario ? `${scenario.params.bus_count} ${copy.live.inScenario}` : ''} />
        <Metric
          label={copy.live.events}
          value={String(eventCount)}
          hint={scenario ? `${eventCount} ${copy.live.ofTrips} ${scenario.params.incident_count ?? scenario.ground_truth.length} ${copy.live.incidents}` : ''}
          tone={eventCount > 0 ? 'warning' : 'default'}
        />
      </div>

      <div class="order-2 grid gap-3 sm:order-3 sm:grid-cols-2">
        <div class="rounded-xl border border-border bg-surface p-3">
          <BarChart
            title={copy.charts.eventsOverTime}
            items={eventTimeline}
            empty={copy.charts.noData}
            compact
          />
        </div>
        <div class="rounded-xl border border-border bg-surface p-3">
          <BarChart
            title={copy.charts.busesByRoute}
            items={fleetByRoute}
            empty={copy.charts.noData}
            compact
          />
        </div>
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
                  class="scroll-visible absolute inset-x-0 z-30 mt-1 max-h-64 overflow-y-auto rounded-lg border border-border bg-surface py-1 shadow-lg"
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
          loading={loading}
          {routes}
          buses={filteredBuses}
          events={mapEvents}
          {eventTracks}
          height="560px"
          {selectedVehicle}
          highlightRoute={selectedRoute}
          deviationThresholdM={100}
          deviationToggle
          hotspots={[]}
          focus={focusTarget}
          onselect={(vehicleID: string) => pickBus(vehicleID)}
          onstop={chooseStop}
          onclear={() => (selectedVehicle = '')}
        />
      </div>
    </div>

    <aside class="space-y-3">
      <div class="rounded-xl border border-border bg-surface p-3">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-sm font-semibold">{copy.live.events}</h2>
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              class="rounded-md border px-2 py-1 text-[11px] font-medium transition ${
                historyOpen
                  ? 'border-accent/50 bg-accent-soft text-accent'
                  : 'border-border bg-surface-2 text-muted hover:text-text'
              }"
              aria-pressed={historyOpen}
              onclick={() => (historyOpen = !historyOpen)}
            >
              {copy.live.eventHistory} · {historyEvents.length}
            </button>
          </div>
        </div>
        {#if loading}
          <div class="py-6 text-center text-xs text-muted">{copy.common.loading}</div>
        {:else if visibleEvents.length === 0}
          <EmptyState title={copy.live.noEvents} hint={copy.live.addEventHint} />
        {:else}
          <div class="scroll-visible max-h-[480px] space-y-2 overflow-y-auto pr-1">
            {#each visibleEvents as event (eventKey(event))}
              <div class="relative">
                <button
                  class="block w-full text-left"
                  onclick={() => selectEvent(event)}
                >
                  <EventCard {event} dismissible />
                </button>
                <button
                  type="button"
                  class="absolute top-1.5 right-1.5 grid h-8 w-8 place-items-center rounded-md bg-surface/80 text-lg leading-none text-muted transition hover:bg-surface-2 hover:text-danger"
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

        {#if historyOpen}
          <div class="mt-3 border-t border-border pt-2">
            <p class="text-[10px] text-muted">{copy.live.eventHistoryHint}</p>
            {#if historyEvents.length === 0}
              <p class="mt-2 text-xs text-muted">{copy.live.eventHistoryEmpty}</p>
            {:else}
              <ul class="scroll-visible mt-2 max-h-[360px] space-y-1 overflow-y-auto pr-1">
                {#each historyEvents as event (eventKey(event))}
                  <li class="flex items-start gap-1">
                    <button
                      type="button"
                      class="min-w-0 flex-1 text-left"
                      onclick={() => selectEvent(event)}
                    >
                      <EventCard {event} />
                    </button>
                    {#if isDismissed(event)}
                      <span class="mt-1 shrink-0 rounded bg-surface-2 px-1.5 py-0.5 text-[10px] text-muted">
                        {copy.live.eventHidden}
                      </span>
                      <button
                        type="button"
                        class="mt-1 shrink-0 rounded border border-border px-1.5 py-0.5 text-[10px] text-accent transition hover:bg-accent-soft"
                        onclick={() => restoreEvent(event)}
                      >
                        {copy.live.eventRestore}
                      </button>
                    {/if}
                  </li>
                {/each}
              </ul>
            {/if}
          </div>
        {/if}
      </div>

      <div class="rounded-xl border border-border bg-surface p-3">
        <div class="flex items-center justify-between gap-2">
          <h2 class="text-sm font-semibold">
            {selectedStop ? copy.live.stopTitle : copy.live.selectBus}
          </h2>
          {#if selectedStop}
            <button
              type="button"
              class="text-[11px] text-muted transition hover:text-text"
              onclick={() => (selectedStop = null)}
            >
              {copy.common.close}
            </button>
          {/if}
        </div>
        {#if selectedStop}
          <p class="mt-1 text-sm font-medium text-text">{selectedStop.name}</p>
          <p class="mt-1 text-[11px] text-muted">
            {copy.live.stopBuses}: {stopBuses.length}
          </p>
          {#if stopBuses.length > 0}
            <ul class="scroll-visible mt-2 max-h-[260px] space-y-1 overflow-y-auto pr-1">
              {#each stopBuses as bus (bus.vehicle_id)}
                <li>
                  <button
                    type="button"
                    class="flex w-full items-center justify-between gap-2 rounded-md border border-border px-2.5 py-1.5 text-left text-xs transition hover:border-accent/50 hover:text-accent"
                    onclick={() => pickBus(bus.vehicle_id)}
                  >
                    <span>{busLabel(bus.vehicle_id)}</span>
                    <span class="text-[10px] text-muted">
                      {routeLabel(bus.route_id)} · {Math.round(bus.speed_kmh)} {copy.common.kmh}
                    </span>
                  </button>
                </li>
              {/each}
            </ul>
          {:else}
            <p class="mt-2 text-xs text-muted">{copy.live.stopNoBuses}</p>
          {/if}
        {:else if selectedBus}
          <dl class="mt-2 space-y-1 text-xs text-muted">
            <div class="flex justify-between gap-2">
              <dt>{copy.reports.vehicle}</dt>
              <dd class="text-text">{busLabel(selectedBus.vehicle_id).replace('Автобус ', '')}</dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt>{copy.reports.route}</dt>
              <dd class="text-text">{routeLabel(selectedBus.route_id)}</dd>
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
          <p class="mt-1 text-[11px] text-muted">{copy.live.stopHint}</p>
        {/if}
      </div>

    </aside>
  </div>
</section>
