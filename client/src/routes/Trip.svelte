<script lang="ts">
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorBanner from '../components/ErrorBanner.svelte';
  import EventCard from '../components/EventCard.svelte';
  import MapView from '../components/MapView.svelte';
  import Metric from '../components/Metric.svelte';
  import VerdictBadge from '../components/VerdictBadge.svelte';
  import { api, ApiError, errorMessage } from '../lib/api';
  import { busLabel, copy } from '../lib/i18n';
  import { mockRouteByID, mockTripByID } from '../lib/mock';
  import type { Point, Route, Trip } from '../lib/types';

  let { tripID }: { tripID: string } = $props();

  let trip = $state<Trip | null>(null);
  let route = $state<Route | null>(null);
  let track = $state<Point[]>([]);
  let loading = $state(true);
  let error = $state('');

  $effect(() => {
    void load(tripID);
  });

  async function load(id: string): Promise<void> {
    loading = true;
    error = '';
    trip = null;
    route = null;
    track = [];
    if (!id) {
      loading = false;
      return;
    }
    try {
      const loaded = await api.trip(id);
      trip = loaded;
      const routes = await api.routes();
      route = routes.find((item) => item.id === loaded.route_id) ?? null;
      void loadTrack(id);
    } catch (caught) {
      const fallback = mockTripByID(id);
      if (fallback) {
        trip = fallback;
        route = mockRouteByID(fallback.route_id) ?? null;
        error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}. ${copy.trip.apiFallback}`;
      } else if (caught instanceof ApiError && caught.status === 404) {
        // A missing trip is not an API failure: the empty state below says it
        // in plain language, so there is no need for a raw server message.
        error = '';
      } else {
        error = errorMessage(caught);
      }
    } finally {
      loading = false;
    }
  }

  async function loadTrack(id: string): Promise<void> {
    try {
      track = await api.tripPoints(id);
    } catch {
      // The trip card still works without the GPS track.
      track = [];
    }
  }

  function minutes(seconds: number): string {
    return `${(seconds / 60).toFixed(1)} ${copy.common.minutes}`;
  }

  const events = $derived(trip?.events ?? []);
  const routeList = $derived(route ? [route] : []);
</script>

<section class="space-y-4">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <a href="#/" class="text-xs text-accent hover:underline">← {copy.nav.live}</a>
      <h1 class="mt-1 text-[22px] leading-tight font-semibold tracking-tight">
        {copy.trip.title} {trip ? busLabel(trip.vehicle_id).replace('Автобус ', '') : ''}
      </h1>
      <p class="mt-1 text-sm text-muted">
        {route ? route.name : loading ? copy.common.loading : ''}
      </p>
    </div>
    {#if trip}
      <VerdictBadge verdict={trip.verdict} />
    {/if}
  </header>

  {#if error}
    <ErrorBanner message={error} onretry={() => void load(tripID)} />
  {/if}

  {#if loading}
    <div class="rounded-xl border border-border bg-surface p-8 text-center text-sm text-muted">
      {copy.common.loading}
    </div>
  {:else if !trip}
    <EmptyState title={copy.trip.noTrip} hint={copy.trip.noTripHint} />
  {:else}
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Metric label={copy.trip.stopsPassed} value={`${trip.metrics.stops_passed_pct.toFixed(0)}%`} tone={trip.metrics.stops_passed_pct < (trip.rules?.stops.threshold ?? 50) ? 'warning' : 'success'} />
      <Metric label={copy.trip.avgDelay} value={minutes(trip.metrics.avg_delay_s)} tone={Math.abs(trip.metrics.avg_delay_s) > (trip.rules?.late_tolerance_s ?? 900) ? 'danger' : 'default'} />
      <Metric label={copy.trip.maxDeviation} value={`${Math.round(trip.metrics.max_deviation_m)} ${copy.common.meters}`} tone={trip.metrics.max_deviation_m > (trip.rules?.deviation.threshold ?? 100) ? 'danger' : 'default'} />
      <Metric label={copy.trip.eventsCount} value={String(events.length)} tone={events.length > 0 ? 'warning' : 'success'} />
    </div>

    {#if trip.rules}
      <div class="flex flex-wrap gap-2 text-[11px]">
        <span
          class={`rounded-lg border px-2.5 py-1 ${trip.rules.deviation.ok ? 'border-success/40 bg-success/10 text-success' : 'border-danger/40 bg-danger/10 text-danger'}`}
        >
          {copy.trip.deviationRule}: {Math.round(trip.rules.deviation.actual ?? 0)} /
          {Math.round(trip.rules.deviation.threshold ?? 0)} {copy.common.meters}
        </span>
        <span
          class={`rounded-lg border px-2.5 py-1 ${!trip.rules.control_points.applicable || trip.rules.control_points.ok ? 'border-border bg-surface text-muted' : 'border-danger/40 bg-danger/10 text-danger'}`}
        >
          {copy.trip.checkpointRule}:
          {#if trip.rules.control_points.applicable}
            {trip.rules.control_points.passed ?? 0}/{trip.rules.control_points.total ?? 0}
          {:else}
            —
          {/if}
        </span>
        <span
          class={`rounded-lg border px-2.5 py-1 ${!trip.rules.stops.applicable || trip.rules.stops.ok ? 'border-border bg-surface text-muted' : 'border-danger/40 bg-danger/10 text-danger'}`}
        >
          {copy.trip.stopsRule}: {(trip.rules.stops.actual ?? 0).toFixed(0)}% ·
          {copy.trip.thresholdShort} {(trip.rules.stops.threshold ?? 0).toFixed(0)}%
        </span>
        <span class="rounded-lg border border-border bg-surface px-2.5 py-1 text-muted">
          {copy.trip.combineRule}: {trip.rules.combine === 'and' ? copy.quality.combineAnd : copy.quality.combineOr}
        </span>
      </div>
    {/if}

    <div class="grid gap-4 xl:grid-cols-[minmax(0,1fr)_360px]">
      <MapView
        routes={routeList}
        {events}
        {track}
        height="480px"
        deviationThresholdM={trip.rules?.deviation.threshold ?? 100}
        highlightRoute={route?.id ?? ''}
        loading={loading}
      />

      <aside class="space-y-3">
        <div class="rounded-xl border border-border bg-surface p-4">
          <h2 class="text-sm font-semibold">{copy.trip.reasons}</h2>
          {#if trip.reasons.length === 0}
            <p class="mt-2 text-xs text-muted">{copy.common.empty}</p>
          {:else}
            <ul class="mt-2 space-y-1.5 text-xs text-muted">
              {#each trip.reasons as reason}
                <li class="flex gap-2">
                  <span class="text-accent">•</span>
                  <span>{reason}</span>
                </li>
              {/each}
            </ul>
          {/if}
        </div>

        <div class="rounded-xl border border-border bg-surface p-4">
          <div class="flex items-center justify-between">
            <h2 class="text-sm font-semibold">{copy.trip.events}</h2>
            <span class="text-[11px] text-muted">{events.length}</span>
          </div>
          {#if events.length === 0}
            <p class="mt-2 text-xs text-muted">{copy.common.empty}</p>
          {:else}
            <div class="mt-2 space-y-2">
              {#each events as event}
                <EventCard {event} />
              {/each}
            </div>
          {/if}
        </div>

        <div class="rounded-xl border border-border bg-surface p-4 text-xs text-muted">
          <div class="flex justify-between gap-2">
            <span>ID</span>
            <span class="text-text">{trip.id}</span>
          </div>
          <div class="mt-1 flex justify-between gap-2">
            <span>{copy.reports.route}</span>
            <span class="text-text">{trip.route_id}</span>
          </div>
          <div class="mt-1 flex justify-between gap-2">
            <span>{copy.trip.onTime}</span>
            <span class="text-text">{trip.metrics.on_time_pct.toFixed(0)}%</span>
          </div>
        </div>
      </aside>
    </div>
  {/if}
</section>
