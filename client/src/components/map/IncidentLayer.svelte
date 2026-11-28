<script lang="ts">
  import type { IncidentSegment, TrafficLightMarker } from '../../lib/map-types';

  type Props = {
    incidentSegments: IncidentSegment[];
    lightMarkers: TrafficLightMarker[];
    scale: number;
    unit: number;
  };

  let { incidentSegments, lightMarkers, scale, unit }: Props = $props();
</script>

{#each incidentSegments as segment (segment.key)}
  <polyline
    points={segment.points.map((point) => `${point.x},${point.y}`).join(' ')}
    fill="none"
    stroke="var(--color-surface)"
    stroke-width="9"
    stroke-linecap="round"
    stroke-linejoin="round"
    opacity="0.9"
    vector-effect="non-scaling-stroke"
  />
  <polyline
    points={segment.points.map((point) => `${point.x},${point.y}`).join(' ')}
    fill="none"
    stroke={segment.color}
    stroke-width="5"
    stroke-linecap="round"
    stroke-linejoin="round"
    vector-effect="non-scaling-stroke"
  />
{/each}

{#each lightMarkers as light (light.id)}
  {#if scale >= 8}
    <g transform={`translate(${light.x} ${light.y}) scale(${unit / scale})`} pointer-events="none">
      <rect
        x="-3.5"
        y="-6"
        width="7"
        height="12"
        rx="2"
        fill="var(--color-map-signal)"
        stroke="var(--color-surface)"
        stroke-width="1"
      />
      <circle cx="0" cy="-3.6" r="1.4" fill="var(--color-danger)" />
      <circle cx="0" cy="0" r="1.4" fill="var(--color-warning)" />
      <circle cx="0" cy="3.6" r="1.4" fill="var(--color-success)" />
    </g>
  {:else if scale >= 4}
    <circle
      cx={light.x}
      cy={light.y}
      r={(2 * unit) / scale}
      fill="var(--color-map-signal)"
      stroke="var(--color-surface)"
      stroke-width={(0.8 * unit) / scale}
      pointer-events="none"
    />
  {/if}
{/each}
