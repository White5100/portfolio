<script lang="ts">
  import { onMount } from 'svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorBanner from '../components/ErrorBanner.svelte';
  import Metric from '../components/Metric.svelte';
  import BarChart from '../components/charts/BarChart.svelte';
  import DonutChart from '../components/charts/DonutChart.svelte';
  import { api, errorMessage } from '../lib/api';
  import { busLabel, copy, eventLabels } from '../lib/i18n';
  import type { EventItem, Quality, Scenario, Trip } from '../lib/types';

  let quality = $state<Quality | null>(null);
  let scenario = $state<Scenario | null>(null);
  let trips = $state<Trip[]>([]);
  let options = $state<Scenario[]>([]);
  let selectedID = $state('');
  let loading = $state(true);
  let error = $state('');
  let deviationThreshold = $state(100);
  let stopRadius = $state(200);
  let stopsThreshold = $state(50);
  let earlyMin = $state(10);
  let lateMin = $state(15);
  let combineMode = $state<'or' | 'and'>('or');
  let controlPointsOn = $state(true);
  let stopsOn = $state(true);
  let rechecking = $state(false);
  let recheckSummary = $state<{ pass: number; fail: number; events: number } | null>(null);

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
      selectedID = scenarios[0]?.id ?? '';
      await loadScenario(selectedID);
    } catch (caught) {
      scenario = null;
      quality = null;
      options = [];
      error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}`;
    } finally {
      loading = false;
    }
  }

  async function loadScenario(id: string): Promise<void> {
    scenario = options.find((item) => item.id === id) ?? null;
    if (!scenario) {
      quality = null;
      trips = [];
      return;
    }
    quality = await api.quality(id);
    trips = await api.trips(id);
  }

  async function changeScenario(): Promise<void> {
    loading = true;
    error = '';
    try {
      await loadScenario(selectedID);
    } catch (caught) {
      error = `${copy.common.apiUnavailable}: ${errorMessage(caught)}`;
    } finally {
      loading = false;
    }
  }

  // What-if: recompute events and verdicts with other acceptance rules.
  // The scenario is not regenerated, so the jury sees the rules at work.
  async function applyRules(): Promise<void> {
    if (!scenario) {
      return;
    }
    rechecking = true;
    error = '';
    try {
      const result = await api.recheck(scenario.id, {
        deviation_threshold_m: deviationThreshold,
        stop_radius_m: stopRadius,
        stops_threshold_pct: stopsThreshold,
        schedule_early_s: earlyMin * 60,
        schedule_tolerance_s: lateMin * 60,
        combine_mode: combineMode,
        control_points_enabled: controlPointsOn,
        stops_enabled: stopsOn,
      });
      quality = result.quality;
      recheckSummary = {
        pass: result.trips_pass,
        fail: result.trips_fail,
        events: result.events,
      };
      trips = await api.trips(scenario.id);
    } catch (caught) {
      error = errorMessage(caught);
    } finally {
      rechecking = false;
    }
  }

  const detectedEvents = $derived(trips.flatMap((trip) => trip.events ?? []));
  const detectableTruth = $derived(
    scenario ? scenario.ground_truth.filter((event) => !event.visual_only) : [],
  );
  const visualTruth = $derived(
    scenario ? scenario.ground_truth.filter((event) => event.visual_only) : [],
  );

  const passCount = $derived(trips.filter((trip) => trip.verdict === 'pass').length);
  const failCount = $derived(trips.filter((trip) => trip.verdict === 'fail').length);
  const passRate = $derived(
    trips.length > 0 ? Math.round((passCount / trips.length) * 100) : 0,
  );
  const typeColor: Record<string, string> = {
    deviation: 'var(--color-danger)',
    gps_loss: 'var(--color-warning)',
    outlier: 'var(--color-outlier)',
    delay: 'var(--color-warning)',
    accident: 'var(--color-danger)',
    congestion: 'var(--color-warning)',
  };
  const eventsByType = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const event of detectableTruth) {
      counts.set(event.type, (counts.get(event.type) ?? 0) + 1);
    }
    return [...counts.entries()]
      .sort((a, b) => b[1] - a[1])
      .map(([type, value]) => ({
        label: eventLabels[type] ?? type,
        value,
        color: typeColor[type] ?? 'var(--color-accent)',
      }));
  });
  function eventSegmentLabel(event: EventItem): string {
    const segment = event.segment ?? {};
    const from = typeof segment.from_stop === 'string' ? segment.from_stop : '';
    const to = typeof segment.to_stop === 'string' ? segment.to_stop : '';
    if (from && to) {
      return `${from} → ${to}`;
    }
    return typeof segment.route_id === 'string' ? segment.route_id : (event.type ?? '—');
  }
  const topSegments = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const event of detectableTruth) {
      const key = eventSegmentLabel(event);
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    return [...counts.entries()]
      .sort((a, b) => b[1] - a[1])
      .slice(0, 5)
      .map(([label, value]) => ({ label, value, color: 'var(--color-danger)' }));
  });
  const topBuses = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const event of detectableTruth) {
      counts.set(event.vehicle_id, (counts.get(event.vehicle_id) ?? 0) + 1);
    }
    return [...counts.entries()]
      .sort((a, b) => b[1] - a[1])
      .slice(0, 5)
      .map(([vehicle, value]) => ({
        label: busLabel(vehicle),
        value,
        color: 'var(--color-warning)',
      }));
  });
  const execution = $derived.by(() => {
    if (trips.length === 0) {
      return [];
    }
    const stops =
      trips.reduce((sum, trip) => sum + trip.metrics.stops_passed_pct, 0) / trips.length;
    const onTime =
      trips.reduce((sum, trip) => sum + trip.metrics.on_time_pct, 0) / trips.length;
    return [
      {
        label: copy.charts.stopsPct,
        value: Math.round(stops),
        unit: '%',
        color: 'var(--color-accent)',
      },
      {
        label: copy.charts.onTime,
        value: Math.round(onTime),
        unit: '%',
        color: 'var(--color-success)',
      },
      {
        label: copy.charts.pass,
        value: passRate,
        unit: '%',
        color: passCount > 0 ? 'var(--color-success)' : 'var(--color-danger)',
      },
    ];
  });

  function isDetected(event: EventItem): boolean {
    if (event.detected) {
      return true;
    }
    return detectedEvents.some(
      (detected) =>
        detected.type === event.type &&
        detected.vehicle_id === event.vehicle_id &&
        new Date(detected.end_ts).getTime() >= new Date(event.start_ts).getTime() - 120_000 &&
        new Date(detected.start_ts).getTime() <= new Date(event.end_ts).getTime() + 120_000,
    );
  }

  function time(value: string): string {
    return new Date(value).toLocaleTimeString('ru-RU', {
      hour: '2-digit',
      minute: '2-digit',
    });
  }
</script>

<section class="space-y-4">
  <header class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h1 class="text-[22px] leading-tight font-semibold tracking-tight">{copy.quality.title}</h1>
      <p class="mt-1 text-sm text-muted">{copy.quality.subtitle}</p>
    </div>
    {#if options.length > 1}
      <label class="min-w-0 text-xs text-muted">
        <span class="sr-only">{copy.common.chooseScenario}</span>
        <select
          class="max-w-full rounded-lg border border-border bg-surface px-3 py-2 text-xs text-text outline-none focus:border-accent"
          bind:value={selectedID}
          onchange={() => void changeScenario()}
        >
          {#each options as option (option.id)}
            <option value={option.id}>{option.name} · {option.id}</option>
          {/each}
        </select>
      </label>
    {/if}
  </header>

  {#if error}
    <ErrorBanner message={error} onretry={() => void load()} />
  {/if}

  {#if loading}
    <div class="rounded-xl border border-border bg-surface p-8 text-center text-sm text-muted">
      {copy.common.loading}
    </div>
  {:else if !quality || !scenario}
    <EmptyState title={copy.common.empty} hint={copy.quality.noScenario} />
    <a
      class="inline-block rounded-lg bg-accent px-4 py-2 text-sm font-medium text-white hover:bg-accent/90"
      href="#/scenario">{copy.scenario.create}</a
    >
  {:else}
    <div class="relative space-y-4">
      {#if rechecking}
        <div
          class="absolute inset-0 z-20 grid place-items-center rounded-xl bg-bg/55 backdrop-blur-[1px]"
          role="status"
          aria-live="polite"
        >
          <span
            class="flex items-center gap-2 rounded-lg border border-border bg-surface px-4 py-2 text-sm text-text shadow-sm"
          >
            <span class="h-4 w-4 animate-spin rounded-full border-2 border-border border-t-accent"></span>
            {copy.quality.recalculating}
          </span>
        </div>
      {/if}
      <div class={`space-y-4 transition-opacity ${rechecking ? 'opacity-40' : 'opacity-100'}`}>
    {#if quality.ground_truth === 0}
      <div class="rounded-lg border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
        {copy.quality.noDetectable}
      </div>
    {/if}
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Metric label={copy.quality.precision} value={quality.precision.toFixed(2)} tip={copy.quality.precisionTip} tone={quality.precision >= 0.9 ? 'success' : 'warning'} />
      <Metric label={copy.quality.recall} value={quality.recall.toFixed(2)} tip={copy.quality.recallTip} tone={quality.recall >= 0.9 ? 'success' : 'warning'} />
      <Metric label={copy.quality.f1} value={quality.f1.toFixed(2)} tip={copy.quality.f1Tip} tone={quality.f1 >= 0.9 ? 'success' : 'warning'} />
      <Metric
        label={`${copy.quality.matched} / ${quality.ground_truth}`}
        value={`${quality.matched}`}
        hint={`${copy.quality.detected}: ${quality.detected}, ${copy.quality.falsePositives}: ${quality.false_positives}`}
        tone={quality.missed === 0 && quality.false_positives === 0 ? 'success' : 'warning'}
      />
    </div>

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
        <BarChart title={copy.charts.execution} items={execution} max={100} empty={copy.charts.noData} />
      </div>
      <div class="rounded-xl border border-border bg-surface p-4">
        <BarChart
          title={copy.charts.byType}
          items={eventsByType}
          empty={copy.charts.noData}
          compact
        />
      </div>
      <div class="rounded-xl border border-border bg-surface p-4">
        <BarChart
          title={copy.charts.topSegments}
          items={topSegments}
          empty={copy.charts.noData}
          compact
        />
      </div>
      <div class="rounded-xl border border-border bg-surface p-4 lg:col-span-2">
        <BarChart
          title={copy.charts.topBuses}
          items={topBuses}
          empty={copy.charts.noData}
          compact
        />
      </div>
    </div>

    <div class="rounded-xl border border-border bg-surface p-4">
      <div class="flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold">{copy.quality.rulesTitle}</h2>
          <p class="mt-1 text-[11px] text-muted">{copy.quality.rulesHint}</p>
        </div>
        <button
          type="button"
          class="rounded-lg bg-accent px-3 py-1.5 text-xs font-medium text-white hover:bg-accent/90 disabled:opacity-50"
          onclick={applyRules}
          disabled={rechecking}
        >
          {rechecking ? copy.quality.recalculating : copy.quality.applyRules}
        </button>
      </div>

      <div class="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <label class="block text-[11px] text-muted">
          <span>{copy.quality.deviationRule}:</span>
          <span class="text-text tabular-nums">{deviationThreshold} {copy.common.meters}</span>
          <input
            type="range"
            min="50"
            max="400"
            step="10"
            bind:value={deviationThreshold}
            class="mt-1 w-full accent-[var(--color-accent)]"
          />
        </label>
        <label class="block text-[11px] text-muted">
          <span>{copy.quality.stopRadius}:</span>
          <span class="text-text tabular-nums">{stopRadius} {copy.common.meters}</span>
          <input
            type="range"
            min="50"
            max="300"
            step="25"
            bind:value={stopRadius}
            class="mt-1 w-full accent-[var(--color-accent)]"
          />
        </label>
        <label class="block text-[11px] text-muted">
          <span>{copy.quality.stopsThreshold}:</span>
          <span class="text-text tabular-nums">{stopsThreshold}%</span>
          <input
            type="range"
            min="0"
            max="100"
            step="5"
            bind:value={stopsThreshold}
            class="mt-1 w-full accent-[var(--color-accent)]"
          />
        </label>
        <label class="block text-[11px] text-muted">
          {copy.quality.earlyTolerance}
          <input
            class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
            type="number"
            min="0"
            max="60"
            step="1"
            bind:value={earlyMin}
          />
        </label>
        <label class="block text-[11px] text-muted">
          {copy.quality.lateTolerance}
          <input
            class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
            type="number"
            min="0"
            max="60"
            step="1"
            bind:value={lateMin}
          />
        </label>
        <label class="block text-[11px] text-muted">
          {copy.quality.combine}
          <select
            class="mt-1 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-text outline-none focus:border-accent"
            bind:value={combineMode}
          >
            <option value="or">{copy.quality.combineOr}</option>
            <option value="and">{copy.quality.combineAnd}</option>
          </select>
        </label>
        <label class="flex items-center gap-2 text-[11px] text-muted">
          <input type="checkbox" bind:checked={controlPointsOn} class="accent-[var(--color-accent)]" />
          {copy.quality.criterionA}
        </label>
        <label class="flex items-center gap-2 text-[11px] text-muted">
          <input type="checkbox" bind:checked={stopsOn} class="accent-[var(--color-accent)]" />
          {copy.quality.criterionB}
        </label>
      </div>

      <p class="mt-3 text-[11px] text-muted">
        {#if rechecking}
          {copy.quality.recalculating}
        {:else if recheckSummary}
          {copy.quality.recheckResult}: {recheckSummary.pass} {copy.common.pass} /
          {recheckSummary.fail} {copy.common.fail} · {recheckSummary.events}
          {copy.quality.eventsShort}
        {:else}
          {copy.quality.whatIfIdle}
        {/if}
      </p>
    </div>

    <div class="rounded-xl border border-border bg-surface">
      <div class="flex items-center justify-between border-b border-border px-4 py-3">
        <h2 class="text-sm font-semibold">{copy.quality.table}</h2>
        <span class="text-[11px] text-muted">{scenario.name} · {scenario.id}</span>
      </div>
      <div class="scroll-visible overflow-x-auto">
        <table class="w-full min-w-[640px] text-left text-xs">
          <thead class="text-muted">
            <tr class="border-b border-border">
              <th class="px-4 py-2 font-medium">{copy.quality.type}</th>
              <th class="px-4 py-2 font-medium">{copy.quality.vehicle}</th>
              <th class="px-4 py-2 font-medium">{copy.quality.time}</th>
              <th class="px-4 py-2 font-medium">{copy.quality.status}</th>
            </tr>
          </thead>
          <tbody>
            {#each detectableTruth as event}
              <tr class="border-b border-border/60 last:border-0">
                <td class="px-4 py-2 text-text">{eventLabels[event.type] ?? event.type}</td>
                <td class="px-4 py-2 text-muted">{busLabel(event.vehicle_id)}</td>
                <td class="px-4 py-2 text-muted">{time(event.start_ts)}</td>
                <td class="px-4 py-2">
                  {#if isDetected(event)}
                    <span class="rounded-md border border-success/40 bg-success/10 px-2 py-0.5 text-success">
                      {copy.quality.found}
                    </span>
                  {:else}
                    <span class="rounded-md border border-danger/40 bg-danger/10 px-2 py-0.5 text-danger">
                      {copy.quality.notFound}
                    </span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>

    {#if visualTruth.length > 0}
      <div class="rounded-xl border border-border bg-surface">
        <div class="border-b border-border px-4 py-3">
          <h2 class="text-sm font-semibold">{copy.quality.visualIncidents}</h2>
          <p class="mt-1 text-[11px] text-muted">{copy.quality.visualHint}</p>
        </div>
        <ul class="divide-y divide-border">
          {#each visualTruth as event}
            <li class="flex flex-wrap items-center justify-between gap-2 px-4 py-2 text-xs">
              <span class="text-text">{eventLabels[event.type] ?? event.type}</span>
              <span class="text-muted">{busLabel(event.vehicle_id)}</span>
              <span class="rounded-md border border-warning/40 bg-warning/10 px-2 py-0.5 text-[10px] text-warning">
                {copy.quality.visualBadge}
              </span>
            </li>
          {/each}
        </ul>
      </div>
    {/if}

    <div class="grid grid-cols-3 gap-2 sm:gap-3">
      <Metric label={copy.quality.groundTruth} value={String(quality.ground_truth)} />
      <Metric label={copy.quality.detected} value={String(quality.detected)} />
      <Metric label={copy.quality.missed} value={String(quality.missed)} tone={quality.missed > 0 ? 'danger' : 'success'} />
    </div>
      </div>
    </div>
  {/if}
</section>
