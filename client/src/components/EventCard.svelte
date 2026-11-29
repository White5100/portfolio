<script lang="ts">
  import { busLabel, causeLabels, copy, eventLabels, severityLabels } from '../lib/i18n';
  import type { EventItem } from '../lib/types';

  let { event, dismissible = false }: { event: EventItem; dismissible?: boolean } = $props();

  const label = $derived(eventLabels[event.type] ?? event.type);
  const severity = $derived(severityLabels[event.severity] ?? event.severity);
  const severityClass = $derived(
    event.severity === 'critical'
      ? 'border-danger/40 bg-danger/10 text-danger'
      : event.severity === 'warning'
        ? 'border-warning/40 bg-warning/10 text-warning'
        : 'border-border bg-surface-2 text-muted',
  );

  function text(value: unknown): string {
    return typeof value === 'string' ? value : '';
  }

  const segmentFrom = $derived(text(event.segment?.from_stop));
  const segmentTo = $derived(text(event.segment?.to_stop));
  const segmentLabel = $derived(
    segmentFrom ? (segmentTo ? `${segmentFrom} → ${segmentTo}` : segmentFrom) : '',
  );
  const thresholdM = $derived(
    typeof event.evidence?.threshold_m === 'number' ? event.evidence.threshold_m : 0,
  );
  const causeLabel = $derived(event.cause ? (causeLabels[event.cause] ?? event.cause) : '');
  const time = $derived(
    new Date(event.start_ts).toLocaleTimeString('ru-RU', {
      hour: '2-digit',
      minute: '2-digit',
    }),
  );
</script>

<article class="rounded-xl border border-border bg-surface p-3">
  <div class={`flex items-start justify-between gap-2 ${dismissible ? 'pr-8' : ''}`}>
    <div class="min-w-0">
      <div class="text-sm font-medium">{label}</div>
      <div class="text-[11px] text-muted">
        {busLabel(event.vehicle_id)} · {time}
      </div>
    </div>
    <span class={`shrink-0 rounded-md border px-2 py-0.5 text-[10px] ${severityClass}`}>
      {severity}
    </span>
  </div>
  <p class="mt-2 text-xs leading-relaxed text-muted">{event.explanation}</p>
  <div class="mt-2 flex flex-wrap gap-2 text-[11px] text-muted">
    <span>{event.duration_s} {copy.common.seconds}</span>
    {#if event.max_distance_m > 0}
      <span>{Math.round(event.max_distance_m)} {copy.common.meters}</span>
    {/if}
    {#if event.ground_truth}
      <span class="text-accent">{copy.common.groundTruth}</span>
    {/if}
    {#if event.visual_only}
      <span class="text-warning">{copy.map.visualMarker}</span>
    {/if}
  </div>
  {#if causeLabel}
    <div class="mt-1 text-[11px] text-accent">
      {copy.common.cause}: {causeLabel}
    </div>
  {/if}
  {#if segmentLabel || thresholdM > 0}
    <div class="mt-1 flex flex-wrap gap-2 text-[11px] text-muted">
      {#if segmentLabel}
        <span>{copy.common.segment}: {segmentLabel}</span>
      {/if}
      {#if thresholdM > 0}
        <span>{copy.common.threshold}: {thresholdM} {copy.common.meters}</span>
      {/if}
    </div>
  {/if}
</article>
