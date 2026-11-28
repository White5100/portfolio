<script lang="ts">
  import type { RoutePath } from '../../lib/map-types';

  type Props = {
    routePaths: RoutePath[];
    highlightRoute: string;
    scale: number;
    unit: number;
    routeStroke: (routeID: string) => string;
  };

  let { routePaths, highlightRoute, scale, unit, routeStroke }: Props = $props();
</script>

{#each routePaths as route (route.id)}
  {@const dimmed = highlightRoute !== '' && route.id !== highlightRoute}
  <polyline
    points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
    fill="none"
    stroke="var(--color-surface)"
    stroke-width={dimmed ? 6 : 10}
    stroke-linecap="round"
    stroke-linejoin="round"
    opacity={dimmed ? 0.35 : 1}
    vector-effect="non-scaling-stroke"
  />
  <polyline
    points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
    fill="none"
    stroke={routeStroke(route.id)}
    stroke-width={dimmed ? 2 : 5}
    stroke-linecap="round"
    stroke-linejoin="round"
    opacity={dimmed ? 0.25 : 1}
    vector-effect="non-scaling-stroke"
  />
  {#if !dimmed && (highlightRoute !== '' || scale >= 3)}
    {#each route.stops as stop (stop.id)}
      <circle
        cx={stop.x}
        cy={stop.y}
        r={(3.2 * unit) / scale}
        fill="var(--color-surface)"
        stroke={routeStroke(route.id)}
        stroke-width={(1.4 * unit) / scale}
      />
    {/each}
  {:else if highlightRoute === '' && scale >= 2}
    {#each route.stops as stop (stop.id)}
      <circle
        cx={stop.x}
        cy={stop.y}
        r={(1.5 * unit) / scale}
        fill={routeStroke(route.id)}
        opacity="0.4"
      />
    {/each}
  {/if}
{/each}
