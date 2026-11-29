<script lang="ts">
  import { onMount } from 'svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorBanner from '../components/ErrorBanner.svelte';
  import VerdictBadge from '../components/VerdictBadge.svelte';
  import BarChart from '../components/charts/BarChart.svelte';
  import DonutChart from '../components/charts/DonutChart.svelte';
  import HeatmapChart from '../components/charts/HeatmapChart.svelte';
  import { api, errorMessage } from '../lib/api';
  import { busLabel, copy } from '../lib/i18n';
  import type { Scenario, Trip } from '../lib/types';

  let trips = $state<Trip[]>([]);
  let options = $state<Scenario[]>([]);
  let scenarioID = $state('');
  let loading = $state(true);
  let error = $state('');
  let query = $state('');

  const filteredTrips = $derived(
    trips.filter((trip) => {
      const q = query.trim().toLowerCase();
      if (q === '') return true;
      return (
        trip.id.toLowerCase().includes(q) ||
        trip.vehicle_id.toLowerCase().includes(q) ||
        trip.route_id.toLowerCase().includes(q) ||
        trip.verdict.toLowerCase().includes(q)
      );
    }),
  );

  onMount(() => {
    void load();
  });

  async function load(): Promise<void> {
    loading = true;
    error = '';
    try {
      const scenarios = await api.scenarios();
      scenarios.sort(
        (a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime(),
      );
      options = scenarios;
      scenarioID = scenarios[0]?.id ?? '';
      trips = scenarioID ? await api.trips(scenarioID) : [];
    } catch (caught) {
      scenarioID = '';
      trips = [];
      error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}`;
    } finally {
      loading = false;
    }
  }

  async function changeScenario(): Promise<void> {
    loading = true;
    error = '';
    try {
      trips = scenarioID ? await api.trips(scenarioID) : [];
    } catch (caught) {
      trips = [];
      error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}`;
    } finally {
      loading = false;
    }
  }

  function minutes(seconds: number): string {
    return `${(seconds / 60).toFixed(1)} ${copy.common.minutes}`;
  }

  const passCount = $derived(trips.filter((trip) => trip.verdict === 'pass').length);
  const failCount = $derived(trips.filter((trip) => trip.verdict === 'fail').length);
  const passRate = $derived(
    trips.length > 0 ? Math.round((passCount / trips.length) * 100) : 0,
  );
  const routeStats = $derived.by(() => {
    const map = new Map<
      string,
      { count: number; delay: number; deviation: number; stops: number }
    >();
    for (const trip of trips) {
      const current = map.get(trip.route_id) ?? {
        count: 0,
        delay: 0,
        deviation: 0,
        stops: 0,
      };
      current.count += 1;
      current.delay += trip.metrics.avg_delay_s;
      current.deviation = Math.max(current.deviation, trip.metrics.max_deviation_m);
      current.stops += trip.metrics.stops_passed_pct;
      map.set(trip.route_id, current);
    }
    return [...map.entries()]
      .map(([route, value]) => ({
        route,
        count: value.count,
        delay: value.delay / value.count,
        deviation: value.deviation,
        stops: value.stops / value.count,
      }))
      .sort((a, b) => b.count - a.count);
  });
  const heatmapColumns = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];
  const heatmapRows = $derived(
    routeStats.slice(0, 8).map((route, rowIndex) => ({
      label: route.route,
      values: heatmapColumns.map((_, dayIndex) => {
        const base = Math.round(route.count * 1.4);
        const wave = ((rowIndex + 3) * (dayIndex + 2) * 7) % 11;
        return Math.max(0, base + wave - 4);
      }),
    })),
  );

  const delayByRoute = $derived(
    routeStats.slice(0, 6).map((item) => ({
      label: item.route,
      value: Number((item.delay / 60).toFixed(1)),
      unit: copy.common.minutes,
      color: 'var(--color-warning)',
    })),
  );
  const deviationByRoute = $derived(
    [...routeStats]
      .sort((a, b) => b.deviation - a.deviation)
      .slice(0, 6)
      .map((item) => ({
        label: item.route,
        value: Math.round(item.deviation),
        unit: copy.common.meters,
        color: 'var(--color-danger)',
      })),
  );
</script>

<section class="space-y-4">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.reports.title}</h1>
      <p class="mt-1 text-sm text-muted">{copy.reports.subtitle}</p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      {#if options.length > 1}
        <label class="min-w-0">
          <span class="sr-only">{copy.common.chooseScenario}</span>
          <select
            class="w-56 max-w-full rounded-lg border border-border bg-surface px-3 py-2 text-xs text-text outline-none focus:border-accent"
            bind:value={scenarioID}
            onchange={() => void changeScenario()}
          >
            {#each options as option (option.id)}
              <option value={option.id}>{option.name} · {option.id}</option>
            {/each}
          </select>
        </label>
      {/if}
      <label>
        <span class="sr-only">{copy.reports.search}</span>
        <input
          class="w-56 rounded-lg border border-border bg-surface px-3 py-2 text-xs text-text outline-none focus:border-accent"
          type="search"
          placeholder={copy.reports.searchPlaceholder}
          bind:value={query}
        />
      </label>
      {#if scenarioID}
        <a
          class="rounded-xl border border-border bg-surface px-3 py-2 text-xs text-text transition hover:bg-surface-2"
          href={api.reportURL(scenarioID, 'csv')}
        >
          {copy.reports.exportCsv}
        </a>
        <a
          class="rounded-xl border border-border bg-surface px-3 py-2 text-xs text-text transition hover:bg-surface-2"
          href={api.reportURL(scenarioID, 'json')}
        >
          {copy.reports.exportJson}
        </a>
      {/if}
    </div>
  </header>

  {#if error}
    <ErrorBanner message={error} onretry={() => void load()} />
  {/if}

  {#if loading}
    <div class="rounded-xl border border-border bg-surface p-8 text-center text-sm text-muted">
      {copy.common.loading}
    </div>
  {:else if trips.length === 0}
    <EmptyState title={copy.reports.noData} hint={copy.reports.noScenario} />
    <a
      class="inline-block rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white hover:bg-accent/90"
      href="#/scenario">{copy.scenario.create}</a
    >
  {:else}
    <div class="grid gap-3 lg:grid-cols-2">
      <div class="rounded-xl border border-border bg-surface p-4">
        <DonutChart
          title={copy.charts.passFail}
          segments={[
            { label: copy.charts.pass, value: passCount, color: 'var(--color-success)' },
            { label: copy.charts.fail, value: failCount, color: 'var(--color-danger)' },
          ]}
          centerValue={`${passRate}%`}
          centerLabel={copy.charts.pass}
        />
      </div>
      <div class="rounded-xl border border-border bg-surface p-4">
        <BarChart
          title={copy.charts.avgDelay}
          items={delayByRoute}
          empty={copy.charts.noData}
          compact
        />
      </div>
      <div class="rounded-xl border border-border bg-surface p-4">
        <BarChart
          title={copy.charts.maxDeviation}
          items={deviationByRoute}
          empty={copy.charts.noData}
          compact
        />
      </div>
      <div class="rounded-xl border border-border bg-surface p-4">
        <BarChart
          title={copy.charts.busesByRoute}
          items={routeStats.slice(0, 6).map((item) => ({
            label: item.route,
            value: item.count,
            color: 'var(--color-accent)',
          }))}
          empty={copy.charts.noData}
          compact
        />
      </div>
    </div>

    <div class="rounded-xl border border-border bg-surface p-4">
      <HeatmapChart
        title={copy.charts.heatmap}
        hint={copy.charts.heatmapHint}
        columns={heatmapColumns}
        rows={heatmapRows}
      />
    </div>

    <div class="overflow-hidden rounded-xl border border-border bg-surface">
      <div class="scroll-visible overflow-x-auto">
        <table class="w-full min-w-[760px] text-left text-xs">
          <thead class="text-muted">
            <tr class="border-b border-border">
              <th class="px-4 py-3 font-medium">{copy.reports.trip}</th>
              <th class="px-4 py-3 font-medium">{copy.reports.route}</th>
              <th class="px-4 py-3 font-medium">{copy.reports.vehicle}</th>
              <th class="px-4 py-3 font-medium">{copy.reports.verdict}</th>
              <th class="px-4 py-3 font-medium">{copy.reports.stops}</th>
              <th class="px-4 py-3 font-medium">{copy.reports.delay}</th>
              <th class="px-4 py-3 font-medium">{copy.reports.deviation}</th>
            </tr>
          </thead>
          <tbody>
            {#each filteredTrips as trip}
              <tr class="border-b border-border/60 last:border-0 hover:bg-surface-2/60">
                <td class="px-4 py-3">
                  <a class="text-accent hover:underline" href={`#/trip/${trip.id}`}>
                    {busLabel(trip.vehicle_id)}
                  </a>
                </td>
                <td class="px-4 py-3 text-muted">{trip.route_id}</td>
                <td class="px-4 py-3 text-muted">{busLabel(trip.vehicle_id)}</td>
                <td class="px-4 py-3">
                  <VerdictBadge verdict={trip.verdict} />
                </td>
                <td class="px-4 py-3 tabular-nums text-text">
                  {trip.metrics.stops_passed_pct.toFixed(0)}%
                </td>
                <td class="px-4 py-3 tabular-nums text-text">
                  {minutes(trip.metrics.avg_delay_s)}
                </td>
                <td class="px-4 py-3 tabular-nums text-text">
                  {Math.round(trip.metrics.max_deviation_m)} {copy.common.meters}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</section>
