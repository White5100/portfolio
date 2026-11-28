<script lang="ts">
  import { busLabel, copy } from '../../lib/i18n';
  import type { BusMarker } from '../../lib/map-types';

  type Props = {
    selectedBus: BusMarker | null;
    selectedRouteName: string;
    hoveredBus: BusMarker | null;
    hoveredPos: { left: number; top: number } | null;
    onclear: () => void;
  };

  let { selectedBus, selectedRouteName, hoveredBus, hoveredPos, onclear }: Props = $props();
</script>

{#if selectedBus}
  <div
    class="absolute top-2 left-2 z-10 flex max-w-[calc(100%-5.5rem)] items-center gap-2 rounded-lg border border-border bg-surface/95 px-2.5 py-1.5 text-xs shadow-sm backdrop-blur"
  >
    <span
      class="h-2 w-2 shrink-0 rounded-full"
      class:bg-danger={selectedBus.offRoute}
      class:bg-warning={selectedBus.outlier}
      class:bg-route={!selectedBus.offRoute && !selectedBus.outlier && selectedBus.forward}
      class:bg-direction-back={!selectedBus.offRoute && !selectedBus.outlier && !selectedBus.forward}
    ></span>
    <span class="truncate font-semibold text-text">{busLabel(selectedBus.vehicle_id)}</span>
    {#if selectedBus.route_id}
      <span class="hidden truncate text-[11px] text-muted sm:inline">
        {selectedRouteName || selectedBus.route_id}
      </span>
    {/if}
    <button
      type="button"
      class="ml-1 grid h-6 w-6 shrink-0 place-items-center rounded-md text-base leading-none text-muted hover:bg-surface-2 hover:text-text"
      aria-label={copy.map.clearSelection}
      title={copy.map.clearSelection}
      onclick={onclear}
    >
      ×
    </button>
  </div>
{/if}

{#if hoveredBus && hoveredPos}
  <div
    class="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-[125%] rounded-lg border border-border bg-surface px-2.5 py-1.5 text-xs shadow-lg"
    style={`left:${hoveredPos.left}px; top:${hoveredPos.top}px`}
  >
    <div class="font-semibold text-text">{busLabel(hoveredBus.vehicle_id)}</div>
    <div class="text-[11px] text-muted">
      {Math.round(hoveredBus.speed_kmh)} {copy.common.kmh}
      {#if hoveredBus.route_id}
        · {hoveredBus.route_id}
      {/if}
    </div>
  </div>
{/if}
