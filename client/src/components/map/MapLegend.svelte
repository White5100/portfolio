<script lang="ts">
  import { copy } from '../../lib/i18n';

  type Props = {
    routesCount: number;
    trackCount: number;
    deviationThresholdM: number;
  };

  let { routesCount, trackCount, deviationThresholdM }: Props = $props();
</script>

{#if routesCount > 0 || trackCount > 0}
  <div
    class="flex flex-wrap gap-x-2.5 gap-y-0.5 rounded-lg border border-border bg-surface px-2.5 py-1.5 text-[10px] text-muted sm:gap-x-3 sm:gap-y-1 sm:px-3 sm:py-2 sm:text-[11px]"
  >
    <span class="flex items-center gap-1.5">
      <span class="h-1 w-4 rounded-full bg-route"></span>{copy.map.planned}
    </span>
    <span class="flex items-center gap-1.5">
      <span class="h-0.5 w-4 border-t-2 border-dashed border-track"></span>{copy.map.track}
    </span>
    <span class="flex items-center gap-1.5">
      <span class="h-2 w-2 rounded-full border-2 border-route bg-surface"></span>{copy.map.stop}
    </span>
    <span class="flex items-center gap-1.5">
      <span class="h-2 w-2 rounded-full bg-route"></span>{copy.map.forward}
    </span>
    <span class="flex items-center gap-1.5">
      <span class="h-2 w-2 rounded-full bg-direction-back"></span>{copy.map.backward}
    </span>
    <span class="flex items-center gap-1.5">
      <svg viewBox="0 0 10 14" class="h-3 w-2.5" aria-hidden="true">
        <rect
          x="1"
          y="0.5"
          width="8"
          height="13"
          rx="2"
          fill="var(--color-map-signal)"
          stroke="var(--color-muted)"
          stroke-width="0.6"
        />
        <circle cx="5" cy="4" r="1.3" fill="var(--color-danger)" />
        <circle cx="5" cy="7" r="1.3" fill="var(--color-warning)" />
        <circle cx="5" cy="10" r="1.3" fill="var(--color-success)" />
      </svg>
      {copy.map.trafficLight}
    </span>
    {#if deviationThresholdM > 0}
      <span class="flex items-center gap-1.5">
        <span class="h-1 w-4 rounded-full bg-danger"></span>{copy.map.deviationSegment}
      </span>
    {/if}
    <span class="hidden w-full text-[10px] leading-snug text-muted/80 sm:block">{copy.map.keyboardHint}</span>
    <span class="w-full text-[10px] leading-snug text-muted/80 sm:hidden">{copy.map.touchHint}</span>
    <a
      class="ml-auto text-[10px] text-muted/80 hover:text-accent"
      href="https://www.openstreetmap.org/copyright"
      target="_blank"
      rel="noopener noreferrer"
    >
      {copy.map.attribution}
    </a>
  </div>
{/if}
