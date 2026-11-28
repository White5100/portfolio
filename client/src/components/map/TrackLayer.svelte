<script lang="ts">
  import type { ArrowMarker, DirectedArrow, ScreenPoint } from '../../lib/map-types';

  type Props = {
    trackPath: ScreenPoint[];
    trackOff: boolean[];
    arrowMarkers: ArrowMarker[];
    selectedArrow: DirectedArrow | null;
    directionColor: string;
    scale: number;
    unit: number;
  };

  let {
    trackPath,
    trackOff,
    arrowMarkers,
    selectedArrow,
    directionColor,
    scale,
    unit,
  }: Props = $props();
</script>

{#if trackPath.length > 1}
  <polyline
    points={trackPath.map((point) => `${point.x},${point.y}`).join(' ')}
    fill="none"
    stroke="var(--color-surface)"
    stroke-width="9"
    stroke-linecap="round"
    stroke-linejoin="round"
    opacity="0.9"
    vector-effect="non-scaling-stroke"
  />
  <polyline
    points={trackPath.map((point) => `${point.x},${point.y}`).join(' ')}
    fill="none"
    stroke="var(--color-track)"
    stroke-width="4"
    stroke-dasharray="10 7"
    stroke-linecap="round"
    stroke-linejoin="round"
    vector-effect="non-scaling-stroke"
  />
{/if}

{#each trackPath as point, index}
  {#if index > 0 && (trackOff[index - 1] || trackOff[index])}
    <line
      x1={trackPath[index - 1].x}
      y1={trackPath[index - 1].y}
      x2={point.x}
      y2={point.y}
      stroke="var(--color-danger)"
      stroke-width="6"
      stroke-linecap="round"
      vector-effect="non-scaling-stroke"
    />
  {/if}
{/each}

{#if arrowMarkers.length > 0}
  {#each arrowMarkers as arrow}
    <g
      transform={`translate(${arrow.x} ${arrow.y}) rotate(${arrow.angle}) scale(${unit / scale})`}
      pointer-events="none"
    >
      <path
        d="M 8 0 L -5 -5 L -5 5 Z"
        fill={directionColor}
        stroke="var(--color-surface)"
        stroke-width="1.3"
        stroke-linejoin="round"
      />
    </g>
  {/each}
{/if}

{#if selectedArrow}
  <g
    transform={`translate(${selectedArrow.x} ${selectedArrow.y}) rotate(${selectedArrow.angle}) scale(${unit / scale})`}
    pointer-events="none"
  >
    <path
      d="M 9 0 L -5 -5 L -5 5 Z"
      fill={selectedArrow.color}
      stroke="var(--color-surface)"
      stroke-width="1.4"
      stroke-linejoin="round"
    />
  </g>
{/if}
