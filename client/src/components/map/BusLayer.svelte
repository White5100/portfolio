<script lang="ts">
  import { copy } from '../../lib/i18n';
  import type { BusMarker } from '../../lib/map-types';

  type Props = {
    busMarkers: BusMarker[];
    selectedVehicle: string;
    hovered: string;
    unit: number;
    scale: number;
    onselect: (vehicleID: string) => void;
    onhover: (vehicleID: string) => void;
  };

  let { busMarkers, selectedVehicle, hovered, unit, scale, onselect, onhover }: Props = $props();
</script>

{#each busMarkers as bus (bus.vehicle_id)}
  {#if bus.offRoute && bus.routeX !== null && bus.routeY !== null}
    <line
      x1={bus.routeX}
      y1={bus.routeY}
      x2={bus.rawX}
      y2={bus.rawY}
      stroke="var(--color-danger)"
      stroke-width="2.5"
      stroke-dasharray="5 4"
      stroke-linecap="round"
      opacity="0.9"
      vector-effect="non-scaling-stroke"
    />
  {/if}
{/each}

{#each busMarkers as bus (bus.vehicle_id)}
  {@const color = bus.offRoute
    ? 'var(--color-danger)'
    : bus.outlier
      ? 'var(--color-warning)'
      : bus.forward
        ? 'var(--color-route)'
        : 'var(--color-direction-back)'}
  <g
    role="button"
    tabindex="0"
    data-vehicle-id={bus.vehicle_id}
    aria-label={bus.offRoute ? `${bus.vehicle_id} — ${copy.map.deviation}` : bus.vehicle_id}
    class="cursor-pointer outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
    onpointerenter={(event) => {
      if (event.pointerType === 'mouse') {
        onhover(bus.vehicle_id);
      }
    }}
    onpointerleave={() => onhover('')}
    onkeydown={(event) => {
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        onselect(bus.vehicle_id);
      }
    }}
  >
    <circle cx={bus.x} cy={bus.y} r={(14 * unit) / scale} fill="transparent" />
    <circle
      cx={bus.x}
      cy={bus.y}
      r={((bus.vehicle_id === selectedVehicle || bus.vehicle_id === hovered ? 10 : 8) * unit) /
        scale}
      fill={color}
      opacity={bus.offRoute || bus.outlier ? 0.25 : 0.16}
    />
    <circle
      cx={bus.x}
      cy={bus.y}
      r={((bus.vehicle_id === selectedVehicle ? 6 : bus.offRoute ? 5.2 : 4.5) * unit) / scale}
      fill={color}
      stroke="var(--color-surface)"
      stroke-width={(2 * unit) / scale}
    />
  </g>
{/each}
