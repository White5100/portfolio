<script lang="ts">
  import { copy } from '../lib/i18n';
  import type { EventItem, Point, Route } from '../lib/types';

  type Props = {
    routes?: Route[];
    buses?: Point[];
    track?: Point[];
    events?: EventItem[];
    height?: string;
  };

  let { routes = [], buses = [], track = [], events = [], height = '520px' }: Props = $props();

  const fallback = { minLon: 73.36, maxLon: 73.43, minLat: 61.235, maxLat: 61.27 };

  const bbox = $derived.by(() => {
    const coords: [number, number][] = [];
    for (const route of routes) {
      coords.push(...route.geometry);
    }
    for (const point of track) {
      coords.push([point.lon, point.lat]);
    }
    for (const bus of buses) {
      coords.push([bus.lon, bus.lat]);
    }
    if (coords.length === 0) {
      return fallback;
    }
    let minLon = Number.POSITIVE_INFINITY;
    let maxLon = Number.NEGATIVE_INFINITY;
    let minLat = Number.POSITIVE_INFINITY;
    let maxLat = Number.NEGATIVE_INFINITY;
    for (const [lon, lat] of coords) {
      minLon = Math.min(minLon, lon);
      maxLon = Math.max(maxLon, lon);
      minLat = Math.min(minLat, lat);
      maxLat = Math.max(maxLat, lat);
    }
    const padLon = Math.max((maxLon - minLon) * 0.08, 0.002);
    const padLat = Math.max((maxLat - minLat) * 0.08, 0.002);
    return {
      minLon: minLon - padLon,
      maxLon: maxLon + padLon,
      minLat: minLat - padLat,
      maxLat: maxLat + padLat,
    };
  });

  function project(lon: number, lat: number): { x: number; y: number } {
    const x = ((lon - bbox.minLon) / (bbox.maxLon - bbox.minLon)) * 1000;
    const y = (1 - (lat - bbox.minLat) / (bbox.maxLat - bbox.minLat)) * 600;
    return { x, y };
  }

  const routePaths = $derived(
    routes.map((route) => ({
      id: route.id,
      name: route.name,
      points: route.geometry.map(([lon, lat]) => project(lon, lat)),
      stops: route.stops.map((stop) => ({ ...stop, ...project(stop.lon, stop.lat) })),
    })),
  );

  const trackPath = $derived(track.map((point) => project(point.lon, point.lat)));
  const busMarkers = $derived(buses.map((bus) => ({ ...bus, ...project(bus.lon, bus.lat) })));

  const eventMarkers = $derived(
    events.flatMap((event) => {
      const bus =
        buses.find((item) => item.vehicle_id === event.vehicle_id) ??
        nearestByTime(track, event.start_ts);
      if (!bus) {
        return [];
      }
      return [{ ...event, ...project(bus.lon, bus.lat) }];
    }),
  );

  function nearestByTime(points: Point[], ts: string): Point | null {
    const target = new Date(ts).getTime();
    if (Number.isNaN(target) || points.length === 0) {
      return null;
    }
    let best = points[0];
    let bestDelta = Math.abs(new Date(best.ts).getTime() - target);
    for (const point of points) {
      const delta = Math.abs(new Date(point.ts).getTime() - target);
      if (delta < bestDelta) {
        best = point;
        bestDelta = delta;
      }
    }
    return best;
  }

  const gridX = Array.from({ length: 11 }, (_, index) => index * 100);
  const gridY = Array.from({ length: 7 }, (_, index) => index * 100);
</script>

<div
  class="relative overflow-hidden rounded-lg border border-border bg-surface"
  style={`height:${height}`}
>
  {#if routes.length === 0 && track.length === 0}
    <div class="flex h-full items-center justify-center text-sm text-muted">
      {copy.common.empty}
    </div>
  {:else}
    <svg viewBox="0 0 1000 600" class="h-full w-full" role="img" aria-label={copy.map.ariaLabel}>
      <rect width="1000" height="600" fill="var(--color-surface-2)" />
      <g stroke="var(--color-border)" stroke-width="1" opacity="0.45">
        {#each gridX as x}
          <line x1={x} y1="0" x2={x} y2="600" />
        {/each}
        {#each gridY as y}
          <line x1="0" y1={y} x2="1000" y2={y} />
        {/each}
      </g>

      {#each routePaths as route}
        <polyline
          points={route.points.map((point) => `${point.x},${point.y}`).join(' ')}
          fill="none"
          stroke="var(--color-route)"
          stroke-width="4"
          stroke-linecap="round"
          stroke-linejoin="round"
          opacity="0.85"
        />
        {#each route.stops as stop}
          <circle
            cx={stop.x}
            cy={stop.y}
            r="6"
            fill="var(--color-success)"
            stroke="var(--color-bg)"
            stroke-width="2"
          />
        {/each}
      {/each}

      {#if trackPath.length > 1}
        <polyline
          points={trackPath.map((point) => `${point.x},${point.y}`).join(' ')}
          fill="none"
          stroke="var(--color-track)"
          stroke-width="3"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      {/if}

      {#each busMarkers as bus}
        <g>
          <circle cx={bus.x} cy={bus.y} r="9" fill="var(--color-accent)" opacity="0.2" />
          <circle
            cx={bus.x}
            cy={bus.y}
            r="5"
            fill="var(--color-accent)"
            stroke="var(--color-bg)"
            stroke-width="2"
          />
        </g>
      {/each}

      {#each eventMarkers as marker}
        <circle
          cx={marker.x}
          cy={marker.y}
          r="12"
          fill="none"
          stroke={marker.severity === 'critical'
            ? 'var(--color-danger)'
            : 'var(--color-warning)'}
          stroke-width="3"
          opacity="0.9"
        />
      {/each}
    </svg>
  {/if}

  <div
    class="absolute bottom-3 left-3 flex flex-wrap gap-3 rounded-lg border border-border bg-bg/85 px-3 py-2 text-[11px] text-muted backdrop-blur"
  >
    <span class="flex items-center gap-1">
      <span class="h-0.5 w-4 bg-route"></span>{copy.map.planned}
    </span>
    <span class="flex items-center gap-1">
      <span class="h-0.5 w-4 bg-track"></span>{copy.map.track}
    </span>
    <span class="flex items-center gap-1">
      <span class="h-2 w-2 rounded-full bg-success"></span>{copy.map.stop}
    </span>
    <span class="flex items-center gap-1">
      <span class="h-2 w-2 rounded-full bg-accent"></span>{copy.map.bus}
    </span>
  </div>
</div>
